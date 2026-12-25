// SPDX-License-Identifier: GPL-2.0-or-later

package symbols

import (
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func TestTheSymbols(t *testing.T) {
	want := []Symbol{
		{"mic", "Microphone"}, {"folder", "Folder"}, {"play", "Play"}, {"chat", "Chat"}, {"cam", "Camera"},
		{"cog", "Settings"}, {"sound", "Sound"}, {"phones", "Headphones"}, {"globe", "Website"}, {"pad", "Game"},
		{"star", "Star"}, {"lock", "Lock"}, {"power", "Power"}, {"music", "Music"},
	}
	if got := All(); !reflect.DeepEqual(got, want) {
		t.Errorf("the symbols are %v, want %v", got, want)
	}
	files, err := pictures.ReadDir(".")
	if err != nil || len(files) != len(want) {
		t.Errorf("%d pictures for %d symbols: %v", len(files), len(want), err)
	}
}

func TestEverySymbolIsWhiteOnTransparent(t *testing.T) {
	for _, s := range All() {
		data, ok := Data(s.ID)
		if !ok {
			t.Errorf("%s has no picture", s.ID)
			continue
		}
		img, err := picture.DecodePNG(data)
		if err != nil {
			t.Errorf("%s: %v", s.ID, err)
			continue
		}
		b := img.Bounds()
		if b.Dx() != side || b.Dy() != side {
			t.Errorf("%s is %v, want %d by %d", s.ID, b.Size(), side, side)
		}
		full, empty := 0, 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, a := img.At(x, y).RGBA()
				if r != a || g != a || bl != a {
					t.Fatalf("%s isn't white at %d, %d", s.ID, x, y)
				}
				switch a {
				case 0:
					empty++
					continue
				case 0xffff:
					full++
				}
				if x == b.Min.X || y == b.Min.Y || x == b.Max.X-1 || y == b.Max.Y-1 {
					t.Fatalf("%s is cut off at %d, %d", s.ID, x, y)
				}
			}
		}
		if full < 1000 || empty < side*side/2 {
			t.Errorf("%s has %d white and %d transparent pixels", s.ID, full, empty)
		}
	}
}

func TestASymbolIsKnownByItsBytes(t *testing.T) {
	for _, s := range All() {
		data, _ := Data(s.ID)
		if got := Of(data); got != s.ID {
			t.Errorf("the bytes of %s are those of %q", s.ID, got)
		}
		if got := Of(append(data[:len(data):len(data)], 0)); got != "" {
			t.Errorf("a changed %s is still %q", s.ID, got)
		}
	}
	if _, ok := Data("symbols"); ok {
		t.Error("a symbol nobody made has a picture")
	}
	if _, ok := Data("../symbols/mic"); ok {
		t.Error("a path was taken for an id")
	}
}
