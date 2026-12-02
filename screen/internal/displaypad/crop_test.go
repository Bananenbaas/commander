// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

// gradient is a picture whose every pixel differs from its neighbours, so
// that any change to how it is scaled or placed changes the result;
// alpha gives every other column half transparency.
func gradient(w, h int, alpha bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := uint8(255)
			if alpha {
				a = uint8(128 + (x%2)*127)
			}
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 255 / (w - 1)), uint8(y * 255 / (h - 1)), uint8((x + y) % 256), a})
		}
	}
	return img
}

// quadrants is a w x h picture of four colours: red at the top left,
// green at the top right, blue at the bottom left and white at the bottom
// right.
func quadrants(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBA{R: 0xff, A: 0xff}
			switch {
			case x >= w/2 && y < h/2:
				c = color.NRGBA{G: 0xff, A: 0xff}
			case x < w/2 && y >= h/2:
				c = color.NRGBA{B: 0xff, A: 0xff}
			case x >= w/2 && y >= h/2:
				c = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func savePNG(t *testing.T, img image.Image) string {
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

// TestUncroppedPicturesUnchanged pins a key and the lock picture of own
// pictures without a crop to the hashes of the drawing before a part of a
// picture could be chosen, so that nothing is sent to the DisplayPad again
// for it.
func TestUncroppedPicturesUnchanged(t *testing.T) {
	for _, c := range []struct {
		w, h      int
		alpha     bool
		key, lock string
	}{
		{300, 200, false, "9e01101f61ccc1d30d81f7e631b9229a890a527dd86e670a6050dd3015c21a27", "b39f51e9cb8b7c507e251d5b0fa68a52dd67e0a9fc72848c6ff034de1ece3b41"},
		{120, 260, true, "05f5ba769bac6be63a01ed6bc421c75a5dee5c7010a058ea3dfb556e59b2a2d2", "e1c14f65665dbd279325e946a87e7d83452ff41b6f5fecb2fb8ff4684710508a"},
		{50, 50, false, "89eb675d28af13db6c0a7b2624a039ba221c16bd527ea30d439f5f168ab21441", "cc51c591c757bb99a50ce35617fc35b11ec9a8e805bfb31a471d31aaffbec2c8"},
	} {
		p := savePNG(t, gradient(c.w, c.h, c.alpha))
		// Fit given in full (zoom 1, the centre) draws as no crop at all.
		for _, crop := range []picture.Crop{{}, {Zoom: 1, At: picture.Place{X: 0.5, Y: 0.5, Set: true}}} {
			name := fmt.Sprintf("%dx%d %+v", c.w, c.h, crop)
			key, err := KeyPicture(&layout.Button{Picture: p, Crop: crop})
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(key.Pix)); got != c.key {
				t.Errorf("%s: key %s, want %s", name, got, c.key)
			}
			lock, err := LockPicture(p, crop)
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(lock.Pix)); got != c.lock {
				t.Errorf("%s: lock %s, want %s", name, got, c.lock)
			}
		}
	}
}

// TestKeyPictureCrop: the crop is drawn inside the rim; the rim stays
// black.
func TestKeyPictureCrop(t *testing.T) {
	p := savePNG(t, quadrants(200, 100))
	is := func(img *image.NRGBA, x, y int, want color.NRGBA) {
		t.Helper()
		if got := img.NRGBAAt(x, y); got != want {
			t.Errorf("pixel (%d, %d) %v, want %v", x, y, got, want)
		}
	}
	red := color.NRGBA{R: 0xff, A: 0xff}
	green := color.NRGBA{G: 0xff, A: 0xff}
	black := color.NRGBA{A: 0xff}
	// Fill: 152 x 76, its middle showing.
	img, err := KeyPicture(&layout.Button{Picture: p, Crop: picture.Crop{Zoom: 2}})
	if err != nil {
		t.Fatal(err)
	}
	is(img, Margin+10, Margin+10, red)
	is(img, Margin+66, Margin+10, green)
	is(img, Margin+10, Margin+Inner-1, color.NRGBA{B: 0xff, A: 0xff})
	is(img, 5, Side/2, black)
	is(img, Side/2, Side-5, black)
	// Its left edge at the left of the space: all of it red at the top.
	img, _ = KeyPicture(&layout.Button{Picture: p, Crop: picture.Crop{Zoom: 2, At: picture.Place{X: 0, Y: 0.5, Set: true}}})
	is(img, Margin+Inner-2, Margin+10, red)
	is(img, Margin+Inner, Margin+10, black)
}

// TestLockPictureCrop: a square picture filled into the panel, its middle
// rows showing, then its top ones.
func TestLockPictureCrop(t *testing.T) {
	p := savePNG(t, quadrants(100, 100))
	fill := picture.FillZoom(100, 100, PanelW, PanelH)
	img, err := LockPicture(p, picture.Crop{Zoom: fill})
	if err != nil {
		t.Fatal(err)
	}
	if got := img.NRGBAAt(200, 10); got != (color.NRGBA{R: 0xff, A: 0xff}) {
		t.Errorf("top left %v, want red", got)
	}
	if got := img.NRGBAAt(600, 230); got != (color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}) {
		t.Errorf("bottom right %v, want white", got)
	}
	img, _ = LockPicture(p, picture.Crop{Zoom: fill, At: picture.Place{X: 0.5, Y: 0, Set: true}})
	if got := img.NRGBAAt(600, 230); got != (color.NRGBA{G: 0xff, A: 0xff}) {
		t.Errorf("bottom right with the top showing %v, want green", got)
	}
}

// TestLockCropChangeWhileLocked: a reload that only changes the part of
// the lock picture that shows sends the panel again while Windows is
// locked.
func TestLockCropChangeWhileLocked(t *testing.T) {
	lock := writePNG(t, t.TempDir(), "lock.png", 40, 12)
	setup := setupWith(nil)
	setup.Pad.LockPicture = lock
	h := start(t, setup, nil)
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	before := len(h.pad.writes())
	h.locks <- true
	h.until("the lock picture", func() bool { return len(commands(h.pad.writes()[before:])) == 3 })
	time.Sleep(50 * time.Millisecond)
	before = len(h.pad.writes())
	again := setupWith(nil)
	again.Pad.LockPicture = lock
	again.Pad.LockCrop = picture.Crop{Zoom: 2}
	h.mu.Lock()
	h.setup = again
	h.mu.Unlock()
	h.reload <- struct{}{}
	h.until("the lock picture again", func() bool { return len(commands(h.pad.writes()[before:])) == 3 })
}
