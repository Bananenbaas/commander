// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	_ "embed"
	"errors"
	"fmt"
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

// FontLicense is the license text that travels with the default font. The
// other built-in fonts have theirs next to it in fonts/.
func FontLicense() string { return fontLicense }

// ErrTitleTooLong is returned when a title does not fit at the smallest size.
var ErrTitleTooLong = errors.New("picture: title does not fit on the button")

// Style describes a built-in button picture.
type Style struct {
	Color  color.NRGBA // frame, accents and symbol color
	Symbol image.Image // optional, white on transparent; tinted with Color
	Title  string
	// TitleAt is where the title's center is; unset, the title is in the
	// band at the bottom.
	TitleAt Place
	// TitleSize is SizeSmall, SizeMedium or SizeLarge; "" is SizeMedium.
	TitleSize string
	// Font is a built-in font's name (see Fonts), the absolute path of a
	// font file, or "" for DefaultFont.
	Font string
}

// Place is a point of the picture as fractions of its width and height,
// 0 to 1. The zero Place is unset.
type Place struct {
	X, Y float64
	Set  bool
}

// The title sizes.
const (
	SizeSmall  = "small"
	SizeMedium = "medium"
	SizeLarge  = "large"
)

// titleSizes are the largest and smallest pixel sizes of each title size:
// a title is drawn at the largest that fits titleMaxW. Medium is the size
// every title had before the size could be chosen.
var titleSizes = map[string][2]int{
	SizeSmall:  {17, 13},
	SizeMedium: {maxTitle, minTitle},
	SizeLarge:  {30, minTitle},
}

// ValidSize reports whether s is a title size; "" counts as medium.
func ValidSize(s string) bool {
	_, ok := titleSizes[s]
	return ok || s == ""
}

const (
	ss        = 4 // supersampling factor
	maxTitle  = 23
	minTitle  = 17
	titleMaxW = 136
	bandTop   = 114
	bandBot   = 146
	outlineR  = 2
)

func loadFont() (*opentype.Font, error) {
	return LoadFont("")
}

func newFace(f *opentype.Font, px int) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{
		Size: float64(px * ss), DPI: 72, Hinting: font.HintingNone,
	})
}

// Render draws the built-in button style at 4x and box-filters it down.
func Render(s Style) (*image.NRGBA, error) {
	big := image.NewRGBA(image.Rect(0, 0, W*ss, H*ss))
	const k = 130 + 111 - 20
	inset := 4 * math.Sqrt2

	// Shapes are tested at the center of each supersampled pixel.
	inFrame := func(x, y float64) bool {
		return x >= 12 && x <= 130 && y >= 3 && y <= 111 && x+y <= k
	}
	inInner := func(x, y float64) bool {
		return x >= 16 && x <= 126 && y >= 7 && y <= 107 && x+y <= k-inset
	}
	inAccent := func(x, y float64) bool {
		if x > 130 || y > 111 {
			return false
		}
		d := x + y - k
		return (d >= 5 && d <= 9) || (d >= 13 && d <= 17)
	}

	black82 := color.RGBA{0, 0, 0, uint8(math.Round(0.82 * 255))}
	col := premul(s.Color)
	for py := 0; py < H*ss; py++ {
		y := (float64(py) + 0.5) / ss
		for px := 0; px < W*ss; px++ {
			x := (float64(px) + 0.5) / ss
			switch {
			case inInner(x, y):
				big.SetRGBA(px, py, black82)
			case inFrame(x, y), inAccent(x, y):
				big.SetRGBA(px, py, col)
			}
		}
	}

	if s.Symbol != nil {
		box := image.Rect(24*ss, 15*ss, 118*ss, 99*ss)
		sym := fitInto(s.Symbol, box.Dx(), box.Dy())
		tint := image.NewRGBA(sym.Bounds())
		for i := 0; i < len(sym.Pix); i += 4 {
			a := uint32(sym.Pix[i+3]) * uint32(s.Color.A) / 255
			tint.Pix[i] = uint8(uint32(s.Color.R) * a / 255)
			tint.Pix[i+1] = uint8(uint32(s.Color.G) * a / 255)
			tint.Pix[i+2] = uint8(uint32(s.Color.B) * a / 255)
			tint.Pix[i+3] = uint8(a)
		}
		draw.Draw(big, box, tint, image.Point{}, draw.Over)
	}

	if s.Title != "" {
		if err := drawTitle(big, s); err != nil {
			return nil, err
		}
	}
	return downsample(big), nil
}

func premul(c color.NRGBA) color.RGBA {
	r, g, b, a := c.RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

// TitleFits reports whether s.Title fits on the button at its title size,
// as Render draws it; an empty title fits. It fails only for a size or a
// font Render would refuse too.
func TitleFits(s Style) (bool, error) {
	if s.Title == "" {
		return true, nil
	}
	size := s.TitleSize
	if size == "" {
		size = SizeMedium
	}
	sizes, ok := titleSizes[size]
	if !ok {
		return false, fmt.Errorf("picture: unknown title size %q", s.TitleSize)
	}
	f, err := LoadFont(s.Font)
	if err != nil {
		return false, err
	}
	fc, err := newFace(f, sizes[1])
	if err != nil {
		return false, ErrBadFont
	}
	defer fc.Close()
	return font.MeasureString(fc, s.Title) <= fixed.I(titleMaxW*ss), nil
}

func drawTitle(dst *image.RGBA, s Style) error {
	title := s.Title
	sizes, ok := titleSizes[s.TitleSize]
	if s.TitleSize == "" {
		sizes, ok = titleSizes[SizeMedium], true
	}
	if !ok {
		return fmt.Errorf("picture: unknown title size %q", s.TitleSize)
	}
	f, err := LoadFont(s.Font)
	if err != nil {
		return err
	}
	var face font.Face
	for px := sizes[0]; px >= sizes[1]; px-- {
		fc, err := newFace(f, px)
		if err != nil {
			return ErrBadFont
		}
		w := font.MeasureString(fc, title)
		if w <= fixed.I(titleMaxW*ss) {
			face = fc
			break
		}
		fc.Close()
	}
	if face == nil {
		return ErrTitleTooLong
	}
	defer face.Close()

	w := font.MeasureString(face, title)
	capH := face.Metrics().CapHeight
	if capH <= 0 {
		// A font without a cap height: about that of most fonts.
		capH = face.Metrics().Ascent * 7 / 10
	}
	// Unset, the title is centered in the band at the bottom.
	centerY := fixed.I((bandTop + bandBot) * ss / 2)
	x := (fixed.I(W*ss) - w) / 2
	if s.TitleAt.Set {
		x = fixed.Int26_6(math.Round(clamp01(s.TitleAt.X)*W*ss*64)) - w/2
		centerY = fixed.Int26_6(math.Round(clamp01(s.TitleAt.Y) * H * ss * 64))
	}
	y := centerY + capH/2
	// The default title, as drawn before it could be moved, sized or set in
	// another font, keeps its exact place; every other one is kept inside
	// the picture, outline included.
	if s.TitleAt.Set || (s.TitleSize != "" && s.TitleSize != SizeMedium) || (s.Font != "" && s.Font != DefaultFont) {
		ink, _ := font.BoundString(face, title)
		x = keepInside(x, ink.Min.X, ink.Max.X, fixed.I(W*ss))
		y = keepInside(y, ink.Min.Y, ink.Max.Y, fixed.I(H*ss))
	}

	mask := image.NewAlpha(dst.Bounds())
	d := &font.Drawer{Dst: mask, Src: image.Opaque, Face: face, Dot: fixed.Point26_6{X: x, Y: y}}
	d.DrawString(title)

	// Outline: dilate the mask by a disc of radius 2 px at 4x.
	r := outlineR * ss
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
	// 90% black through the dilated mask, then the white text through its own.
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(color.RGBA{0, 0, 0, 255}), image.Point{},
		scaleAlpha(out, 0.9), image.Point{}, draw.Over)
	draw.DrawMask(dst, dst.Bounds(), image.White, image.Point{}, mask, image.Point{}, draw.Over)
	return nil
}

// keepInside moves pos so that the ink from pos+lo to pos+hi, with the
// outline around it, lies within 0 and limit; ink wider than that is
// centered.
func keepInside(pos, lo, hi, limit fixed.Int26_6) fixed.Int26_6 {
	pad := fixed.I(outlineR * ss)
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

// downsample box-filters a 4x premultiplied image to 1x straight alpha.
func downsample(big *image.RGBA) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, W, H))
	const n = ss * ss
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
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
