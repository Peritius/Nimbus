package icons

import (
	"image/color"
	"testing"

	"github.com/Peritius/Nimbus/internal/fonts"
)

func TestGlyphAvailability(t *testing.T) {
	for _, r := range "+-0123456789" {
		img := fonts.Glyph(r, 32, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		if img == nil {
			t.Errorf("glyph for %c returned nil", r)
		}
	}
}

func TestMakeIcon(t *testing.T) {
	tests := []struct {
		temp  float64
		code  int
		theme string
		scale int
	}{
		{22.5, 0, "dark", 100},
		{-5.0, 71, "light", 80},
		{30.0, 1, "auto", 120},
	}

	for _, tc := range tests {
		pngBytes := MakeIcon(tc.temp, tc.code, tc.theme, tc.scale)
		if len(pngBytes) == 0 {
			t.Errorf("MakeIcon(temp=%f, code=%d, theme=%q, scale=%d) returned empty bytes", tc.temp, tc.code, tc.theme, tc.scale)
		}
	}
}

func TestPlaceholder(t *testing.T) {
	pngBytes := Placeholder(100)
	if len(pngBytes) == 0 {
		t.Error("Placeholder returned empty bytes")
	}
}
