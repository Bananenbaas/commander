// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// writePNG writes a w x h picture, green with a transparent left half.
func writePNG(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := w / 2; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{G: 0xff, A: 0xff})
		}
	}
	p := filepath.Join(dir, name)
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

func TestKeyPictureIsOpaque(t *testing.T) {
	pic := writePNG(t, t.TempDir(), "p.png", 50, 50)
	for name, b := range map[string]*layout.Button{
		"empty":   nil,
		"style":   {Title: "Gear", Color: red},
		"picture": {Picture: pic},
	} {
		img, err := KeyPicture(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if img.Bounds() != image.Rect(0, 0, Side, Side) {
			t.Fatalf("%s: %v, want %d x %d", name, img.Bounds(), Side, Side)
		}
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] != 0xff {
				t.Fatalf("%s: a pixel that is not opaque", name)
			}
		}
	}
	img, _ := KeyPicture(&layout.Button{Picture: pic})
	if c := img.NRGBAAt(10, 50); c.R != 0 || c.G != 0 || c.B != 0 {
		t.Errorf("the transparent half is %v, want black", c)
	}
	if c := img.NRGBAAt(90, 50); c.G != 0xff {
		t.Errorf("the green half is %v", c)
	}
}

func TestLockPictureFitsThePanel(t *testing.T) {
	img, err := LockPicture(writePNG(t, t.TempDir(), "l.png", 100, 100))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, PanelW, PanelH) {
		t.Fatalf("%v", img.Bounds())
	}
	// A square picture is 240 high and centred: black at the sides.
	if c := img.NRGBAAt(100, 120); c != (color.NRGBA{A: 0xff}) {
		t.Errorf("left side %v, want black", c)
	}
	if c := img.NRGBAAt(470, 120); c.G != 0xff {
		t.Errorf("the picture's right half %v, want green", c)
	}
}

func TestDataLayout(t *testing.T) {
	img := onBlack(nil, Side, Side)
	img.SetNRGBA(0, 0, color.NRGBA{R: 1, G: 2, B: 3, A: 0xff})
	img.SetNRGBA(Side-1, Side-1, color.NRGBA{R: 4, G: 5, B: 6, A: 0xff})
	d := keyData(img)
	if len(d) != 31*1024 {
		t.Fatalf("%d bytes", len(d))
	}
	if d[306] != 3 || d[307] != 2 || d[308] != 1 {
		t.Errorf("first pixel % x, want 03 02 01 (blue, green, red)", d[306:309])
	}
	last := 306 + (Side*Side-1)*3
	if d[last] != 6 || d[last+1] != 5 || d[last+2] != 4 {
		t.Errorf("last pixel % x", d[last:last+3])
	}
	if p := panelData(nil); len(p) != 563*1024 {
		t.Fatalf("panel %d bytes", len(p))
	}
}
