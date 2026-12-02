// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func cropPNG(t *testing.T, img image.Image) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "p.png")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestUncroppedButtonPicturesUnchanged pins KB7 buttons with an own
// picture and no crop to the hashes of the drawing before a part of a
// picture could be chosen, so that nothing is sent to the KB7 again for it.
func TestUncroppedButtonPicturesUnchanged(t *testing.T) {
	for _, c := range []struct {
		w, h  int
		alpha bool
		want  string
	}{
		{300, 200, false, "9d5e4b89e9c47c7f0c4d0577bee6fda563c272c671f72cc1601d3df98d3fe87d"},
		{120, 260, true, "6e53ecbf349736d04f826ff954d14863c280c0388b37628b165299c1cedcafd9"},
		{50, 50, false, "8993ab77316b4ddbcd96e2edf6f35501092fbebda3ec324fffdd2422d1f698ef"},
	} {
		img := image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
		for y := 0; y < c.h; y++ {
			for x := 0; x < c.w; x++ {
				a := uint8(255)
				if c.alpha {
					a = uint8(128 + (x%2)*127)
				}
				img.SetNRGBA(x, y, color.NRGBA{uint8(x * 255 / (c.w - 1)), uint8(y * 255 / (c.h - 1)), uint8((x + y) % 256), a})
			}
		}
		got, err := RenderButton(layout.Button{Picture: cropPNG(t, img)})
		if err != nil {
			t.Fatal(err)
		}
		if h := fmt.Sprintf("%x", sha256.Sum256(got.Pix)); h != c.want {
			t.Errorf("%d x %d: %s, want %s", c.w, c.h, h, c.want)
		}
	}
}

// TestButtonPictureCrop: the KB7 draws the part of its own picture that
// the crop chooses, over the whole 142 x 148.
func TestButtonPictureCrop(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			c := color.NRGBA{R: 0xff, A: 0xff}
			if x >= 100 {
				c = color.NRGBA{B: 0xff, A: 0xff}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	p := cropPNG(t, img)
	fill := picture.FillZoom(200, 100, picture.W, picture.H)
	got, err := RenderButton(layout.Button{Picture: p, Crop: picture.Crop{Zoom: fill, At: picture.Place{X: 1, Y: 0.5, Set: true}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, pt := range [][2]int{{1, 1}, {picture.W - 2, picture.H - 2}, {picture.W / 2, picture.H / 2}} {
		if c := got.NRGBAAt(pt[0], pt[1]); c != (color.NRGBA{B: 0xff, A: 0xff}) {
			t.Errorf("pixel %v is %v, want the blue right half", pt, c)
		}
	}
	got, _ = RenderButton(layout.Button{Picture: p, Crop: picture.Crop{Zoom: fill, At: picture.Place{X: 0, Y: 0.5, Set: true}}})
	if c := got.NRGBAAt(picture.W-2, 1); c != (color.NRGBA{R: 0xff, A: 0xff}) {
		t.Errorf("with the left edge showing, the top right is %v, want red", c)
	}
}
