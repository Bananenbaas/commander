// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"
)

var (
	qRed   = color.NRGBA{R: 0xff, A: 0xff}
	qGreen = color.NRGBA{G: 0xff, A: 0xff}
	qBlue  = color.NRGBA{B: 0xff, A: 0xff}
	qWhite = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
)

// quadrants is a w x h picture of four colours: red at the top left,
// green at the top right, blue at the bottom left and white at the bottom
// right.
func quadrants(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := qRed
			switch {
			case x >= w/2 && y < h/2:
				c = qGreen
			case x < w/2 && y >= h/2:
				c = qBlue
			case x >= w/2 && y >= h/2:
				c = qWhite
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func at(t *testing.T, img *image.NRGBA, x, y int, want color.NRGBA) {
	t.Helper()
	if got := img.NRGBAAt(x, y); got != want {
		t.Errorf("pixel (%d, %d) %v, want %v", x, y, got, want)
	}
}

func TestFillAndMaxZoom(t *testing.T) {
	for _, c := range []struct {
		sw, sh, w, h int
		fill, max    float64
	}{
		{200, 100, 100, 100, 2, 8},
		{100, 100, 100, 100, 1, 4},
		{100, 100, 800, 240, 800.0 / 240, 4 * 800.0 / 240},
		{1000, 10, 100, 100, 100, MaxZoom},
		{0, 10, 100, 100, 1, 4},
	} {
		if got := FillZoom(c.sw, c.sh, c.w, c.h); math.Abs(got-c.fill) > 1e-9 {
			t.Errorf("FillZoom(%d, %d, %d, %d) = %v, want %v", c.sw, c.sh, c.w, c.h, got, c.fill)
		}
		if got := MaxZoomFor(c.sw, c.sh, c.w, c.h); math.Abs(got-c.max) > 1e-9 {
			t.Errorf("MaxZoomFor(%d, %d, %d, %d) = %v, want %v", c.sw, c.sh, c.w, c.h, got, c.max)
		}
	}
}

// TestCropAtFitIsFitInto: without a crop, and at a zoom of 1 wherever the
// centre is asked for, a picture is drawn exactly as FitInto draws it.
func TestCropAtFitIsFitInto(t *testing.T) {
	for _, src := range []image.Image{quadrants(200, 100), quadrants(37, 91), quadrants(142, 148)} {
		want := FitInto(src, W, H)
		for _, c := range []Crop{{}, {Zoom: 1}, {Zoom: 1, At: Place{X: 0, Y: 1, Set: true}}, {Zoom: 0.5}} {
			if got := CropInto(src, W, H, c); !bytes.Equal(got.Pix, want.Pix) {
				t.Errorf("%v with %+v differs from FitInto", src.Bounds(), c)
			}
		}
	}
}

// TestCropFill: at Fill the space is covered, the picture's middle shows,
// and the point asked for moves the part that shows until an edge of the
// picture reaches the space's.
func TestCropFill(t *testing.T) {
	src := quadrants(200, 100)
	img := CropInto(src, 100, 100, Crop{Zoom: 2})
	at(t, img, 25, 25, qRed)
	at(t, img, 75, 25, qGreen)
	at(t, img, 25, 75, qBlue)
	at(t, img, 75, 75, qWhite)
	for _, p := range [][2]int{{0, 0}, {99, 0}, {0, 99}, {99, 99}} {
		if a := img.NRGBAAt(p[0], p[1]).A; a != 0xff {
			t.Errorf("corner %v has alpha %d: the space is not covered", p, a)
		}
	}
	// The left edge: as far left as the picture goes, and no further.
	for _, x := range []float64{0, 0.25} {
		img = CropInto(src, 100, 100, Crop{Zoom: 2, At: Place{X: x, Y: 0.5, Set: true}})
		at(t, img, 1, 25, qRed)
		at(t, img, 98, 25, qRed)
		at(t, img, 98, 75, qBlue)
	}
	img = CropInto(src, 100, 100, Crop{Zoom: 2, At: Place{X: 1, Y: 0, Set: true}})
	at(t, img, 1, 25, qGreen)
	at(t, img, 98, 75, qWhite)
}

// TestCropZoomIn: zoomed in four times on the middle of the top left
// quadrant, only red shows.
func TestCropZoomIn(t *testing.T) {
	img := CropInto(quadrants(200, 100), 100, 100, Crop{Zoom: 4, At: Place{X: 0.25, Y: 0.25, Set: true}})
	for _, p := range [][2]int{{2, 2}, {50, 50}, {97, 97}, {97, 2}, {2, 97}} {
		at(t, img, p[0], p[1], qRed)
	}
}

// TestCropBetweenFitAndFill: the side that is still smaller than the space
// is centred with empty bands, as Fit leaves them; the other is covered.
func TestCropBetweenFitAndFill(t *testing.T) {
	img := CropInto(quadrants(200, 100), 100, 100, Crop{Zoom: 1.5, At: Place{X: 0.5, Y: 0, Set: true}})
	// 150 x 75: 12.5 pixels empty above and below.
	if a := img.NRGBAAt(50, 5).A; a != 0 {
		t.Errorf("above the picture alpha %d, want 0", a)
	}
	if a := img.NRGBAAt(50, 94).A; a != 0 {
		t.Errorf("below the picture alpha %d, want 0", a)
	}
	at(t, img, 10, 20, qRed)
	at(t, img, 90, 80, qWhite)
	if a := img.NRGBAAt(0, 50).A; a != 0xff {
		t.Errorf("left edge alpha %d: the width is not covered", a)
	}
}

// TestCropZoomIsCapped: past PastFill times Fill the picture is drawn as
// at that zoom.
func TestCropZoomIsCapped(t *testing.T) {
	src := quadrants(100, 100)
	place := Place{X: 0.3, Y: 0.6, Set: true}
	want := CropInto(src, 100, 100, Crop{Zoom: PastFill, At: place})
	if got := CropInto(src, 100, 100, Crop{Zoom: MaxZoom, At: place}); !bytes.Equal(got.Pix, want.Pix) {
		t.Error("zoom 64 differs from 4 times Fill")
	}
}

// TestCropLargePicture: a large picture zoomed in is drawn from the part
// that shows, in the right place.
func TestCropLargePicture(t *testing.T) {
	src := quadrants(4000, 3000)
	img := CropInto(src, 800, 240, Crop{Zoom: 8, At: Place{X: 0.75, Y: 0.75, Set: true}})
	at(t, img, 400, 120, qWhite)
	at(t, img, 0, 0, qWhite)
	img = CropInto(src, 800, 240, Crop{Zoom: 8, At: Place{X: 0.5, Y: 0.5, Set: true}})
	at(t, img, 300, 60, qRed)
	at(t, img, 500, 60, qGreen)
	at(t, img, 300, 180, qBlue)
	at(t, img, 500, 180, qWhite)
}
