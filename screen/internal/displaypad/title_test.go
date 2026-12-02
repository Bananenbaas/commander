// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"crypto/sha256"
	"encoding/hex"
	"image/color"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

// TestKeyPictureUnchanged pins the pixels of a key whose button has no
// title place, size or font of its own: the same as before they could be
// set (hash taken from that code), so its key is not sent again.
func TestKeyPictureUnchanged(t *testing.T) {
	img, err := KeyPicture(&layout.Button{Title: "Quantum Jump", Color: color.NRGBA{0x00, 0xAA, 0xFF, 0xFF}})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(img.Pix)
	if got, want := hex.EncodeToString(sum[:]), "faee0220c36da1886aa9590190fff4fca1ce7eceda649f5c34b624a9ba4e0906"; got != want {
		t.Errorf("pixels changed: %s", got)
	}
}

// TestKeyPictureTitleInTheMiddle: the title of a new DisplayPad button is in
// the middle of the key, and a title placed at a corner stays inside the
// part of the key the rim does not hide.
func TestKeyPictureTitleInTheMiddle(t *testing.T) {
	col := color.NRGBA{0x00, 0xAA, 0xFF, 0xFF}
	img, err := KeyPicture(&layout.Button{Title: "Jump", Color: col, TitleAt: picture.Place{X: 0.5, Y: 0.5, Set: true}})
	if err != nil {
		t.Fatal(err)
	}
	n, sx, sy := 0, 0, 0
	for y := 0; y < Side; y++ {
		for x := 0; x < Side; x++ {
			if c := img.NRGBAAt(x, y); c.R > 230 && c.G > 230 && c.B > 230 {
				n, sx, sy = n+1, sx+x, sy+y
			}
		}
	}
	if n == 0 {
		t.Fatal("no title pixels")
	}
	if cx, cy := sx/n, sy/n; cx < Side/2-3 || cx > Side/2+3 || cy < Side/2-3 || cy > Side/2+3 {
		t.Errorf("title centre at %d, %d; want about %d, %d", cx, cy, Side/2, Side/2)
	}
	for _, at := range []picture.Place{{X: 0, Y: 0, Set: true}, {X: 1, Y: 1, Set: true}} {
		img, err := KeyPicture(&layout.Button{Title: "Quantum", Color: col, TitleAt: at, TitleSize: picture.SizeLarge})
		if err != nil {
			t.Fatal(err)
		}
		for y := 0; y < Side; y++ {
			for x := 0; x < Side; x++ {
				inside := x >= Margin && x < Side-Margin && y >= Margin && y < Side-Margin
				if c := img.NRGBAAt(x, y); !inside && (c.R > 0 || c.G > 0 || c.B > 0) {
					t.Fatalf("at %v: pixel %d, %d under the rim is %v", at, x, y, c)
				}
			}
		}
	}
}
