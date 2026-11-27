// Package appicon holds the artwork every Nimbus window is drawn with, and
// nothing else.
//
// It is a package of its own for one blunt reason: go:embed can only reach files
// in its own directory, so an asset two backends need cannot live inside either
// of them. The icons used to be embedded in internal/ui, which put them behind
// that package's build tags - and the Qt build, which excludes the GTK files,
// ended up with no window icon at all while every other build had one. Copying
// the PNGs into a second directory would have fixed the symptom and left two
// sets of artwork to keep in step. The About wordmark came here later for the
// same reason, when the Qt About box grew one.
//
// Not to be confused with internal/icons, which GENERATES the tray glyph from
// the current temperature. This is the fixed application artwork.
package appicon

import _ "embed"

// Both sizes come from nimbusicon.ico, the same artwork the Windows build uses:
// 32 is the icon's own frame, drawn for title bars, and 128 covers the window
// switcher and HiDPI without the window manager having to rescale the small one.
//
//go:embed appicon32.png
var png32 []byte

//go:embed appicon128.png
var png128 []byte

// aboutLogo.png is the wordmark the About box draws above the title. It is not
// an application icon - it is 96x52 and has a transparent background - which is
// why it is not in All: a window manager would scale it into a square and
// letterbox it.
//
//go:embed about_logo.png
var about []byte

// PNG32 and PNG128 are the encoded artwork. They return the package's own
// slices; every caller either decodes them or hands them to a toolkit that
// copies them, and nothing writes to them.
func PNG32() []byte { return png32 }

func PNG128() []byte { return png128 }

// About returns the About box's wordmark, encoded as PNG. Same contract as
// PNG32: the slice is the package's own and must not be written to.
func About() []byte { return about }

// All returns both, smallest first, for a caller that installs every size a
// window manager might ask for.
func All() [][]byte { return [][]byte{png32, png128} }
