package panelspec

import "testing"

// The two displays used by the placement tests: a primary one with a 24px top
// panel, and a second one to its left with no panels. The negative coordinates
// are ordinary on a desktop arranged that way.
var (
	primary = Monitor{
		Geometry: Rect{X: 0, Y: 0, W: 1920, H: 1080},
		Work:     Rect{X: 0, Y: 24, W: 1920, H: 1056},
	}
	left = Monitor{
		Geometry: Rect{X: -1920, Y: 0, W: 1920, H: 1080},
		Work:     Rect{X: -1920, Y: 0, W: 1920, H: 1080},
	}
)

func monitors(x, y int) (Monitor, bool) {
	for _, m := range []Monitor{primary, left} {
		if m.Geometry.Contains(x, y) {
			return m, true
		}
	}
	return Monitor{}, false
}

func ptr(p Point) *Point { return &p }

func TestContainsRejectsPointsOffTheRectangle(t *testing.T) {
	area := left.Geometry
	for _, c := range []struct {
		x, y int
		want bool
	}{
		{-1920, 0, true},     // the top-left corner belongs to the area
		{-1000, 500, true},   // well inside
		{0, 500, false},      // one past the right edge, on the next monitor
		{-1920, 1080, false}, // one past the bottom edge
		{-1921, 500, false},  // one before the left edge
		{100, 100, false},    // the monitor this was saved on is gone
	} {
		if got := area.Contains(c.x, c.y); got != c.want {
			t.Errorf("Contains(%v, %d, %d) = %v, want %v", area, c.x, c.y, got, c.want)
		}
	}
}

func TestContainsAcceptsAPointOverTheDesktopPanel(t *testing.T) {
	// Containment is tested against monitor GEOMETRY, not the work area, and this
	// is the case that distinguishes them: a panel dropped with its top-left
	// corner under a 24px top panel is still on that monitor, so the position is
	// kept and clamped back into view. Against a work area starting at Y=24 the
	// same point read as off-screen and the drag was thrown away, while Windows
	// honoured it - the parity gap this test exists to hold shut.
	if !primary.Geometry.Contains(300, 5) {
		t.Error("a point over the desktop panel reads as off every monitor")
	}
}

func TestClampKeepsThePanelWhole(t *testing.T) {
	area := primary.Work // a 24px top panel
	for _, c := range []struct {
		name string
		p    Point
		size Size
		want Point
	}{
		{"already inside is untouched", Point{300, 400}, Size{620, 500}, Point{300, 400}},
		{"flush against the edges is untouched", Point{1300, 580}, Size{620, 500}, Point{1300, 580}},
		{"hanging off the right is pulled in", Point{1800, 400}, Size{620, 500}, Point{1300, 400}},
		{"hanging off the bottom is pulled up", Point{300, 1000}, Size{620, 500}, Point{300, 580}},
		{"above the work area drops below the top panel", Point{300, 0}, Size{620, 500}, Point{300, 24}},
		{"left of the work area is pulled right", Point{-50, 400}, Size{620, 500}, Point{0, 400}},
		{"taller than the work area shows its top", Point{300, 400}, Size{620, 2000}, Point{300, 24}},
		{"wider than the work area shows its left", Point{300, 400}, Size{3000, 500}, Point{0, 400}},
	} {
		if got := clamp(c.p, c.size, area); got != c.want {
			t.Errorf("%s: clamp(%v, %v) = %v, want %v", c.name, c.p, c.size, got, c.want)
		}
	}
}

func TestOriginHonoursARememberedPosition(t *testing.T) {
	want := Point{X: -1000, Y: 500} // on the second monitor
	got, ok := Origin(Size{W: 620, H: 500}, &want, ptr(Point{X: 1500, Y: 900}), PanelMargin, monitors)
	if !ok {
		t.Fatal("Origin found no monitor for a position that is on one")
	}
	if got != want {
		t.Errorf("Origin = %v, want the remembered %v", got, want)
	}
}

func TestOriginClampsARememberedPosition(t *testing.T) {
	want := Point{X: 1800, Y: 400} // hanging off the right edge
	got, ok := Origin(Size{W: 620, H: 500}, &want, ptr(Point{X: 1500, Y: 900}), PanelMargin, monitors)
	if !ok {
		t.Fatal("Origin found no monitor for a position that is on one")
	}
	if wantOut := (Point{X: 1300, Y: 400}); got != wantOut {
		t.Errorf("Origin = %v, want the clamped %v", got, wantOut)
	}
}

func TestOriginFallsBackWhenTheMonitorIsGone(t *testing.T) {
	// A position that was legitimate on a display that is no longer attached.
	want := Point{X: 5000, Y: 5000}
	pointer := ptr(Point{X: 1700, Y: 1000}) // bottom-right half of the primary
	got, ok := Origin(Size{W: 620, H: 500}, &want, pointer, PanelMargin, monitors)
	if !ok {
		t.Fatal("Origin gave up although the pointer is on a monitor")
	}
	// Bottom-right corner, inset by PanelMargin.
	if wantOut := (Point{X: 1920 - 620 - PanelMargin, Y: 1080 - 500 - PanelMargin}); got != wantOut {
		t.Errorf("Origin = %v, want the pointer corner %v", got, wantOut)
	}
}

func TestOriginPicksThePointerCorner(t *testing.T) {
	size := Size{W: 620, H: 500}
	for _, c := range []struct {
		name    string
		pointer Point
		want    Point
	}{
		{"top left", Point{10, 10}, Point{PanelMargin, 24 + PanelMargin}},
		{"top right", Point{1900, 10}, Point{1920 - 620 - PanelMargin, 24 + PanelMargin}},
		{"bottom left", Point{10, 1000}, Point{PanelMargin, 1080 - 500 - PanelMargin}},
		{"bottom right", Point{1900, 1000}, Point{1920 - 620 - PanelMargin, 1080 - 500 - PanelMargin}},
	} {
		got, ok := Origin(size, nil, &c.pointer, PanelMargin, monitors)
		if !ok {
			t.Fatalf("%s: Origin gave up", c.name)
		}
		if got != c.want {
			t.Errorf("%s: Origin = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestOriginClampsAnOversizedPanelToTheCorner(t *testing.T) {
	got, ok := Origin(Size{W: 3000, H: 2000}, nil, ptr(Point{X: 1900, Y: 1000}), PanelMargin, monitors)
	if !ok {
		t.Fatal("Origin gave up although the pointer is on a monitor")
	}
	// The top-left corner of the work area, not a negative origin.
	if want := (Point{X: 0, Y: 24}); got != want {
		t.Errorf("Origin = %v, want %v", got, want)
	}
}

func TestOriginReportsNoMonitor(t *testing.T) {
	noMonitors := func(int, int) (Monitor, bool) { return Monitor{}, false }
	if _, ok := Origin(Size{W: 620, H: 500}, nil, ptr(Point{X: 10, Y: 10}), PanelMargin, noMonitors); ok {
		t.Error("Origin claimed a position although there is no monitor to place against")
	}
}

func TestOriginScalesTheCornerMargin(t *testing.T) {
	// Win32 hands in a margin already scaled by the monitor DPI; GTK and Qt
	// hand in the device-independent value. The corner has to use whatever it
	// was given, or a 150% display gets a panel 12 physical pixels from the
	// edge where every other inset is 18.
	got, ok := Origin(Size{W: 620, H: 500}, nil, ptr(Point{X: 10, Y: 10}), 18, monitors)
	if !ok {
		t.Fatal("Origin gave up")
	}
	if want := (Point{X: 18, Y: 24 + 18}); got != want {
		t.Errorf("Origin = %v, want %v", got, want)
	}
}

func TestWorkAreaPicksTheSameMonitorAsOrigin(t *testing.T) {
	// The remembered position wins, even though the pointer is on the other
	// screen: Win32 fits the layout to this rectangle before it measures it, and
	// fitting to the pointer's screen while placing on the remembered one is
	// how a panel ends up hanging off an edge.
	want := Point{X: -1000, Y: 500} // the left monitor, no desktop panels
	if area, ok := WorkArea(&want, ptr(Point{X: 1500, Y: 900}), monitors); !ok {
		t.Fatal("WorkArea found no monitor")
	} else if area != left.Work {
		t.Errorf("WorkArea = %v, want %v", area, left.Work)
	}

	// Without a usable remembered position it follows the pointer.
	gone := Point{X: 5000, Y: 5000}
	if area, ok := WorkArea(&gone, ptr(Point{X: 1500, Y: 900}), monitors); !ok {
		t.Fatal("WorkArea found no monitor")
	} else if area != primary.Work {
		t.Errorf("WorkArea = %v, want %v", area, primary.Work)
	}

	if _, ok := WorkArea(nil, nil, monitors); ok {
		t.Error("WorkArea claimed an area with neither a position nor a pointer")
	}
}
func TestOriginWithoutPointerOrRememberedPosition(t *testing.T) {
	// GTK passes no anchor when the tray gives it no click position: the panel
	// must be left to the window manager rather than moved to 0,0.
	if _, ok := Origin(Size{W: 620, H: 500}, nil, nil, PanelMargin, monitors); ok {
		t.Error("Origin placed the panel although neither a position nor a pointer was given")
	}
	// A remembered position on a monitor that is gone, with no pointer to fall
	// back to, is the same answer.
	want := Point{X: 5000, Y: 5000}
	if _, ok := Origin(Size{W: 620, H: 500}, &want, nil, PanelMargin, monitors); ok {
		t.Error("Origin fell back to a zero pointer")
	}
}
