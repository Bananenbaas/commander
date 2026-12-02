// SPDX-License-Identifier: GPL-2.0-or-later

package icon

import (
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

// barRoom is where the bar may be at size, the inside of the outline less
// the gap.
func barRoom(size int) image.Rectangle { return batteryShape(size).bar }

// count counts the pixels of r in img that have colour c.
func count(img *image.NRGBA, r image.Rectangle, c color.NRGBA) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if img.NRGBAAt(x, y) == c {
				n++
			}
		}
	}
	return n
}

func TestBatteryBarColour(t *testing.T) {
	cases := []struct {
		percent  int
		charging bool
		want     color.NRGBA
	}{
		{100, false, BatteryFull},
		{95, false, BatteryFull},
		{30, false, BatteryFull},
		{29, false, BatteryLow},
		{25, false, BatteryLow},
		{15, false, BatteryLow},
		{14, false, BatteryCritical},
		{10, false, BatteryCritical},
		{0, false, BatteryCritical},
		{95, true, BatteryCharging},
		{10, true, BatteryCharging},
	}
	for _, c := range cases {
		if got := BatteryBar(c.percent, c.charging); got != c.want {
			t.Errorf("BatteryBar(%d, %v) = %v, want %v", c.percent, c.charging, got, c.want)
		}
	}
}

// The bar fills its room from the left with the level, in the level's
// colour, and the rest of the room is the dark inside.
func TestDrawBatteryBar(t *testing.T) {
	cases := []struct {
		percent  int
		charging bool
		colour   color.NRGBA
	}{
		{95, false, BatteryFull},
		{25, false, BatteryLow},
		{10, false, BatteryCritical},
		{95, true, BatteryCharging},
		{25, true, BatteryCharging},
	}
	for _, size := range BatterySizes {
		room := barRoom(size)
		if room.Dx() < 8 || room.Dy() < 4 {
			t.Fatalf("size %d: room for the bar %v is too small", size, room)
		}
		for _, c := range cases {
			img := DrawBattery(size, c.percent, c.charging)
			if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
				t.Fatalf("size %d: picture %v", size, b)
			}
			want := (room.Dx()*c.percent + 50) / 100
			if want < 1 {
				want = 1
			}
			for y := room.Min.Y; y < room.Max.Y; y++ {
				for x := room.Min.X; x < room.Max.X; x++ {
					got := img.NRGBAAt(x, y)
					exp := BatteryInside
					if x-room.Min.X < want {
						exp = c.colour
					}
					if got != exp {
						t.Fatalf("size %d, %d%% charging %v: pixel (%d,%d) %v, want %v", size, c.percent, c.charging, x, y, got, exp)
					}
				}
			}
			// The outline is white at the top left corner of the body and
			// on the nub; the corners of the picture are clear.
			body := batteryShape(size).body
			if got := img.NRGBAAt(body.Min.X, body.Min.Y); got != BatteryOutline {
				t.Errorf("size %d: outline %v, want white", size, got)
			}
			nub := batteryShape(size).nub
			if got := img.NRGBAAt(size-1, (nub.Min.Y+nub.Max.Y)/2); got != BatteryOutline {
				t.Errorf("size %d: nub %v, want white", size, got)
			}
			if a := img.NRGBAAt(size-1, 0).A; a != 0 {
				t.Errorf("size %d: top right corner alpha %d, want clear", size, a)
			}
			if a := img.NRGBAAt(0, size-1).A; a != 0 {
				t.Errorf("size %d: bottom left corner alpha %d, want clear", size, a)
			}
		}
	}
}

// At 95 % the bar nearly fills its room, at 25 % about a quarter, at 10 %
// at least one column: each level shows at every size.
func TestDrawBatteryLevelsDiffer(t *testing.T) {
	for _, size := range BatterySizes {
		room := barRoom(size)
		full := count(DrawBattery(size, 95, false), room, BatteryFull)
		low := count(DrawBattery(size, 25, false), room, BatteryLow)
		critical := count(DrawBattery(size, 10, false), room, BatteryCritical)
		if !(full > low && low > critical && critical > 0) {
			t.Errorf("size %d: bar pixels 95%% %d, 25%% %d, 10%% %d; want falling and above 0", size, full, low, critical)
		}
		if empty := count(DrawBattery(size, 0, false), room, BatteryCritical); empty != 0 {
			t.Errorf("size %d: 0%% has %d bar pixels, want none", size, empty)
		}
	}
}

// A level that is not known is a grey outline without a bar.
func TestDrawBatteryUnknown(t *testing.T) {
	for _, size := range BatterySizes {
		img := DrawBattery(size, -1, false)
		room := barRoom(size)
		if n := count(img, room, BatteryInside); n != room.Dx()*room.Dy() {
			t.Errorf("size %d: %d of %d pixels of the room are the inside: a bar is drawn", size, n, room.Dx()*room.Dy())
		}
		b := batteryShape(size)
		if got := img.NRGBAAt(b.body.Min.X, b.body.Min.Y); got != BatteryUnknown {
			t.Errorf("size %d: outline %v, want grey", size, got)
		}
		if got := img.NRGBAAt(size-1, (b.nub.Min.Y+b.nub.Max.Y)/2); got != BatteryUnknown {
			t.Errorf("size %d: nub %v, want grey", size, got)
		}
		if n := count(img, img.Bounds(), BatteryOutline); n != 0 {
			t.Errorf("size %d: %d white pixels while the level is not known", size, n)
		}
		// Charging does not change a level that is not known.
		if n := count(DrawBattery(size, -1, true), room, BatteryCharging); n != 0 {
			t.Errorf("size %d: blue bar while the level is not known", size)
		}
	}
}

// The nub sits on the middle of the body's right side.
func TestBatteryShape(t *testing.T) {
	for _, size := range BatterySizes {
		b := batteryShape(size)
		if b.nub.Min.X != b.body.Max.X || b.nub.Max.X != size {
			t.Errorf("size %d: nub %v not right of the body %v", size, b.nub, b.body)
		}
		if top, bottom := b.nub.Min.Y-b.body.Min.Y, b.body.Max.Y-b.nub.Max.Y; top != bottom {
			t.Errorf("size %d: nub %d from the top, %d from the bottom", size, top, bottom)
		}
		if b.body.Dx() <= b.body.Dy() {
			t.Errorf("size %d: body %v is not lying down", size, b.body)
		}
	}
}

func TestBatteryICO(t *testing.T) {
	ico, err := BatteryICO(BatterySizes, 95, false)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if n := int(le.Uint16(ico[4:])); n != len(BatterySizes) {
		t.Fatalf("%d entries, want %d", n, len(BatterySizes))
	}
	for i, s := range BatterySizes {
		if w := int(ico[6+16*i]); w != s {
			t.Errorf("entry %d is %d px, want %d", i, w, s)
		}
	}
}
