// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"image"
	"math"

	"golang.org/x/image/draw"
)

type Crop struct {
	Zoom float64
	At   Place
}

const MaxZoom = 64

const PastFill = 4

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

func MaxZoomFor(sw, sh, w, h int) float64 {
	return math.Min(MaxZoom, PastFill*FillZoom(sw, sh, w, h))
}

func ClampCenter(at, size, space float64) float64 {
	if size <= space || size <= 0 {
		return 0.5
	}
	half := space / 2 / size
	return math.Max(half, math.Min(1-half, at))
}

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
	s := math.Min(float64(w)/float64(sw), float64(h)/float64(sh)) * zoom
	at := Place{X: 0.5, Y: 0.5}
	if c.At.Set {
		at = Place{X: clamp01(c.At.X), Y: clamp01(c.At.Y)}
	}
	left := float64(w)/2 - ClampCenter(at.X, float64(sw)*s, float64(w))*float64(sw)*s
	top := float64(h)/2 - ClampCenter(at.Y, float64(sh)*s, float64(h))*float64(sh)*s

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

func visible(pos, s float64, space, n int, margin float64) (int, int) {
	lo := int(math.Floor(-pos/s - margin))
	hi := int(math.Ceil((float64(space)-pos)/s + margin))
	return max(lo, 0), min(hi, n)
}
