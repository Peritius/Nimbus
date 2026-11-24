// Package panelspec holds the forecast panel's layout metrics.
//
// The panel is drawn by three renderers - GTK, Win32 and Qt - and the three are
// meant to look like one product, so every number that shapes the table is
// stated here and nowhere else. Before this package the same values were written
// four times (the GTK constants, the GTK stylesheet, the Win32 constants and the
// Qt shim) and they had already drifted apart: the page's top padding was 4 on
// GTK and Qt and 6 on Win32, and the header rule was 2px in the stylesheet and
// 1px in the Win32 layout.
//
// The units are the ones each renderer needs. Layout lengths are logical pixels
// at 96 DPI, which Win32 scales to the window's real DPI at layout time and GTK
// and Qt scale themselves. Font sizes are typographic points, because that is
// what all three toolkits take.
package panelspec

const (
	// Width is the panel's width in layout pixels. It is a minimum rather than a
	// fixed size: the panel hugs its content vertically and may grow wider than
	// this if a locale's captions demand it.
	Width = 620

	// SymbolPt is the weather symbol's size in points. The glyph is rasterised at
	// whatever size is asked for, so a HiDPI screen gets scale times as many
	// pixels rather than the nearest available asset.
	SymbolPt = 20

	// RowGapY and ColGapX are the grid's spacing. They live in Go rather than in
	// the GTK stylesheet because GTK grid spacing is a widget property, not a
	// style property.
	RowGapY = 6
	ColGapX = 18

	// PagePad is the page's padding on the sides and at the bottom; PagePadTop is
	// the smaller padding above the table.
	PagePad    = 14
	PagePadTop = 4

	// TheadPt and CellPt are the table's two font sizes. They are equal on
	// purpose: a header row that shouts is a card-layout habit, and weight alone
	// separates it from the data.
	TheadPt = 11
	CellPt  = 11

	// RulePx is the thickness of the rule under the captions, HairlinePx the
	// thickness of the separators between data rows. Two weights, because a theme
	// paints both in the same separator colour and the table's hierarchy would
	// otherwise vanish into one indistinguishable line.
	RulePx     = 2
	HairlinePx = 1

	// PanelMargin is the clearance between the panel and the work-area edges it
	// is placed against.
	PanelMargin = 12

	// NumCols is the width of i18n.ForecastHeaders(). It is a constant rather
	// than len(headers) because the geometry is an array: a locale that returned
	// a different number of captions would otherwise index past it.
	NumCols = 5

	// ColCond is the column drawn in the symbol face instead of the text face.
	ColCond = 1
)
