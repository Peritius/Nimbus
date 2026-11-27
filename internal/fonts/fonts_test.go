package fonts

import (
	"image/color"
	"testing"
)

func TestGlyphRasterisation(t *testing.T) {
	runes := []rune{RuneForCode(0), RuneForCode(1), RuneForCode(95), '0', '+', '-'}
	col := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	for _, r := range runes {
		img := Glyph(r, 32, col)
		if img == nil {
			t.Errorf("Glyph for %c returned nil", r)
			continue
		}
		bounds := img.Bounds()
		if bounds.Dx() != 32 || bounds.Dy() != 32 {
			t.Errorf("Glyph for %c size = %dx%d, want 32x32", r, bounds.Dx(), bounds.Dy())
		}

		// Check that it's not completely transparent (has non-zero alpha pixels)
		hasVisiblePixels := false
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				if img.NRGBAAt(x, y).A > 0 {
					hasVisiblePixels = true
					break
				}
			}
			if hasVisiblePixels {
				break
			}
		}
		if !hasVisiblePixels {
			t.Errorf("Glyph for %c produced an entirely transparent image", r)
		}
	}
}

func TestIconForCode(t *testing.T) {
	if IconForCode(0) != WiDaySunny {
		t.Errorf("IconForCode(0) = %q, want %q", IconForCode(0), WiDaySunny)
	}
	if IconForCode(95) != WiThunderstorm {
		t.Errorf("IconForCode(95) = %q, want %q", IconForCode(95), WiThunderstorm)
	}
}
