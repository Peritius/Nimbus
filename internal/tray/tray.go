package tray

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/systray"
	"github.com/Peritius/Nimbus/internal/config"
	"github.com/Peritius/Nimbus/internal/gui"
	"github.com/Peritius/Nimbus/internal/i18n"
	"github.com/Peritius/Nimbus/internal/icons"
	_ "github.com/Peritius/Nimbus/internal/ui" // registers the GUI backends
	"github.com/Peritius/Nimbus/internal/weather"
)

type app struct {
	// cfg is the installed configuration, published as an immutable snapshot.
	// Readers take the pointer with Load and use it for the rest of the call;
	// writers lock cfgMu, copy the current struct, change the copy and swap the
	// pointer. An installed config is never mutated in place - saveForecastPos
	// copies it and swaps, and openSettings publishes the struct the backend
	// built while it is still private - so a holder of the old pointer keeps
	// reading a consistent snapshot instead of a struct changing under it.
	//
	// The pointer is an atomic rather than a mutex-protected field because
	// updateIcon runs on the toolkit thread, on the settings backend's
	// font-scale callback. Making that path take a lock would put a disk write
	// from saveForecastPos - which holds cfgMu - in front of the toolkit's own
	// thread. The lock stays with the writers, where it serialises the read-
	// modify-write, and readers never block.
	cfg   atomic.Pointer[config.Config]
	cfgMu sync.Mutex

	// data is the last successful reading. It is published the same way and for
	// the same reason: fetchAndUpdate writes it on the settings goroutine while
	// updateIcon reads it from the toolkit thread.
	data atomic.Pointer[weather.WeatherData]

	// loopMu guards refreshCancel, which ready and openSettings both replace.
	// fetchMu guards fetchErrors for the same reason: a ticker that fired just
	// before a settings save can still be inside fetchAndUpdate when the save
	// starts another one.
	loopMu        sync.Mutex
	refreshCancel context.CancelFunc

	fetchMu     sync.Mutex
	fetchErrors int

	mForecast *systray.MenuItem
	mSettings *systray.MenuItem
	mAbout    *systray.MenuItem
	mQuit     *systray.MenuItem
}

func newApp(cfg *config.Config) *app {
	a := &app{}
	a.cfg.Store(cfg)
	return a
}

func (a *app) ready() {
	cfg := a.cfg.Load()
	icon := icons.Placeholder(cfg.FontScale)
	if icon != nil {
		systray.SetIcon(icon)
	}
	systray.SetTooltip("Nimbus — loading...")

	a.mForecast = systray.AddMenuItem("7-day Forecast", "Open 7-day forecast")
	systray.AddSeparator()
	a.mSettings = systray.AddMenuItem("Settings...", "Configure Nimbus")
	systray.AddSeparator()
	a.mAbout = systray.AddMenuItem("About", "About Nimbus")
	a.mQuit = systray.AddMenuItem("Quit", "Quit Nimbus")

	a.fetchAndUpdate()
	a.startRefreshLoop()
	go a.handleMenu()
}

// handleMenu dispatches the tray menu, one item at a time.
//
// Each item logs before it acts, and the reason is diagnostic rather than
// decorative. This loop and the toolkit are separate: the tray speaks D-Bus from
// pure Go, so the menu keeps opening and these channels keep delivering even if
// the toolkit has stopped dispatching entirely. When that happened, the log went
// completely silent - every code path that logged was on the far side of the
// toolkit - and there was no way to tell a wedged loop from a tray that had
// stopped receiving. One line per user action is what makes that distinguishable
// afterwards: "forecast requested" with nothing following it says the request was
// received and the toolkit never answered.
func (a *app) handleMenu() {
	for {
		select {
		case <-a.mForecast.ClickedCh:
			log.Print("tray: forecast requested from the menu")
			a.showForecast()
		case <-a.mSettings.ClickedCh:
			log.Print("tray: settings requested")
			a.openSettings()
		case <-a.mAbout.ClickedCh:
			log.Print("tray: about requested")
			gui.Current().About(a.cfg.Load().IconTheme)
		case <-a.mQuit.ClickedCh:
			log.Print("tray: quit requested from the menu")
			quit()
			return
		}
	}
}

func (a *app) fetchAndUpdate() {
	cfg := a.cfg.Load()
	current, _, err := weather.FetchAll(cfg.Latitude, cfg.Longitude)
	if err != nil {
		log.Printf("Weather fetch error: %v", err)
		// Not "no data" yet, necessarily: a failed request inside the update
		// interval still leaves the previous reading fresh enough to show, and
		// blanking it there would make every hiccup flash a dash. updateIcon
		// owns the freshness decision.
		a.fetchMu.Lock()
		a.fetchErrors++
		n := a.fetchErrors
		if n >= 10 {
			a.fetchErrors = 0
		}
		a.fetchMu.Unlock()

		a.updateIcon(cfg.FontScale)
		if n >= 10 {
			l := i18n.ParseLang(cfg.Language)
			gui.Current().Error("Nimbus", l.NetworkError())
		}
		return
	}

	a.fetchMu.Lock()
	a.fetchErrors = 0
	a.fetchMu.Unlock()

	a.data.Store(current)
	a.updateIcon(cfg.FontScale)
}

func (a *app) startRefreshLoop() {
	interval := a.cfg.Load().Interval()
	ctx, cancel := context.WithCancel(context.Background())

	a.loopMu.Lock()
	if a.refreshCancel != nil {
		a.refreshCancel()
	}
	a.refreshCancel = cancel
	a.loopMu.Unlock()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.fetchAndUpdate()
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (a *app) updateIcon(fontScale int) {
	cfg := a.cfg.Load()
	data := a.data.Load()

	// One interval is the freshness window: a reading younger than the refresh
	// period is the current weather by the app's own definition, so a failed
	// refresh must leave it alone. Past it there is nothing trustworthy to show.
	if data == nil || time.Since(data.FetchedAt) > cfg.Interval() {
		a.showNoData(cfg, fontScale)
		return
	}

	temp := data.Temperature
	apparent := data.ApparentTemp
	if cfg.Units == "fahrenheit" {
		temp = temp*9/5 + 32
		apparent = apparent*9/5 + 32
	}

	icon := icons.GenerateScale(temp, data.WeatherCode, cfg.IconTheme, fontScale)
	if icon != nil {
		systray.SetIcon(icon)
	}

	l := i18n.ParseLang(cfg.Language)
	detail := l.Tooltip("", data.WeatherCode, temp, apparent,
		int(data.Humidity), data.WindSpeed, data.SurfacePressure,
		cfg.Units, cfg.PressureUnit, cfg.WindUnit)
	systray.SetTooltip(detail)
}

// showNoData paints the dash and says why. This is both the pre-fetch state at
// startup and the state a stale reading decays into once a refresh has failed
// for longer than one interval.
func (a *app) showNoData(cfg *config.Config, fontScale int) {
	if icon := icons.Placeholder(fontScale); icon != nil {
		systray.SetIcon(icon)
	}
	l := i18n.ParseLang(cfg.Language)
	systray.SetTooltip("Nimbus — " + l.NoData())
}

func (a *app) showForecast() {
	// Logged before anything else: if this ever blocks, the log has to show that
	// the request arrived. The tray icon's own tap comes through here too, and
	// that path has no menu line above it.
	log.Print("tray: opening the forecast")

	cfg := a.cfg.Load()
	// The reset count the panel is opened against. The panel stays up until it is
	// closed deliberately, so it outlives the settings window and a report can
	// arrive after the configuration it was opened under has been thrown away.
	// See saveForecastPos.
	gen := config.Resets()
	req := gui.Forecast{
		Lat:      cfg.Latitude,
		Lon:      cfg.Longitude,
		Units:    cfg.Units,
		Lang:     cfg.Language,
		Theme:    cfg.IconTheme,
		WindUnit: cfg.WindUnit,
		OnMove:   func(x, y int) { a.saveForecastPos(gen, x, y) },
	}
	// The pointer anchor is what happens when there is nothing remembered yet; a
	// remembered position is handed back whenever there is one.
	if cfg.ForecastX != nil && cfg.ForecastY != nil {
		req.At = &gui.Point{X: *cfg.ForecastX, Y: *cfg.ForecastY}
	}

	gui.Current().Forecast(req)
}

// saveForecastPos records where the user dragged the panel to. The backend calls
// it on a throwaway goroutine, which is why blocking on the lock and writing the
// file from here is allowed: nothing about this path runs on the thread that owns
// the windows.
//
// It is only ever called after a real drag - see gui.Forecast.OnMove - so
// arriving here means the position genuinely changed at least once during this
// showing.
//
// gen is config.Resets() as it stood when the panel opened, and it is the second
// half of keeping "Delete configuration" deleted. The carry-forward in
// openSettings covers the config the settings window returns; this covers the
// panel, which is the other writer and the harder one: the panel stays on
// screen until it is closed deliberately, so the settings window can come and
// go while it is still open - the user can drag it, then delete the
// configuration, then close the panel - and without this check the close would
// write the discarded coordinates back into a file that no longer exists,
// recreating it.
func (a *app) saveForecastPos(gen uint64, x, y int) {
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	if gen != config.Resets() {
		log.Print("tray: dropping a forecast position from a discarded configuration")
		return
	}
	cur := a.cfg.Load()
	if cur.ForecastX != nil && cur.ForecastY != nil && *cur.ForecastX == x && *cur.ForecastY == y {
		// Dragging the panel back to where it started must not touch the disk, or
		// the cycle would cost a rewrite of the config file for no change at all.
		return
	}

	// Copy on write. Writing the coordinates into the installed config in place
	// would mutate the very struct the settings window is holding a pointer to
	// and reading field by field to populate its controls, so a drag while that
	// window is open could hand it a half-old, half-new config. Nobody else may
	// observe this struct until the pointer swap publishes it.
	cfg := *cur
	cfg.ForecastX, cfg.ForecastY = &x, &y
	a.cfg.Store(&cfg)
	if err := cfg.Save(); err != nil {
		log.Printf("tray: could not save forecast position: %v", err)
	}
}

func (a *app) openSettings() {
	go func() {
		cur := a.cfg.Load()

		// Captured before the window opens: the Delete button inside it advances
		// this, and that is how the reset is recognised afterwards.
		resetsAtOpen := config.Resets()

		nc := gui.Current().Settings(cur, func(fs int) { a.updateIcon(fs) })
		if nc == nil {
			return
		}

		a.cfgMu.Lock()
		// Carry the panel's live position forward. The settings window has been
		// editing a snapshot taken when it opened, and the panel owns the position:
		// a user who drags the panel and then clicks Save in a window that was
		// already open would otherwise have the drag silently reverted - and on
		// Windows the panel and the settings window really are different threads,
		// so the drag can land at any point during the edit. The settings backend
		// has already written its own copy to disk, so a re-save is what makes the
		// carried position survive a restart too; it is guarded so the common case
		// (nothing moved) stays a pure in-memory swap.
		//
		// None of that applies when the configuration was DISCARDED rather than
		// edited: "Delete configuration" removes the file and returns Default(),
		// and carrying the live position onto that and saving it recreated the file
		// that was just deleted, holding the coordinates that were just thrown
		// away. config.Resets tells the two cases apart, and skipping the block
		// leaves stale false so the re-save below is skipped with it. A reset means
		// a reset, position included.
		//
		// The counter is captured before the settings window opens and compared
		// after it closes. Asking whether the file exists instead - which is what
		// this did first - is wrong twice over: the answer is only correct in the
		// window between the delete and the next write, so a panel closing in that
		// window put the file back and the delete was undone; and a Save that
		// FAILED also leaves no file, so an ordinary Save read as a reset and
		// silently discarded a position the user had chosen.
		stale := false
		if config.Resets() == resetsAtOpen {
			live := a.cfg.Load()
			if live.ForecastX != nil && live.ForecastY != nil {
				x, y := *live.ForecastX, *live.ForecastY
				if nc.ForecastX == nil || nc.ForecastY == nil || *nc.ForecastX != x || *nc.ForecastY != y {
					nc.ForecastX, nc.ForecastY = &x, &y
					stale = true
				}
			}
		}
		a.cfg.Store(nc)
		if stale {
			if err := nc.Save(); err != nil {
				log.Printf("tray: could not save carried-forward forecast position: %v", err)
			}
		}
		a.cfgMu.Unlock()

		a.fetchAndUpdate()
		a.startRefreshLoop()
	}()
}
