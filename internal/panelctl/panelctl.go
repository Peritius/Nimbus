// Package panelctl owns the life cycle of the forecast panel.
//
// The three backends used to carry three copies of the same sequence: decide
// whether the tray click opens or closes, wait for the first fetch, fall back to
// a direct request when it does not arrive, subscribe to weather.UpdateCh and
// unsubscribe when the panel goes away. Those copies had already drifted - the
// Qt one rebuilt the window on every refresh, which is why it flickered and
// jumped back to a saved position.
//
// A backend now supplies a Renderer and nothing else; this package decides WHEN
// it is shown, refreshed and closed. What stays with the backend is everything
// that needs the toolkit: building the window, placing it, formatting the rows
// and marshalling to its own thread.
package panelctl

import (
	"log"
	"sync"
	"time"

	"github.com/Peritius/Nimbus/internal/gui"
	"github.com/Peritius/Nimbus/internal/i18n"
	"github.com/Peritius/Nimbus/internal/weather"
)

// Renderer is one backend's forecast window.
//
// Every method may be called from any goroutine, and a toolkit renderer is
// expected to marshal onto its own thread itself - the same contract
// gui.Backend states. Up and Close are called on the tray's menu goroutine,
// Show and Update on the goroutine this package owns.
type Renderer interface {
	// Up reports whether the panel is on screen right now. It is asked at click
	// time, before anything else, because a panel the user closed with its own
	// close button is gone even though this package last saw it open.
	Up() bool

	// Show builds the panel and puts it on screen. It returns once the window
	// exists, so the caller can start treating the panel as open.
	Show(Spec)

	// Update replaces the rows of the open panel in place. Rebuilding the window
	// is not an implementation of this method: that is what made the panel
	// flicker and lose its position on every refresh.
	Update([]weather.DailyForecast)

	// Close dismisses the panel if one is up. It must be safe to call when the
	// panel has already gone.
	Close()
}

// Spec is what a renderer needs to draw the panel.
//
// Rows are the formatted forecast data; Req is the rest of the request - units,
// language, theme, remembered position and the move callback. The two are kept
// apart because a refresh replaces only the first.
type Spec struct {
	Rows []weather.DailyForecast
	Req  gui.Forecast
}

// Options are the dependencies of a Control. They exist so the life cycle can be
// tested without a toolkit, a network or the real weather cache; production uses
// the zero value through Default.
type Options struct {
	// Daily returns the cached daily forecast for a location, or nil when there
	// is nothing cached for it.
	Daily func(lat, lon float64) []weather.DailyForecast

	// Fetch requests the forecast directly, bypassing the cache wait. It is the
	// fallback for the first run, when no fetch has completed yet.
	Fetch func(lat, lon float64) ([]weather.DailyForecast, error)

	// Updates is the channel that reports a new cached forecast.
	Updates <-chan struct{}

	// Errorf reports a failure to the user. It must be safe to call from any
	// goroutine; the backend's own Error is.
	Errorf func(title, message string)

	// Timeout is how long Show waits for the first fetch before calling Fetch
	// itself.
	Timeout time.Duration
}

// Control is the panel life cycle. One instance is enough for a process: there
// is one panel.
type Control struct {
	opts Options

	// showMu serialises Show against Close. Without it a cancelled open could
	// finish building after a later click had already shown a new panel, and the
	// stale cleanup would close the newer one - the two share a renderer because
	// there is one panel per process.
	showMu sync.Mutex

	mu     sync.Mutex
	state  state
	gen    uint64
	stop   chan struct{}
	cancel chan struct{}
}

type state int

const (
	closed state = iota
	opening
	open
)

// New builds a Control, filling in whatever the caller left out.
func New(opts Options) *Control {
	if opts.Daily == nil {
		opts.Daily = func(lat, lon float64) []weather.DailyForecast {
			_, daily := weather.Cached(lat, lon)
			return daily
		}
	}
	if opts.Fetch == nil {
		opts.Fetch = func(lat, lon float64) ([]weather.DailyForecast, error) {
			_, daily, err := weather.FetchAll(lat, lon)
			return daily, err
		}
	}
	if opts.Updates == nil {
		opts.Updates = weather.UpdateCh
	}
	if opts.Errorf == nil {
		opts.Errorf = func(title, message string) { gui.Current().Error(title, message) }
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 5 * time.Second
	}
	return &Control{opts: opts}
}

// Default is the process-wide controller, wired to the real cache and the
// selected GUI backend.
var Default = New(Options{})

// Open is the tray's entry point: it opens the panel, or closes the one that is
// up. It returns immediately - the fetch runs on its own goroutine, because the
// caller is the tray's single menu-dispatch loop and a ten-second HTTP call there
// would freeze Settings, About and Quit along with it.
func Open(r Renderer, req gui.Forecast) { Default.Open(r, req) }

// Open opens or closes the panel. See Open.
func (c *Control) Open(r Renderer, req gui.Forecast) {
	// Asked before the lock: Up marshals onto the toolkit thread and must not
	// hold this package's mutex while it does.
	up := r.Up()

	c.mu.Lock()

	if up {
		// Close, whether or not this package thought the panel was open. The
		// user may have closed it with the title bar, in which case the renderer
		// still answers true for this click but has nothing left to dismiss.
		c.state = closed
		c.gen++
		stop := c.stop
		c.stop = nil
		c.cancel = nil
		c.mu.Unlock()
		closeChan(stop)
		c.showMu.Lock()
		r.Close()
		c.showMu.Unlock()
		return
	}

	if c.state == opening {
		// A second click while the first open is still waiting for data is a
		// cancel, not another open: two fetches would race to build the same
		// panel. The opening goroutine notices the generation change and stops.
		c.state = closed
		c.gen++
		cancel := c.cancel
		c.cancel = nil
		c.mu.Unlock()
		closeChan(cancel)
		return
	}

	// Closed, or this package thought the panel was open but it is not: start a
	// new showing. A watcher from the previous one is stopped here, which is what
	// keeps a panel closed by its title bar from leaving one behind.
	oldStop := c.stop
	c.stop = nil
	cancel := make(chan struct{})
	c.cancel = cancel
	c.state = opening
	c.gen++
	gen := c.gen
	c.mu.Unlock()
	closeChan(oldStop)

	go c.open(gen, r, req, cancel)
}

// open waits for the data, builds the panel and starts the watcher.
func (c *Control) open(gen uint64, r Renderer, req gui.Forecast, cancel <-chan struct{}) {
	rows, ok := c.rows(req.Lat, req.Lon, cancel)
	if !ok {
		// Cancelled by a second click. The click that cancelled owns the state.
		c.finish(gen)
		return
	}
	if rows == nil {
		l := i18n.ParseLang(req.Lang)
		c.opts.Errorf("Nimbus", l.NetworkError())
		c.finish(gen)
		return
	}

	if !c.current(gen) {
		return
	}

	// Held across Show and the state update. A click that cancels this open
	// while Show is running cannot close a panel that does not exist yet; it
	// changes the generation instead, and the check below closes the window
	// before showMu is released - so no later Show can interleave with it.
	c.showMu.Lock()
	defer c.showMu.Unlock()

	if !c.current(gen) {
		return
	}

	r.Show(Spec{Rows: rows, Req: req})

	c.mu.Lock()
	if c.gen != gen {
		// Cancelled while Show was running, and nothing newer took over: the
		// window this showing just built has nobody to show it and has to go.
		// A newer open cannot have reached its own Show yet, because showMu is
		// still held here.
		c.mu.Unlock()
		r.Close()
		return
	}
	if c.state != opening {
		c.mu.Unlock()
		r.Close()
		return
	}
	stop := make(chan struct{})
	c.stop = stop
	c.cancel = nil
	c.state = open
	c.mu.Unlock()

	go c.watch(gen, r, req, stop)
}

// rows returns the daily forecast to draw, waiting for the first fetch if the
// cache is empty. ok is false when the wait was cancelled.
func (c *Control) rows(lat, lon float64, cancel <-chan struct{}) (rows []weather.DailyForecast, ok bool) {
	if daily := c.opts.Daily(lat, lon); daily != nil {
		return daily, true
	}

	log.Print("panelctl: no cached data, waiting for the first fetch")
	select {
	case <-c.opts.Updates:
		return c.opts.Daily(lat, lon), true
	case <-time.After(c.opts.Timeout):
		log.Print("panelctl: the first fetch timed out, asking the API directly")
		daily, err := c.opts.Fetch(lat, lon)
		if err != nil {
			return nil, true
		}
		if len(daily) == 0 {
			return nil, true
		}
		return daily, true
	case <-cancel:
		return nil, false
	}
}

// watch refreshes the open panel until it is closed or superseded.
func (c *Control) watch(gen uint64, r Renderer, req gui.Forecast, stop <-chan struct{}) {
	for {
		select {
		case <-c.opts.Updates:
			if !c.isOpen(gen) {
				return
			}
			if daily := c.opts.Daily(req.Lat, req.Lon); daily != nil {
				r.Update(daily)
			}
		case <-stop:
			return
		}
	}
}

// finish marks an opening that ended without a panel as closed, unless a later
// click has already replaced it.
func (c *Control) finish(gen uint64) {
	c.mu.Lock()
	if c.gen == gen && c.state == opening {
		c.state = closed
		c.cancel = nil
	}
	c.mu.Unlock()
}

// current reports whether this open is still the one the user is waiting for.
func (c *Control) current(gen uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gen == gen && c.state == opening
}

// isOpen reports whether this showing is still the one on screen.
func (c *Control) isOpen(gen uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gen == gen && c.state == open
}

func closeChan(ch chan struct{}) {
	if ch != nil {
		close(ch)
	}
}
