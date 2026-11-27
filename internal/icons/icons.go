package icons

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/Peritius/Nimbus/internal/fonts"
)

var (
	parseOnce  sync.Once
	parsedFont *sfnt.Font
	parseErr   error
)

func getFont() (*sfnt.Font, error) {
	parseOnce.Do(func() {
		parsedFont, parseErr = sfnt.Parse(fonts.TTF())
	})
	return parsedFont, parseErr
}

func tempStr(temp float64) string {
	t := int(math.Round(temp))
	if t > 0 {
		return fmt.Sprintf("+%d", t)
	}
	return fmt.Sprintf("%d", t)
}

func Generate(temp float64, code int, theme string) []byte {
	return MakeIcon(temp, code, theme, 100)
}

func GenerateScale(temp float64, code int, theme string, fontScale int) []byte {
	return MakeIcon(temp, code, theme, fontScale)
}

// Placeholder is the icon for "no reading": a dash where the temperature would
// be. It exists because the tray needs an icon before the first fetch lands, and
// when the last reading has gone stale there is nothing truthful to draw - a
// made-up number is worse than a dash, which is what the tray used to paint.
func Placeholder(fontScale int) []byte {
	return encodeIcon(
		renderText("-", 32, fontScale, 0, 0, "dark"),
		renderText("-", 64, fontScale, 0, 0, "dark"),
	)
}

func MakeIcon(temp float64, code int, theme string, fontScale int) []byte {
	text := tempStr(temp)
	s32 := renderText(text, 32, fontScale, temp, code, theme)
	s64 := renderText(text, 64, fontScale, temp, code, theme)
	return encodeIcon(s32, s64)
}

func renderText(text string, sz int, fontScale int, temp float64, code int, theme string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, sz, sz))

	isDark := theme != "light"
	var bg color.RGBA
	var fg color.NRGBA

	if isDark {
		bg = color.RGBA{R: 50, G: 50, B: 50, A: 220}
		if temp < 0 {
			fg = color.NRGBA{R: 112, G: 176, B: 255, A: 255}
		} else if temp > 25 {
			fg = color.NRGBA{R: 255, G: 153, B: 85, A: 255}
		} else {
			fg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		}
	} else {
		bg = color.RGBA{R: 240, G: 240, B: 240, A: 220}
		if temp < 0 {
			fg = color.NRGBA{R: 0, G: 102, B: 204, A: 255}
		} else if temp > 25 {
			fg = color.NRGBA{R: 204, G: 85, B: 0, A: 255}
		} else {
			fg = color.NRGBA{R: 30, G: 30, B: 30, A: 255}
		}
	}

	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			r := sz / 8
			tl := (x-r)*(x-r)+(y-r)*(y-r) > r*r && x < r && y < r
			tr := (x-(sz-1-r))*(x-(sz-1-r))+(y-r)*(y-r) > r*r && x >= sz-r && y < r
			bl := (x-r)*(x-r)+(y-(sz-1-r))*(y-(sz-1-r)) > r*r && x < r && y >= sz-r
			br := (x-(sz-1-r))*(x-(sz-1-r))+(y-(sz-1-r))*(y-(sz-1-r)) > r*r && x >= sz-r && y >= sz-r
			if !tl && !tr && !bl && !br {
				img.Set(x, y, bg)
			}
		}
	}

	fontParsed, err := getFont()
	if err != nil {
		return img
	}

	targetH := float64(sz-4) * float64(fontScale) / 100.0
	if targetH < 8 {
		targetH = 8
	}
	if targetH > float64(sz)*0.85 {
		targetH = float64(sz) * 0.85
	}

	em := targetH * 1.3
	face, err := opentype.NewFace(fontParsed, &opentype.FaceOptions{
		Size: em, DPI: 72, Hinting: font.HintingFull,
	})
	if err != nil {
		return img
	}
	defer face.Close()

	d := &font.Drawer{
		Face: face,
	}
	adv := d.MeasureString(text)
	textW := adv.Ceil()
	metrics := face.Metrics()
	textH := (metrics.Ascent - metrics.Descent).Ceil()

	if textW <= 0 || textH <= 0 {
		return img
	}

	textImg := image.NewNRGBA(image.Rect(0, 0, textW+4, textH+4))
	d.Dst = textImg
	d.Src = image.NewUniform(fg)
	d.Dot = fixed.Point26_6{
		X: fixed.I(2),
		Y: metrics.Ascent,
	}
	d.DrawString(text)

	xOff := (sz - textW) / 2
	yOff := (sz - textH) / 2

	draw.Draw(img, image.Rect(xOff, yOff, xOff+textW+4, yOff+textH+4), textImg, image.Point{}, draw.Over)

	_ = code // reserved for condition/accent styling if needed

	return img
}
