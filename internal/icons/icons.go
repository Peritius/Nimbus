package icons

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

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
	var fg color.RGBA

	if isDark {
		bg = color.RGBA{R: 50, G: 50, B: 50, A: 220}
		if temp < 0 {
			fg = color.RGBA{R: 112, G: 176, B: 255, A: 255}
		} else if temp > 25 {
			fg = color.RGBA{R: 255, G: 153, B: 85, A: 255}
		} else {
			fg = color.RGBA{R: 255, G: 255, B: 255, A: 255}
		}
	} else {
		bg = color.RGBA{R: 240, G: 240, B: 240, A: 220}
		if temp < 0 {
			fg = color.RGBA{R: 0, G: 102, B: 204, A: 255}
		} else if temp > 25 {
			fg = color.RGBA{R: 204, G: 85, B: 0, A: 255}
		} else {
			fg = color.RGBA{R: 30, G: 30, B: 30, A: 255}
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

	face := basicfont.Face7x13
	adv := font.MeasureString(face, text)
	baseW := adv.Ceil()
	baseH := face.Metrics().Height.Ceil()

	targetH := float64(sz-4) * float64(fontScale) / 100.0
	if targetH < 8 {
		targetH = 8
	}
	maxH := float64(sz) * 0.85
	if targetH > maxH {
		targetH = maxH
	}

	scale := int(math.Ceil(targetH / float64(baseH)))
	if scale < 1 {
		scale = 1
	}
	if scale > 6 {
		scale = 6
	}

	small := image.NewRGBA(image.Rect(0, 0, baseW, baseH))
	fgUniform := image.NewUniform(fg)
	d := &font.Drawer{
		Dst:  small,
		Src:  fgUniform,
		Face: face,
		Dot:  fixed.P(0, face.Metrics().Ascent.Ceil()),
	}
	d.DrawString(text)

	scaledW := baseW * scale
	scaledH := baseH * scale
	big := image.NewRGBA(image.Rect(0, 0, scaledW, scaledH))

	for y := 0; y < scaledH; y++ {
		for x := 0; x < scaledW; x++ {
			big.Set(x, y, small.At(x/scale, y/scale))
		}
	}

	dstW := float64(scaledW)
	dstH := float64(scaledH)
	if dstW > float64(sz) {
		dstW = float64(sz)
	}
	if dstH > float64(sz) {
		dstH = float64(sz)
	}

	xOff := (float64(sz) - dstW) / 2
	yOff := (float64(sz) - dstH) / 2
	if xOff < 0 {
		xOff = 0
	}
	if yOff < 0 {
		yOff = 0
	}

	srcRect := image.Rectangle{Max: image.Point{X: scaledW, Y: scaledH}}
	dstRect := image.Rectangle{
		Min: image.Point{X: int(xOff), Y: int(yOff)},
		Max: image.Point{X: int(xOff + dstW), Y: int(yOff + dstH)},
	}

	draw.NearestNeighbor.Scale(img, dstRect, big, srcRect, draw.Over, nil)

	_ = code
	return img
}
