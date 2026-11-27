package panelctl

import (
	"sync"
	"testing"
	"time"

	"github.com/Peritius/Nimbus/internal/gui"
	"github.com/Peritius/Nimbus/internal/weather"
)

func rows(day string) []weather.DailyForecast {
	return []weather.DailyForecast{{Date: day}}
}

// fakeRenderer records what the controller asked of it. up is deliberately
// settable from outside: that is how a panel closed by its title bar looks to
// this package, which is told nothing when the window goes away.
type fakeRenderer struct {
	mu      sync.Mutex
	up      bool
	shows   []Spec
	updates [][]weather.DailyForecast
	closes  int

	shown       chan struct{}
	updated     chan struct{}
	showEntered chan struct{}
	// block, when non-nil, holds Show until it is closed.
	block chan struct{}
}

func newFake() *fakeRenderer {
	return &fakeRenderer{
		shown:       make(chan struct{}, 16),
		updated:     make(chan struct{}, 16),
		showEntered: make(chan struct{}, 16),
	}
}

func (f *fakeRenderer) Up() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.up
}

func (f *fakeRenderer) Show(s Spec) {
	signal(f.showEntered)
	if f.block != nil {
		<-f.block
	}
	f.mu.Lock()
	f.up = true
	f.shows = append(f.shows, s)
	f.mu.Unlock()
	signal(f.shown)
}

func (f *fakeRenderer) Update(rows []weather.DailyForecast) {
	f.mu.Lock()
	f.updates = append(f.updates, rows)
	f.mu.Unlock()
	signal(f.updated)
}

// signal never blocks: the race test shows a panel dozens of times without
// draining the channel, and a blocking send would stall the very goroutine under
// test. Waiting tests use the same channel, and a buffer that is not full
// delivers every signal they need.
func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (f *fakeRenderer) Close() {
	f.mu.Lock()
	f.up = false
	f.closes++
	f.mu.Unlock()
}

func (f *fakeRenderer) setUp(up bool) {
	f.mu.Lock()
	f.up = up
	f.mu.Unlock()
}

func (f *fakeRenderer) counts() (shows, updates, closes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.shows), len(f.updates), f.closes
}

func wait(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestOpenShowsCachedRows(t *testing.T) {
	updates := make(chan struct{}, 1)
	c := New(Options{
		Daily:   func(float64, float64) []weather.DailyForecast { return rows("2026-11-24") },
		Updates: updates,
	})
	r := newFake()

	c.Open(r, gui.Forecast{Lat: 50.45, Lon: 30.52})

	wait(t, r.shown, "the panel to be shown")
	shows, _, _ := r.counts()
	if shows != 1 {
		t.Fatalf("Show called %d times, want 1", shows)
	}
	if len(r.shows[0].Rows) != 1 || r.shows[0].Rows[0].Date != "2026-11-24" {
		t.Errorf("Show got rows %v, want the cached day", r.shows[0].Rows)
	}
	if !r.Up() {
		t.Error("the renderer is not up after Show")
	}
}

func TestSecondClickCloses(t *testing.T) {
	c := New(Options{
		Daily:   func(float64, float64) []weather.DailyForecast { return rows("2026-11-24") },
		Updates: make(chan struct{}),
	})
	r := newFake()

	c.Open(r, gui.Forecast{})
	wait(t, r.shown, "the panel to be shown")

	c.Open(r, gui.Forecast{})
	shows, _, closes := r.counts()
	if closes != 1 {
		t.Fatalf("Close called %d times, want 1", closes)
	}
	if shows != 1 {
		t.Errorf("Show called %d times, want the second click to close rather than rebuild", shows)
	}
	if r.Up() {
		t.Error("the renderer is still up after the second click")
	}
}

func TestClickWhileFetchingCancels(t *testing.T) {
	started := make(chan struct{})
	var once sync.Once
	c := New(Options{
		Daily: func(float64, float64) []weather.DailyForecast {
			once.Do(func() { close(started) })
			return nil
		},
		Updates: make(chan struct{}, 1),
		Timeout: time.Minute,
	})
	r := newFake()

	c.Open(r, gui.Forecast{})
	wait(t, started, "the first open to start waiting")

	// The panel is not up yet, so this click is a cancel of the open in flight.
	c.Open(r, gui.Forecast{})
	shows, _, _ := r.counts()
	if shows != 0 {
		t.Fatalf("Show called %d times, want the cancelled open to draw nothing", shows)
	}
}

func TestFirstFetchFallback(t *testing.T) {
	c := New(Options{
		Daily:   func(float64, float64) []weather.DailyForecast { return nil },
		Fetch:   func(float64, float64) ([]weather.DailyForecast, error) { return rows("2026-11-25"), nil },
		Updates: make(chan struct{}),
		Timeout: time.Millisecond,
	})
	r := newFake()

	c.Open(r, gui.Forecast{})
	wait(t, r.shown, "the panel to be shown from the direct fetch")

	shows, _, _ := r.counts()
	if shows != 1 || r.shows[0].Rows[0].Date != "2026-11-25" {
		t.Errorf("Show got %v, want the directly fetched day", r.shows)
	}
}

func TestUpdateReplacesRowsInPlace(t *testing.T) {
	updates := make(chan struct{}, 1)
	var mu sync.Mutex
	current := rows("2026-11-24")
	c := New(Options{
		Daily: func(float64, float64) []weather.DailyForecast {
			mu.Lock()
			defer mu.Unlock()
			return current
		},
		Updates: updates,
	})
	r := newFake()

	c.Open(r, gui.Forecast{})
	wait(t, r.shown, "the panel to be shown")

	mu.Lock()
	current = rows("2026-11-25")
	mu.Unlock()
	updates <- struct{}{}

	wait(t, r.updated, "the panel to be refreshed")
	shows, updatesN, _ := r.counts()
	if shows != 1 {
		t.Errorf("Show called %d times, want the refresh to update in place", shows)
	}
	if updatesN != 1 {
		t.Fatalf("Update called %d times, want 1", updatesN)
	}
	if got := r.updates[0][0].Date; got != "2026-11-25" {
		t.Errorf("Update got %q, want the new day", got)
	}
}

func TestPanelClosedByTheUserReopens(t *testing.T) {
	c := New(Options{
		Daily:   func(float64, float64) []weather.DailyForecast { return rows("2026-11-24") },
		Updates: make(chan struct{}),
	})
	r := newFake()

	c.Open(r, gui.Forecast{})
	wait(t, r.shown, "the first showing")

	// The user closed the panel with its own close button: this package was not
	// told, so it still believes the panel is open.
	r.setUp(false)

	c.Open(r, gui.Forecast{})
	wait(t, r.shown, "the second showing")

	shows, _, closes := r.counts()
	if shows != 2 {
		t.Fatalf("Show called %d times, want a new panel after the user closed the first", shows)
	}
	if closes != 0 {
		t.Errorf("Close called %d times, want the stale click not to dismiss anything", closes)
	}
}

func TestCancelWhileShowIsBuildingClosesTheWindow(t *testing.T) {
	release := make(chan struct{})
	c := New(Options{
		Daily:   func(float64, float64) []weather.DailyForecast { return rows("2026-11-24") },
		Updates: make(chan struct{}),
	})
	r := newFake()
	r.block = release

	c.Open(r, gui.Forecast{})
	wait(t, r.showEntered, "Show to be entered")

	// Show is blocked mid-build and the panel is not up yet, so this click
	// cancels the open. The window that Show goes on to create must be taken
	// down, not left for the next click to find.
	c.Open(r, gui.Forecast{})
	close(release)

	eventually(t, "the cancelled panel to be closed", func() bool {
		_, _, closes := r.counts()
		return closes == 1
	})
}

func TestOpenCloseOpenIsRaceFree(t *testing.T) {
	updates := make(chan struct{}, 1)
	c := New(Options{
		Daily:   func(float64, float64) []weather.DailyForecast { return rows("2026-11-24") },
		Updates: updates,
	})
	r := newFake()

	for i := 0; i < 50; i++ {
		c.Open(r, gui.Forecast{})
		eventually(t, "the panel to come up", func() bool { return r.Up() })
		c.Open(r, gui.Forecast{})
		eventually(t, "the panel to go away", func() bool { return !r.Up() })
	}
}
