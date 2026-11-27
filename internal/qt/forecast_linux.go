//go:build linux && qt

package qt

import (
	"log"

	"github.com/Peritius/Nimbus/internal/fonts"
	"github.com/Peritius/Nimbus/internal/gui"
	"github.com/Peritius/Nimbus/internal/i18n"
	"github.com/Peritius/Nimbus/internal/panelctl"
	"github.com/Peritius/Nimbus/internal/panelspec"
	"github.com/Peritius/Nimbus/internal/weather"
)

// The 7-day forecast panel, Qt edition.
//
// This file is the rendering half: format the columns, measure the panel, decide
// where it goes, and answer panelctl's four questions - is it up, show it,
// update it, close it. The life cycle itself (toggle, wait for the first fetch,
// fallback to a direct request, subscribe to weather.UpdateCh) lives in
// internal/panelctl, the same as for GTK.
//
// The window itself - the table, the drag, the callbacks - is in qtshim/shim.cpp,
// because that is the half that has to be written in C++.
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
// thread, like the request it was opened under: the table is formatted from
// panelReq, which a refresh reuses.
var (
	panelUp   bool
	panelReq  *gui.Forecast
	panelLang i18n.Lang
)

// qtPanel is this backend's panelctl.Renderer. The life cycle - toggle, cache
// wait, fallback and the update subscription - lives in internal/panelctl; this
// type only answers the Qt questions.
type qtPanel struct {
	// at is the pointer anchor for the panel that may follow. It is sampled in
	// Up, which runs at click time, rather than after the fetch: the request in
	// between can take up to ten seconds, by which time the pointer may be on
	// another monitor entirely.
	at *panelspec.Point
}

// Up reports whether a panel is on screen right now, and captures the pointer
// anchor for the panel that may follow. The read happens on the Qt thread
// because the cursor is toolkit state.
func (p *qtPanel) Up() bool {
	var up bool
	if !invoke(func() {
		if panelUp {
			up = true
			return
		}
		var x, y int32
		if qtPointer(&x, &y) != 0 {
			p.at = &panelspec.Point{X: int(x), Y: int(y)}
		}
	}) {
		// The Qt loop is unreachable: there is no panel and no anchor either.
		return false
	}
	return up
}

// Show builds the panel. The remembered position and the anchor are both in the
// request and the anchor; buildPanel decides between them through
// panelspec.Origin, shared with the other two backends.
func (p *qtPanel) Show(s panelctl.Spec) {
	l := i18n.ParseLang(s.Req.Lang)
	invoke(func() { buildPanel(s.Rows, s.Req, l, p.at) })
}

// Update replaces the table of the open panel in place. The window is not
// rebuilt: that is what used to make the panel flicker and jump.
func (p *qtPanel) Update(rows []weather.DailyForecast) {
	invoke(func() { refreshPanel(rows) })
}

// Close dismisses the panel through its own closer, so a position the user
// dragged to is still reported.
func (p *qtPanel) Close() {
	invoke(func() { qtPanelClose() })
}

// Forecast opens the panel, or closes the one that is up. It returns
// immediately: the fetch and the update subscription are panelctl's business,
// and the caller is the tray's single menu-dispatch loop.
func (backend) Forecast(req gui.Forecast) {
	panelctl.Open(&qtPanel{}, req)
}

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
func refreshPanel(data []weather.DailyForecast) {
	if !panelUp || panelReq == nil {
		return
	}
	fillPanel(data, *panelReq, panelLang)
	if qtPanelUpdate() == 0 {
		log.Print("qt: the forecast update found no panel; treating it as closed")
		panelUp = false
	}
}

// buildPanel hands the shim a finished table and the callback the window answers
// through, then measures and places it. Qt thread only.
func buildPanel(data []weather.DailyForecast, req gui.Forecast, l i18n.Lang, at *panelspec.Point) {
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

	panelReq = &req
	panelLang = l
	fillPanel(data, req, l)
	placePanel(id, req, at)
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
// the anchor and the monitor rectangles, then the position.
//
// at is the anchor sampled when the tray click arrived, not now: the fetch in
// between may have taken ten seconds, and the pointer is not where the user
// clicked any more. It is still sampled even when the request carries a
// remembered position, because At is honoured only if a monitor still contains
// it.
//
// Qt thread only.
func placePanel(id uint64, req gui.Forecast, at *panelspec.Point) {
	var w, h int32
	if qtPanelSize(&w, &h) == 0 {
		return
	}

	var want *panelspec.Point
	if req.At != nil {
		want = &panelspec.Point{X: req.At.X, Y: req.At.Y}
	}

	var have, x, y int32
	if p, ok := panelspec.Origin(
		panelspec.Size{W: int(w), H: int(h)},
		want, at, panelspec.PanelMargin, monitorAt,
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
