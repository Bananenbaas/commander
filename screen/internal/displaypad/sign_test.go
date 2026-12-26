// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"image"
	"image/color"
	"testing"
)

func keyFrom(data []byte) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, Side, Side))
	for i := range Side * Side {
		at := keyImageSkip + 3*i
		img.SetNRGBA(i%Side, i/Side, color.NRGBA{R: data[at+2], G: data[at+1], B: data[at], A: 0xff})
	}
	return img
}

func signedKey(t *testing.T, c color.NRGBA) *image.NRGBA {
	t.Helper()
	data := keyData(onBlack(image.NewUniform(c), Side, Side))
	before := string(data)
	out := withSign(data)
	if string(data) != before {
		t.Fatal("the key's own picture changed")
	}
	if len(out) != len(data) {
		t.Fatalf("%d bytes, want %d", len(out), len(data))
	}
	return keyFrom(out)
}

func TestTheSignHasItsMeasures(t *testing.T) {
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	black := color.NRGBA{A: 0xff}
	orange := color.NRGBA{R: 0xff, G: 0x9a, B: 0x3d, A: 0xff}
	dimmed := color.NRGBA{R: 153, G: 153, B: 153, A: 0xff}
	img := signedKey(t, white)
	inOrange, outside := image.Rectangle{}, image.Rectangle{}
	smooth := 0
	for y := range Side {
		for x := range Side {
			c, at := img.NRGBAAt(x, y), image.Rect(x, y, x+1, y+1)
			if c.R > 0x80 && c.B < 0x60 {
				inOrange = inOrange.Union(at)
			}
			if c != dimmed {
				outside = outside.Union(at)
				if c != orange && c != black {
					smooth++
				}
			}
			if m := img.NRGBAAt(149-x, y); x > 47 && m != c {
				t.Fatalf("%d,%d is %v, its mirror %v", x, y, c, m)
			}
		}
	}
	if want := image.Rect(61, 14, 89, 39); inOrange != want {
		t.Errorf("the triangle fills %v, want %v", inOrange, want)
	}
	if want := image.Rect(59, 11, 91, 41); outside != want {
		t.Errorf("the sign with its edge fills %v, want %v", outside, want)
	}
	if smooth < 40 {
		t.Errorf("%d pixels between two colors: the edges aren't smooth", smooth)
	}
	for name, tt := range map[string]struct {
		x, y int
		want color.NRGBA
	}{
		"a corner of the key":         {0, 0, dimmed},
		"the middle of the key":       {51, 51, dimmed},
		"left in the triangle":        {66, 36, orange},
		"right in the triangle":       {83, 36, orange},
		"the line of the mark":        {75, 25, black},
		"between the line and dot":    {75, 30, orange},
		"the dot of the mark":         {75, 33, black},
		"under the mark":              {75, 37, orange},
		"the edge under the triangle": {75, 39, black},
		"past that edge":              {75, 41, dimmed},
	} {
		if got := img.NRGBAAt(tt.x, tt.y); got != tt.want {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
	if got := signedKey(t, black).NRGBAAt(66, 36); got != orange {
		t.Errorf("on a black key the triangle is %v", got)
	}
}

func TestTheSignOnTheKeysLastBytes(t *testing.T) {
	data := make([]byte, keyImageLen)
	for i := range data {
		data[i] = 0xff
	}
	out := withSign(data)
	for i := range out {
		if inKey := i >= keyImageSkip && i < keyImageSkip+3*Side*Side; !inKey && out[i] != 0xff {
			t.Fatalf("byte %d outside the picture changed", i)
		}
	}
}
