// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	_ "embed"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed fonts/OFL.txt
var fontLicense string

func FontLicense() string { return fontLicense }

var ErrTitleTooLong = errors.New("picture: title does not fit on the button")

type Style struct {
	Shape       Shape
	NoFrame     bool
	HideTitle   bool
	SymbolSize  int
	TitleColor  color.NRGBA
	HasSymbol   bool
	Color       color.NRGBA
	Symbol      image.Image
	Dim         bool
	Title       string
	TitleAt     Place
	PictureText bool
	TitleOnKey  bool
	TitleSize   string
	Font        string
}

type Place struct {
	X, Y float64
	Set  bool
}

const (
	SizeSmall  = "small"
	SizeMedium = "medium"
	SizeLarge  = "large"
)

func ValidSize(s string) bool {
	_, ok := titleSizes[s]
	return ok || s == ""
}

const (
	ss        = 4
	maxTitle  = 23
	minTitle  = 17
	titleMaxW = 136
	bandTop   = 114
	bandBot   = 146
	outlineR  = 2

	dimPercent = 40
)

func loadFont() (*opentype.Font, error) {
	return LoadFont("")
}

func newFace(f *opentype.Font, px int) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{
		Size: float64(px * ss), DPI: 72, Hinting: font.HintingNone,
	})
}

const Large = ss

func Render(s Style) (*image.NRGBA, error) {
	big, err := drawBig(s)
	if err != nil {
		return nil, err
	}
	return downsample(big), nil
}

func RenderLarge(s Style) (*image.NRGBA, error) {
	big, err := drawBig(s)
	if err != nil {
		return nil, err
	}
	out := image.NewNRGBA(big.Bounds())
	draw.Draw(out, out.Bounds(), big, image.Point{}, draw.Src)
	return out, nil
}

func drawBig(s Style) (*image.RGBA, error) {
	bounds := s.Shape.bounds()
	big := image.NewRGBA(image.Rect(0, 0, bounds.Dx()*ss, bounds.Dy()*ss))
	p := placementOf(s)
	if !p.frame.Empty() {
		drawFrame(big, p.frame, s.Color)
	}
	if s.Symbol != nil {
		drawSymbol(big, s, p.symbol)
	}
	if !s.HideTitle && s.Title != "" {
		if err := drawTitle(big, s); err != nil {
			return nil, err
		}
	}
	return big, nil
}

func drawFrame(big *image.RGBA, box image.Rectangle, ink color.NRGBA) {
	scale := float64(box.Dx()) / 118
	left, top, right, bottom := float64(box.Min.X), float64(box.Min.Y), float64(box.Max.X), float64(box.Max.Y)
	corner, line := 20*scale, 4*scale
	if box.Dx() == KeySide {
		corner, line, scale = 15, 3, 0.75
	}
	cut := right + bottom - corner
	inset := line * math.Sqrt2

	inFrame := func(x, y float64) bool {
		return x >= left && x <= right && y >= top && y <= bottom && x+y <= cut
	}
	inInner := func(x, y float64) bool {
		return x >= left+line && x <= right-line && y >= top+line && y <= bottom-line && x+y <= cut-inset
	}
	inAccent := func(x, y float64) bool {
		if x > right || y > bottom {
			return false
		}
		d := (x + y - cut) / scale
		return (d >= 5 && d <= 9) || (d >= 13 && d <= 17)
	}

	black82 := color.RGBA{0, 0, 0, uint8(math.Round(0.82 * 255))}
	col := premul(ink)
	for py := 0; py < big.Rect.Max.Y; py++ {
		y := (float64(py) + 0.5) / ss
		for px := 0; px < big.Rect.Max.X; px++ {
			x := (float64(px) + 0.5) / ss
			switch {
			case inInner(x, y):
				big.SetRGBA(px, py, black82)
			case inFrame(x, y), inAccent(x, y):
				big.SetRGBA(px, py, col)
			}
		}
	}
}

func drawSymbol(big *image.RGBA, s Style, box image.Rectangle) {
	sym := fitInto(s.Symbol, box.Dx(), box.Dy())
	tint := image.NewRGBA(sym.Bounds())
	opacity := uint32(s.Color.A)
	if s.Dim {
		opacity = opacity * dimPercent / 100
	}
	for i := 0; i < len(sym.Pix); i += 4 {
		a := uint32(sym.Pix[i+3]) * opacity / 255
		tint.Pix[i] = uint8(uint32(s.Color.R) * a / 255)
		tint.Pix[i+1] = uint8(uint32(s.Color.G) * a / 255)
		tint.Pix[i+2] = uint8(uint32(s.Color.B) * a / 255)
		tint.Pix[i+3] = uint8(a)
	}
	if s.NoFrame {
		draw.Draw(big, box, tint, image.Point{}, draw.Src)
		outlineSymbol(big, box, tint)
		return
	}
	draw.Draw(big, box, tint, image.Point{}, draw.Over)
}

func outlineSymbol(dst *image.RGBA, box image.Rectangle, tint *image.RGBA) {
	for i := range 16 {
		angle := float64(i) * math.Pi / 8
		shift := image.Pt(int(math.Round(2*ss*math.Cos(angle))), int(math.Round(2*ss*math.Sin(angle))))
		at := box.Add(shift)
		area := at.Intersect(dst.Bounds())
		for y := area.Min.Y; y < area.Max.Y; y++ {
			from := tint.PixOffset(area.Min.X-at.Min.X, y-at.Min.Y)
			to := dst.PixOffset(area.Min.X, y)
			src := tint.Pix[from : from+area.Dx()*4]
			row := dst.Pix[to : to+len(src)]
			for x := 3; x < len(src); x += 4 {
				row[x] = max(row[x], src[x])
			}
		}
	}
}

func premul(c color.NRGBA) color.RGBA {
	r, g, b, a := c.RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

func drawTitle(dst *image.RGBA, s Style) error {
	lines, err := titleLines(s)
	if err != nil || len(lines) == 0 {
		return err
	}
	mask := image.NewAlpha(dst.Bounds())
	for _, l := range lines {
		d := &font.Drawer{Dst: mask, Src: image.Opaque, Face: l.face, Dot: fixed.Point26_6{X: l.x, Y: l.y}}
		d.DrawString(l.text)
		l.face.Close()
	}

	r := outlineR * ss
	if s.Shape == DisplayPad && !s.NoFrame && !(s.TitleOnKey && s.TitleAt.Set) {
		fill, _ := titleInk(s.TitleColor)
		draw.DrawMask(dst, dst.Bounds(), image.NewUniform(fill), image.Point{}, mask, image.Point{}, draw.Over)
		return nil
	}
	var offs []image.Point
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dy*dy <= r*r {
				offs = append(offs, image.Pt(dx, dy))
			}
		}
	}
	out := image.NewAlpha(dst.Bounds())
	b := dst.Bounds()
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			a := mask.AlphaAt(px, py).A
			if a == 0 {
				continue
			}
			for _, o := range offs {
				qx, qy := px+o.X, py+o.Y
				if qx < b.Min.X || qx >= b.Max.X || qy < b.Min.Y || qy >= b.Max.Y {
					continue
				}
				if out.AlphaAt(qx, qy).A < a {
					out.SetAlpha(qx, qy, color.Alpha{a})
				}
			}
		}
	}
	fill, outline := titleInk(s.TitleColor)
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(outline), image.Point{},
		scaleAlpha(out, 0.9), image.Point{}, draw.Over)
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(fill), image.Point{}, mask, image.Point{}, draw.Over)
	return nil
}

func keepInside(pos, lo, hi, limit fixed.Int26_6) fixed.Int26_6 {
	return keepClear(pos, lo, hi, limit, fixed.I(outlineR*ss))
}

func keepClear(pos, lo, hi, limit, pad fixed.Int26_6) fixed.Int26_6 {
	if hi-lo+2*pad >= limit {
		return (limit-(hi-lo))/2 - lo
	}
	if pos+lo-pad < 0 {
		pos = pad - lo
	}
	if pos+hi+pad > limit {
		pos = limit - pad - hi
	}
	return pos
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func scaleAlpha(a *image.Alpha, f float64) *image.Alpha {
	r := image.NewAlpha(a.Bounds())
	for i, v := range a.Pix {
		r.Pix[i] = uint8(math.Round(float64(v) * f))
	}
	return r
}

func downsample(big *image.RGBA) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, big.Rect.Dx()/ss, big.Rect.Dy()/ss))
	const n = ss * ss
	for y := 0; y < out.Rect.Dy(); y++ {
		for x := 0; x < out.Rect.Dx(); x++ {
			var r, g, b, a uint32
			for j := 0; j < ss; j++ {
				row := big.Pix[(y*ss+j)*big.Stride+x*ss*4:]
				for i := 0; i < ss; i++ {
					r += uint32(row[i*4])
					g += uint32(row[i*4+1])
					b += uint32(row[i*4+2])
					a += uint32(row[i*4+3])
				}
			}
			o := out.Pix[y*out.Stride+x*4:]
			if a == 0 {
				continue
			}
			o[0] = uint8((r*255 + a/2) / a)
			o[1] = uint8((g*255 + a/2) / a)
			o[2] = uint8((b*255 + a/2) / a)
			o[3] = uint8((a + n/2) / n)
		}
	}
	return out
}
