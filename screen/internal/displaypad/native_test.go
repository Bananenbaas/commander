// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func TestMovedKeyPixels(t *testing.T) {
	b := layout.Button{Title: "Jump", Color: color.NRGBA{0, 170, 255, 255}, TitleAt: picture.Place{Set: true, X: 0.31, Y: 0.64}}
	for _, c := range []struct {
		render func(*layout.Button) (*image.NRGBA, error)
		want   string
	}{{KeyPicture, "2ac5454a37ab5491d9b40b0f2c1de676b371d3ffeec7f6260908dedf630ffdab"}, {LargeKeyPicture, "4614da194108e1dbd4d2fa9025e828a4d28e72a9d33db96cf57a19111f1e2a5d"}} {
		img, err := c.render(&b)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(img.Pix)); got != c.want {
			t.Errorf("moved title: %s", got)
		}
	}
}

func TestTextPlaceOnTheKey(t *testing.T) {
	icon := writePNG(t, t.TempDir(), "gear.png", 16, 16)
	at := picture.Place{X: 0.3, Y: 0.4, Set: true}
	for name, c := range map[string]struct {
		b    layout.Button
		x, y float64
	}{
		"alone":            {layout.Button{Title: "Jump"}, 0.5, 0.5},
		"under an icon":    {layout.Button{Title: "Jump", Symbol: icon}, 0.5, 59.5 / 76},
		"moved on the key": {layout.Button{Title: "Jump", Symbol: icon, TitleAt: at, TitleOnKey: true}, 0.3, 0.4},
		"moved before":     {layout.Button{Title: "Jump", Symbol: icon, TitleAt: at}, (1 + 0.3*73) / 76, 0.4},
	} {
		got, ok := TextPlace(&c.b)
		if !ok || math.Abs(got.X-c.x) > 0.011 || math.Abs(got.Y-c.y) > 0.018 {
			t.Errorf("%s: %v, %t, want %.3f, %.3f", name, got, ok, c.x, c.y)
		}
	}
	if at, ok := TextPlace(&layout.Button{Picture: icon, Title: "Jump"}); ok {
		t.Errorf("a picture has a text at %v", at)
	}
}

func TestKeyFrameFillsWindow(t *testing.T) {
	img, err := KeyPicture(&layout.Button{Title: "Speed\n163 m/s", Color: color.NRGBA{0, 170, 255, 255}})
	if err != nil {
		t.Fatal(err)
	}
	if img.NRGBAAt(Margin, Margin).B != 255 {
		t.Fatal("missing frame at inner corner")
	}
}

func BenchmarkKeyValue(b *testing.B) {
	key := layout.Button{Color: color.NRGBA{0, 170, 255, 255}}
	for i := range b.N {
		key.Title = fmt.Sprintf("Speed\n%d m/s", 100+i%100)
		if _, err := KeyPicture(&key); err != nil {
			b.Fatal(err)
		}
	}
}
