// SPDX-License-Identifier: GPL-2.0-or-later

package streamdeck

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"slices"
	"testing"
)

func TestPressedKeys(t *testing.T) {
	if keys, ok := PressedKeys(append([]byte{0x01, 0x00, 0x20, 0x00, 0x01}, append(make([]byte, 30), 0x01, 0x00)...)); !ok || !slices.Equal(keys, []int{0, 31}) {
		t.Errorf("keys %v, %v", keys, ok)
	}
	// A report that says it has fewer keys, or is shorter, is read no
	// further than it goes.
	if keys, ok := PressedKeys([]byte{0x01, 0x00, 0x02, 0x00, 0x00, 0x01, 0x01}); !ok || !slices.Equal(keys, []int{1}) {
		t.Errorf("keys %v, %v", keys, ok)
	}
	if keys, ok := PressedKeys([]byte{0x01, 0x00, 0x20, 0x00, 0x01}); !ok || !slices.Equal(keys, []int{0}) {
		t.Errorf("keys %v, %v", keys, ok)
	}
	for _, r := range [][]byte{nil, {0x01}, {0x02, 0x00, 0x20, 0x00, 0x01}, {0x01, 0x03, 0x20, 0x00, 0x01}} {
		if _, ok := PressedKeys(r); ok {
			t.Errorf("% x is read as a key press report", r)
		}
	}
}

// near reports whether a pixel is close to a color: a JPEG does not keep
// the exact values.
func near(got color.Color, want color.RGBA) bool {
	r, g, b, _ := got.RGBA()
	d := func(a uint32, b uint8) int {
		v := int(a>>8) - int(b)
		return max(v, -v)
	}
	return d(r, want.R) < 60 && d(g, want.G) < 60 && d(b, want.B) < 60
}

// The pictures as uploaded are JPEGs of 96 by 96 pixels that show the
// drawn picture turned half a turn.
func TestKeyPictures(t *testing.T) {
	one, thirtyTwo, err := KeyPictures()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		jpeg    []byte
		field   color.RGBA
		white   []image.Point // in the upright picture
		colored []image.Point
	}{
		// The 1 has its flag on the left of the stem and its foot at the
		// bottom; the 3 of 32 is open on the left and the 2 has its foot
		// at the bottom.
		{"1", one, fieldRed,
			[]image.Point{{48, 24}, {40, 32}, {48, 48}, {40, 72}, {56, 72}},
			[]image.Point{{2, 2}, {93, 93}, {56, 32}, {32, 72}, {64, 72}, {40, 48}}},
		{"32", thirtyTwo, fieldGreen,
			[]image.Point{{8, 24}, {40, 32}, {24, 48}, {8, 72}, {56, 72}, {88, 72}, {88, 32}},
			[]image.Point{{2, 2}, {93, 93}, {8, 40}, {48, 48}, {56, 40}, {72, 40}}},
	} {
		t.Logf("%s: a JPEG of %d bytes", c.name, len(c.jpeg))
		if !bytes.HasPrefix(c.jpeg, []byte{0xff, 0xd8}) {
			t.Errorf("%s: not a JPEG", c.name)
		}
		img, err := jpeg.Decode(bytes.NewReader(c.jpeg))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if img.Bounds() != image.Rect(0, 0, 96, 96) {
			t.Errorf("%s: %v, want 96 x 96", c.name, img.Bounds())
		}
		// A point of the upright picture is at the opposite place in the
		// uploaded one.
		at := func(p image.Point) color.Color { return img.At(95-p.X, 95-p.Y) }
		for _, p := range c.white {
			if !near(at(p), digitWhite) {
				t.Errorf("%s: %v is %v, want white", c.name, p, at(p))
			}
		}
		for _, p := range c.colored {
			if !near(at(p), c.field) {
				t.Errorf("%s: %v is %v, want the field color", c.name, p, at(p))
			}
		}
	}
}

// A picture that is mirrored or turned does not look like the upright one.
func TestPicturesTellUpright(t *testing.T) {
	for _, number := range []string{"1", "32"} {
		img := drawKey(fieldRed, number)
		same := func(to func(x, y int) (int, int)) bool {
			for y := range 96 {
				for x := range 96 {
					tx, ty := to(x, y)
					if img.RGBAAt(x, y) != img.RGBAAt(tx, ty) {
						return false
					}
				}
			}
			return true
		}
		if same(func(x, y int) (int, int) { return 95 - x, y }) ||
			same(func(x, y int) (int, int) { return x, 95 - y }) ||
			same(func(x, y int) (int, int) { return 95 - x, 95 - y }) {
			t.Errorf("%s looks the same mirrored or turned", number)
		}
		turned := rotate180(img)
		if turned.RGBAAt(0, 0) != img.RGBAAt(95, 95) || turned.RGBAAt(10, 80) != img.RGBAAt(85, 15) || rotate180(turned).RGBAAt(40, 32) != img.RGBAAt(40, 32) {
			t.Errorf("%s: rotate180 does not turn half a turn", number)
		}
	}
}
