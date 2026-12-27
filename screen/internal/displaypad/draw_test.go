// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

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
	if c := img.NRGBAAt(20, 50); c.R != 0 || c.G != 0 || c.B != 0 {
		t.Errorf("the transparent half is %v, want black", c)
	}
	if c := img.NRGBAAt(80, 50); c.G != 0xff {
		t.Errorf("the green half is %v", c)
	}
}

func TestLargeKeyPicture(t *testing.T) {
	pic := writePNG(t, t.TempDir(), "p.png", 50, 50)
	const side, margin = Side * picture.Large, Margin * picture.Large
	for name, b := range map[string]*layout.Button{
		"style":   {Title: "Gear", Color: red},
		"picture": {Picture: pic},
	} {
		img, err := LargeKeyPicture(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if img.Bounds() != image.Rect(0, 0, side, side) {
			t.Fatalf("%s: %v, want %d x %d", name, img.Bounds(), side, side)
		}
		for i := range side {
			for _, at := range [][2]int{{i, margin - 1}, {i, side - margin}, {margin - 1, i}, {side - margin, i}} {
				if c := img.NRGBAAt(at[0], at[1]); c != (color.NRGBA{A: 0xff}) {
					t.Fatalf("%s: %v is %v, want black under the rim", name, at, c)
				}
			}
		}
	}
	img, _ := LargeKeyPicture(&layout.Button{Picture: pic})
	if c := img.NRGBAAt(side-margin-2, side/2); c.G != 0xff {
		t.Errorf("the green half ends early: %v", c)
	}
}

func TestLockPictureFitsThePanel(t *testing.T) {
	img, err := LockPicture(writePNG(t, t.TempDir(), "l.png", 100, 100), picture.Crop{})
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, PanelW, PanelH) {
		t.Fatalf("%v", img.Bounds())
	}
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

func TestKeyPictureKeepsClearOfTheRim(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 50, 50))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 0xff, 0xff, 0xff, 0xff
	}
	path := filepath.Join(dir, "white.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()
	got, err := KeyPicture(&layout.Button{Picture: path})
	if err != nil {
		t.Fatal(err)
	}
	white := func(x, y int) bool { c := got.NRGBAAt(x, y); return c.R > 200 && c.G > 200 && c.B > 200 }
	for _, p := range [][2]int{{Margin - 1, Side / 2}, {Side - Margin, Side / 2}, {Side / 2, Margin - 1}, {Side / 2, Side - Margin}, {0, 0}} {
		if white(p[0], p[1]) {
			t.Errorf("pixel %v is drawn, want black under the rim", p)
		}
	}
	for _, p := range [][2]int{{Margin, Side / 2}, {Side - Margin - 1, Side / 2}, {Side / 2, Margin}, {Side / 2, Side - Margin - 1}, {Side / 2, Side / 2}} {
		if !white(p[0], p[1]) {
			t.Errorf("pixel %v is black, want the picture", p)
		}
	}
}

func TestRedrawForEachButtonChoice(t *testing.T) {
	original := layout.Button{Title: "Gear", Color: red, TitleAt: picture.Place{X: 0.4, Y: 0.4, Set: true}}
	for _, change := range []func(*layout.Button){
		func(b *layout.Button) { b.NoFrame = true },
		func(b *layout.Button) { b.HideTitle = true },
		func(b *layout.Button) { b.SymbolSize = 50 },
		func(b *layout.Button) { b.TitleColor = red },
		func(b *layout.Button) { b.TitleOnKey = true },
	} {
		edited := original
		change(&edited)
		before, _ := lookOf(&original)
		after, _ := lookOf(&edited)
		if before == after {
			t.Errorf("same look: %+v", edited)
		}
	}
	original.Picture = writePNG(t, t.TempDir(), "gear.png", 16, 16)
	edited := original
	edited.NoFrame, edited.HideTitle, edited.SymbolSize, edited.TitleColor = true, true, 30, red
	before, _ := lookOf(&original)
	after, _ := lookOf(&edited)
	if before != after {
		t.Error("redrew a picture")
	}
	for _, render := range []func(*layout.Button) (*image.NRGBA, error){KeyPicture, LargeKeyPicture} {
		want, err := render(&original)
		if err != nil {
			t.Fatal(err)
		}
		got, err := render(&edited)
		if err != nil || !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("picture changed at %v: %v", want.Bounds(), err)
		}
	}
}

func TestTextChangesOnAPicture(t *testing.T) {
	b := layout.Button{Picture: writePNG(t, t.TempDir(), "gear.png", 16, 16), Title: "42", PictureText: true}
	at, ok := TextPlace(&b)
	if !ok || at.Y <= 0.5 {
		t.Fatalf("text at %+v, %v", at, ok)
	}
	first, _ := lookOf(&b)
	b.Title = "41"
	next, _ := lookOf(&b)
	if first == next {
		t.Error("value change skipped")
	}
	b.PictureText = false
	plain, _ := lookOf(&b)
	if next == plain {
		t.Error("text removal skipped")
	}
}

func TestEachChoiceSendsOneKeyOnce(t *testing.T) {
	settleAtOnce(t)
	key := pluginButton(4)
	key.Color = red
	key.Title = "Gear"
	key.Symbol = writePNG(t, t.TempDir(), "gear.png", 16, 16)
	draws := onDraw(t, nil)
	p := showKeys(t, func(b layout.Button) layout.Button {
		if b.Shows != nil {
			return key
		}
		return b
	}, key)
	for _, change := range []func(){
		func() { key.NoFrame = true },
		func() { key.SymbolSize = 50 },
		func() { key.TitleColor = red },
		func() { key.HideTitle = true },
	} {
		change()
		*draws = 0
		p.gapOver()
		if got := p.refreshed(); *draws != 1 || !reflect.DeepEqual(got, [][]byte{keyCommand(4)}) {
			t.Fatalf("changed key: % x", got)
		}
		p.gapOver()
		if got := p.refreshed(); *draws != 1 || len(got) != 0 {
			t.Fatalf("same key: % x", got)
		}
	}
}
