package panelspec

// The panel's placement. This arithmetic used to exist three times - GTK's
// corner/clampToArea, Win32's panelCorner/clampToWork and Qt's Panel::place - and
// the third copy is why the Qt panel used to jump back to a saved position, or to
// the pointer, when it was rebuilt. It lives here now, once, and each renderer
// only supplies the monitor geometry and work area it can see.

// Point is a screen coordinate.
type Point struct{ X, Y int }

// Size is a panel size in layout pixels.
type Size struct{ W, H int }

// Rect is a screen rectangle. W and H are used rather than right/bottom edges so
// that the arithmetic is the same on all three platforms: Win32 and Qt both
// expose RECT and QRect with edges, and both convert at the boundary.
type Rect struct {
	X, Y, W, H int
}

// Contains reports whether a point lies inside the rectangle. The left and top
// edges belong to it, the right and bottom edges do not, which is what makes a
// point exactly one pixel past the edge read as off the monitor - the case a
// saved position on an unplugged display turns into.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Monitor is what a placement decision needs to know about one display: the
// whole geometry, for answering "is this point on that monitor at all", and the
// work area, for clamping into what the desktop panels leave free.
//
// The two are different rectangles and the difference is load-bearing. A panel
// dropped with its top-left corner under a 24px top panel is still on that
// monitor, so the position must be kept and clamped back into view; testing
// containment against the work area instead would read that point as off-screen
// and throw the drag away. That is the parity gap the Win32 and GTK backends
// used to disagree about.
type Monitor struct {
	Geometry Rect
	Work     Rect
}

// MonitorAt answers the monitor under a point, if there is one.
type MonitorAt func(x, y int) (Monitor, bool)

// Origin decides where the panel goes and reports whether a position was found.
//
// The remembered position wins when a monitor still contains it; it is clamped
// into that monitor's work area, because a resolution change or a dock appearing
// can leave a legitimate position with most of the panel off an edge, and a panel
// whose close button is off-screen cannot be closed from the window at all.
//
// Otherwise the panel goes to the work-area corner on the same side as the
// pointer, so it opens towards the middle of the screen rather than off its edge.
// The work area is deliberately not the monitor geometry: the difference is
// exactly the desktop panels, and ignoring it puts the forecast underneath them.
//
// A nil pointer means the click position was never known - the GTK panel does not
// know where it was clicked when the tray reports no anchor - and is not the same
// as a pointer at 0,0.
//
// margin is the clearance from the work-area edges and is a parameter because
// Win32 works in physical pixels and scales every metric by the monitor DPI,
// while GTK and Qt lay out in device-independent pixels.
//
// A false return means no position could be decided: either no monitor contains
// the remembered position and there is no pointer to fall back to, or no monitor
// contains the pointer. The caller should then leave the window wherever its
// window manager put it, which is what a Wayland session does, where a client
// cannot know its own position at all.
func Origin(size Size, want *Point, pointer *Point, margin int, monitorAt MonitorAt) (Point, bool) {
	mon, at, remembered, ok := target(want, pointer, monitorAt)
	if !ok {
		return Point{}, false
	}
	if remembered {
		return clamp(at, size, mon.Work), true
	}
	return corner(at, size, mon.Work, margin), true
}

// WorkArea answers the work area the panel will be placed against, without
// needing the panel's size. Win32 needs it before the layout is built, because
// the layout is shrunk to fit that area and only then measured.
//
// It is the same monitor choice Origin makes, and it has to stay that way: a
// panel fitted to one screen and placed on another is how it ends up hanging
// off an edge.
func WorkArea(want *Point, pointer *Point, monitorAt MonitorAt) (Rect, bool) {
	mon, _, _, ok := target(want, pointer, monitorAt)
	if !ok {
		return Rect{}, false
	}
	return mon.Work, true
}

// target answers the monitor the panel belongs to, the point its placement is
// anchored at, and whether that point is a remembered position rather than the
// pointer.
func target(want *Point, pointer *Point, monitorAt MonitorAt) (mon Monitor, at Point, remembered, ok bool) {
	if want != nil {
		if m, found := monitorAt(want.X, want.Y); found && m.Geometry.Contains(want.X, want.Y) {
			return m, *want, true, true
		}
	}
	if pointer == nil {
		return Monitor{}, Point{}, false, false
	}
	m, found := monitorAt(pointer.X, pointer.Y)
	if !found {
		return Monitor{}, Point{}, false, false
	}
	return m, *pointer, false, true
}

// clamp slides a remembered origin until the whole panel is inside the work
// area.
//
// The lower bounds are applied last on purpose. When the panel is larger than
// the work area - a small screen with a large font scale - the upper bound comes
// out below the lower one, and the top-left corner is then the only answer worth
// having: the header row and the first days stay readable, whereas honouring the
// bottom edge would push exactly those off the top.
func clamp(p Point, size Size, area Rect) Point {
	x, y := p.X, p.Y
	if x+size.W > area.X+area.W {
		x = area.X + area.W - size.W
	}
	if y+size.H > area.Y+area.H {
		y = area.Y + area.H - size.H
	}
	if x < area.X {
		x = area.X
	}
	if y < area.Y {
		y = area.Y
	}
	return Point{X: x, Y: y}
}

// corner picks the work-area corner on the same side as the pointer.
//
// The result is clamped to the work area's own origin, which matters when the
// panel is wider or taller than the area: the arithmetic above then produces a
// negative origin, and the panel would open with its header row and first days
// off the top or left edge, where nothing clamps it afterwards. Showing the
// top-left corner of an oversized panel is the lesser evil.
func corner(pointer Point, size Size, area Rect, margin int) Point {
	x := area.X + margin
	if pointer.X > area.X+area.W/2 {
		x = area.X + area.W - size.W - margin
	}
	y := area.Y + margin
	if pointer.Y > area.Y+area.H/2 {
		y = area.Y + area.H - size.H - margin
	}
	if x < area.X {
		x = area.X
	}
	if y < area.Y {
		y = area.Y
	}
	return Point{X: x, Y: y}
}
