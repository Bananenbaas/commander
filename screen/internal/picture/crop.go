// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"image"
	"math"

	"golang.org/x/image/draw"
)

// Crop says which part of an own picture shows in its space. The zero Crop
// is Fit: the whole picture, centered, as FitInto draws it.
type Crop struct {
	// Zoom is 1 for Fit (0 counts as 1); larger values zoom in. Drawn, it
	// is at most PastFill times Fill (see MaxZoomFor).
	Zoom float64
	// At is the point of the picture shown at the center of the space, as
	// fractions of its width and height; unset, the center. It is moved
	// as far as needed for the picture to leave no empty edge that Fit
	// would not leave.
	At Place
}

// MaxZoom is the largest zoom a file may give. What is drawn is at most
// PastFill times Fill, which for most pictures is far below it.
const MaxZoom = 64

// PastFill is how far a picture can be zoomed in past Fill: at most
// PastFill times the zoom at which it just covers its space.
const PastFill = 4

// FillZoom is the zoom at which a picture of sw x sh just covers a space
// of w x h: 1 when the two have the same shape, more the more they
// differ. It is 1 for an empty picture or space.
func FillZoom(sw, sh, w, h int) float64 {
	if sw <= 0 || sh <= 0 || w <= 0 || h <= 0 {
		return 1
	}
	a, b := float64(w)*float64(sh), float64(h)*float64(sw)
	if a > b {
		return a / b
	}
	return b / a
}

// MaxZoomFor is the largest zoom drawn for a picture of sw x sh in a space
// of w x h: PastFill times Fill, and never more than MaxZoom.
func MaxZoomFor(sw, sh, w, h int) float64 {
	return math.Min(MaxZoom, PastFill*FillZoom(sw, sh, w, h))
}

// ClampCenter is the point of a picture, along its width or its height,
// that shows at the center of the space when at is asked for and that side
// of the picture is drawn size pixels long in a space of space pixels: a
// picture smaller than its space is centered, a larger one is kept covering
// it.
func ClampCenter(at, size, space float64) float64 {
	if size <= space || size <= 0 {
		return 0.5
	}
	half := space / 2 / size
	return math.Max(half, math.Min(1-half, at))
}

// CropInto returns a w x h image holding the part of src that c chooses,
// with transparent padding where the picture does not cover the space. At
// Fit (a zoom of 1 or less) it is exactly FitInto, so a picture without a
// crop draws as it always has.
func CropInto(src image.Image, w, h int, c Crop) *image.NRGBA {
	if src == nil {
		return fitInto(src, w, h)
	}
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	zoom := math.Min(c.Zoom, MaxZoomFor(sw, sh, w, h))
	if sw <= 0 || sh <= 0 || w <= 0 || h <= 0 || !(zoom > 1) {
		return fitInto(src, w, h)
	}
	// s is the space's pixels per picture pixel.
	s := math.Min(float64(w)/float64(sw), float64(h)/float64(sh)) * zoom
	at := Place{X: 0.5, Y: 0.5}
	if c.At.Set {
		at = Place{X: clamp01(c.At.X), Y: clamp01(c.At.Y)}
	}
	// left and top are where the picture's corner lands in the space.
	left := float64(w)/2 - ClampCenter(at.X, float64(sw)*s, float64(w))*float64(sw)*s
	top := float64(h)/2 - ClampCenter(at.Y, float64(sh)*s, float64(h))*float64(sh)*s

	// Only the part of the picture that shows is scaled, with a margin
	// for the filter: the whole of a large picture zoomed in would take
	// far more memory than the space. Its corners land on whole pixels of
	// the space, at most half a pixel from where they belong.
	margin := 3.0
	if s < 1 {
		margin += 2 / s
	}
	x0, x1 := visible(left, s, w, sw, margin)
	y0, y1 := visible(top, s, h, sh, margin)
	sr := image.Rect(sb.Min.X+x0, sb.Min.Y+y0, sb.Min.X+x1, sb.Min.Y+y1)
	dr := image.Rect(
		int(math.Round(left+float64(x0)*s)), int(math.Round(top+float64(y0)*s)),
		int(math.Round(left+float64(x1)*s)), int(math.Round(top+float64(y1)*s)),
	)
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if dr.Empty() || sr.Empty() {
		return dst
	}
	draw.CatmullRom.Scale(dst, dr, src, sr, draw.Src, nil)
	return dst
}

// visible is the range of picture pixels, from 0 to n, that lands within
// 0 and space when pixel 0 lands at pos and each pixel is s wide, widened
// by margin picture pixels on both sides.
func visible(pos, s float64, space, n int, margin float64) (int, int) {
	lo := int(math.Floor(-pos/s - margin))
	hi := int(math.Ceil((float64(space)-pos)/s + margin))
	return max(lo, 0), min(hi, n)
}
