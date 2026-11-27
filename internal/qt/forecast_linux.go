//go:build linux && qt

package qt

import (
	"log"
	"time"

	"github.com/Peritius/Nimbus/internal/fonts"
	"github.com/Peritius/Nimbus/internal/gui"
	"github.com/Peritius/Nimbus/internal/i18n"
	"github.com/Peritius/Nimbus/internal/panelspec"
	"github.com/Peritius/Nimbus/internal/weather"
)

// The 7-day forecast panel, Qt edition.
//
// What is in THIS file is the part that is the same on every backend: fetch off
// the loop, format the columns, decide whether the click was an opening one or a
// closing one, and remember where the panel was left. The window itself - the
// table, the drag, the placement - is in qtshim/shim.cpp, because that is the
// half that has to be written in C++.
//
// The division is not arbitrary. Everything that could be decided in Go IS
// decided in Go: the strings come from internal/i18n, the numbers from
// weather.TempRange and its two siblings, the symbol from internal/fonts, the
// remembered position from the configuration. The shim is handed finished text.

const appName = "Nimbus"

// colAlign is the horizontal alignment of each table column, applied to both the
// header caption and the cells under it so a column reads as one thing. Day
// reads as a label and sits left; the symbol is centred; the three numeric
// columns are right aligned so their digits line up, which is the whole reason a
// table beats a row of cards. The same order as internal/ui's colAlign, because
// it is the same table.
var colAlign = [...]int32{alignStart, alignCenter, alignEnd, alignEnd, alignEnd}

// panelUp says a panel is on screen right now. Read and written only on the Qt
// thread.
var (
	panelUp      bool
	forecastStop chan struct{}
)

// Forecast opens the panel, or closes the one that is up. It returns
// immediately: the forecast is fetched on its own goroutine because the caller
// is the tray's single menu-dispatch loop, and a blocking ten-second HTTP call
// there would freeze Settings, About and Quit along with it.
func (backend) Forecast(req gui.Forecast) {
	// Whether the click was consumed is decided on the Qt thread, NOW, while the
	// user's click is still fresh - not after the fetch, which can take ten
	// seconds. A toggle that closed the panel only once the network answered
	// would be no toggle at all.
	consumed := make(chan bool, 1)
	if !invoke(func() { consumed <- qtPanelClose() != 0 }) {
		return
	}

	go func() {
		if <-consumed {
			return
		}

		l := i18n.ParseLang(req.Lang)
		_, cachedDaily := weather.Cached(req.Lat, req.Lon)
		if cachedDaily == nil {
			log.Print("qt: no cached data, waiting for first fetch")
			select {
			case <-weather.UpdateCh:
				_, cachedDaily = weather.Cached(req.Lat, req.Lon)
			case <-time.After(5 * time.Second):
				log.Print("qt: first fetch timed out, probing API directly")
				_, daily, err := weather.FetchAll(req.Lat, req.Lon)
				if err == nil && len(daily) > 0 {
					_, cachedDaily = weather.Cached(req.Lat, req.Lon)
				}
			}
			if cachedDaily == nil {
				gui.Current().Error("Nimbus", l.NetworkError())
				return
			}
		}

		invoke(func() { buildPanel(cachedDaily, req, l) })

		if forecastStop != nil {
			close(forecastStop)
			forecastStop = nil
		}
		stop := make(chan struct{})
		forecastStop = stop
		go func() {
			for {
				select {
				case <-weather.UpdateCh:
					_, cachedDaily := weather.Cached(req.Lat, req.Lon)
					if cachedDaily != nil {
						invoke(func() { refreshPanel(cachedDaily, req, i18n.ParseLang(req.Lang)) })
					}
				case <-stop:
					return
				}
			}
		}()
	}()
}

// buildPanel hands the shim a finished table and the callback the window answers
// through. Qt thread only.
// applyTheme hands the theme option to Qt before a window is built. A build
// against Qt older than 6.8 cannot honour it and says so through canTheme; the
// settings window then offers no switch at all, so the only value that reaches
// here is the one already stored.
func applyTheme(theme string) {
	switch theme {
	case "dark":
		qtTheme(1)
	case "light":
		qtTheme(0)
	default:
		qtTheme(-1)
	}
}

// canTheme reports whether this shim can act on the theme option.
func canTheme() bool { return qtCanTheme() != 0 }

// refreshPanel replaces the rows of the panel on screen. It deliberately does
// not close and rebuild the window: that is what made the panel flicker and jump
// back to a remembered position on every refresh. The table is rebuilt inside
// the same widget, so the window keeps its identity, position and callbacks.
// Qt thread only.
func refreshPanel(data []weather.DailyForecast, req gui.Forecast, l i18n.Lang) {
	if !panelUp {
		return
	}
	fillPanel(data, req, l)
	if qtPanelUpdate() == 0 {
		log.Print("qt: the forecast update found no panel; treating it as closed")
		panelUp = false
	}
}

func buildPanel(data []weather.DailyForecast, req gui.Forecast, l i18n.Lang) {
	if panelUp {
		// Two clicks inside one fetch: the first had not drawn anything yet when
		// the second decided nothing was open, so both went on to fetch and both
		// arrived here. The shim would raise the panel it already has and drop
		// everything built for the second one - including the callbacks registered
		// for it, which would then never be released. Answering here instead keeps
		// that bookkeeping in one place.
		log.Print("qt: a forecast panel is already open; leaving it as it is")
		return
	}
	ensureFont()
	applyTheme(req.Theme)

	var id uint64
	id = register(&window{
		event: func(code, a, b int64) {
			switch code {
			case evMoved:
				if req.OnMove == nil {
					return
				}
				// On a goroutine because OnMove writes the configuration file, and
				// a disk write on the Qt thread stalls every window this process
				// owns. The coordinates are already read, so the callback is free
				// to take locks and do I/O - which is the contract all three
				// backends give it.
				onMove := req.OnMove
				go onMove(int(a), int(b))
			case evClosed:
				panelUp = false
				drop(id)
			}
		},
	})

	fillPanel(data, req, l)
	placePanel(id, req)
}

// fillPanel hands the shim a finished table. Qt thread only.
func fillPanel(data []weather.DailyForecast, req gui.Forecast, l i18n.Lang) {
	qtPanelBegin(l.ForecastTitle(), panelspec.Width, panelspec.SymbolPt,
		panelspec.RowGapY, panelspec.ColGapX, panelspec.PagePad,
		panelspec.PagePadTop, panelspec.TheadPt, panelspec.CellPt,
		panelspec.RulePx, panelspec.HairlinePx, panelspec.PanelMargin)

	for i, caption := range l.ForecastHeaders() {
		if i >= len(colAlign) {
			break
		}
		qtPanelHeader(caption, colAlign[i])
	}
	for _, d := range data {
		// The ISO date exactly as Open-Meteo returned it. No weekday name and no
		// localised month: the column is a date, and a sortable one reads the same
		// in both languages.
		qtPanelRow(d.Date,
			fonts.IconForCode(d.WeatherCode),
			weather.TempRange(d, req.Units, l),
			weather.WindSpeed(d, req.WindUnit, l),
			weather.Precip(d, l))
	}
}

// placePanel measures the panel, decides where it goes and shows it.
//
// The position is decided here rather than in C++ so that all three backends
// share one answer - panelspec.Origin - including the rule that a remembered
// position is honoured only if a monitor still contains it, and the difference
// between monitor geometry and the work area.
//
// The order is forced: a content-hugging layout has no size until it has run,
// and Origin needs the size to clamp against the work area. So size first, then
// the pointer and the monitor rectangles, then the position.
//
// Qt thread only.
func placePanel(id uint64, req gui.Forecast) {
	var w, h int32
	if qtPanelSize(&w, &h) == 0 {
		return
	}

	var want *panelspec.Point
	if req.At != nil {
		want = &panelspec.Point{X: req.At.X, Y: req.At.Y}
	}
	var pointer *panelspec.Point
	var px, py int32
	if qtPointer(&px, &py) != 0 {
		pointer = &panelspec.Point{X: int(px), Y: int(py)}
	}

	var have, x, y int32
	if p, ok := panelspec.Origin(
		panelspec.Size{W: int(w), H: int(h)},
		want, pointer, panelspec.PanelMargin, monitorAt,
	); ok {
		have, x, y = 1, int32(p.X), int32(p.Y)
	}
	qtPanelShow(id, have, x, y, eventTramp)
	panelUp = true
}

// monitorAt is the Qt half of panelspec.MonitorAt: the monitor under a point,
// with its geometry and its work area, in the same global coordinates
// nimbus_qt_pointer reports.
//
// A point off every screen answers false here rather than the nearest monitor,
// which is what tells panelspec.Origin that a remembered position is on a
// display that is no longer attached.
func monitorAt(x, y int) (panelspec.Monitor, bool) {
	var out [8]int32
	if qtMonitorAt(int32(x), int32(y), &out[0]) == 0 {
		return panelspec.Monitor{}, false
	}
	return panelspec.Monitor{
		Geometry: panelspec.Rect{X: int(out[0]), Y: int(out[1]), W: int(out[2]), H: int(out[3])},
		Work:     panelspec.Rect{X: int(out[4]), Y: int(out[5]), W: int(out[6]), H: int(out[7])},
	}, true
}
