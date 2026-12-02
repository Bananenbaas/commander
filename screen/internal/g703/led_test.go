// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import (
	"bytes"
	"errors"
	"testing"
)

// The LED entries of our G703 as read on 2026-11-30: a colour cycle of 8000 ms,
// intensity 100 in entries 0 and 1 and 50 in entries 2 and 3.
var (
	measuredLED     = [LEDSize]byte{0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1f, 0x40, 0x64, 0x00, 0x00}
	measuredWakeLED = [LEDSize]byte{0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1f, 0x40, 0x32, 0x00, 0x00}
)

func TestParseTheMeasuredLEDs(t *testing.T) {
	p := measured(t)
	for i, want := range []struct {
		raw       [LEDSize]byte
		intensity byte
	}{{measuredLED, 100}, {measuredLED, 100}, {measuredWakeLED, 50}, {measuredWakeLED, 50}} {
		l := p.LED(i)
		if l.Mode != LEDCycle || l.PeriodMs != 8000 || l.Intensity != want.intensity {
			t.Errorf("entry %d = %+v, want a cycle of 8000 ms at %d", i, l, want.intensity)
		}
		got, err := l.Bytes()
		if err != nil || got != want.raw {
			t.Errorf("entry %d: % x, %v; want % x", i, got, err, want.raw)
		}
	}
}

func TestLEDBytes(t *testing.T) {
	for name, c := range map[string]struct {
		l    LED
		want [LEDSize]byte
	}{
		"off":   {LED{Mode: LEDOff}, [LEDSize]byte{}},
		"fixed": {LED{Mode: LEDFixed, R: 0xff, G: 0x80, B: 0x01}, [LEDSize]byte{0x01, 0xff, 0x80, 0x01}},
		"cycle": {LED{Mode: LEDCycle, PeriodMs: 20000, Intensity: 1}, [LEDSize]byte{0x03, 0, 0, 0, 0, 0, 0x4e, 0x20, 0x01}},
		// The fields of another mode are not written.
		"fixed with cycle fields": {LED{Mode: LEDFixed, R: 1, PeriodMs: 8000, Intensity: 50}, [LEDSize]byte{0x01, 0x01}},
		"cycle with a colour":     {LED{Mode: LEDCycle, R: 9, G: 9, B: 9, PeriodMs: 1000, Intensity: 100}, [LEDSize]byte{0x03, 0, 0, 0, 0, 0, 0x03, 0xe8, 0x64}},
	} {
		got, err := c.l.Bytes()
		if err != nil || got != c.want {
			t.Errorf("%s: % x, %v; want % x", name, got, err, c.want)
		}
		if back := ParseLED(got); !back.Same(c.l) {
			t.Errorf("%s: parsed back as %+v", name, back)
		}
	}
	for name, l := range map[string]LED{
		"a cycle of 0 ms":       {Mode: LEDCycle, Intensity: 100},
		"intensity 0":           {Mode: LEDCycle, PeriodMs: 8000},
		"intensity 101":         {Mode: LEDCycle, PeriodMs: 8000, Intensity: 101},
		"breathing not as read": {Mode: LEDBreathing, R: 1},
		"a mode not known":      {Mode: 0x05},
	} {
		if _, err := l.Bytes(); !errors.Is(err, ErrLED) {
			t.Errorf("%s: %v, want ErrLED", name, err)
		}
	}
}

// An entry as read keeps its bytes, also bytes its mode does not use.
func TestLEDKeepsWhatItWasReadWith(t *testing.T) {
	raw := [LEDSize]byte{0x01, 0x10, 0x20, 0x30, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0x01, 0x02}
	l := ParseLED(raw)
	if got, err := l.Bytes(); err != nil || got != raw {
		t.Errorf("as read: % x, %v", got, err)
	}
	l.G = 0x21
	got, err := l.Bytes()
	if want := [LEDSize]byte{0x01, 0x10, 0x21, 0x30}; err != nil || got != want {
		t.Errorf("changed: % x, %v; want % x", got, err, want)
	}

	breathing := [LEDSize]byte{0x0a, 0xff, 0x00, 0x00, 0x0f, 0xa0, 0x01, 0x64, 0x00, 0x00, 0x00}
	b := ParseLED(breathing)
	if b.Known() {
		t.Error("breathing is known")
	}
	if got, err := b.Bytes(); err != nil || got != breathing {
		t.Errorf("breathing as read: % x, %v", got, err)
	}
	// An intensity of 0 as read is kept: the page shows it as 100.
	zero := measuredLED
	zero[8] = 0
	if got, err := ParseLED(zero).Bytes(); err != nil || got != zero {
		t.Errorf("intensity 0 as read: % x, %v", got, err)
	}
}

func TestSetLightingAsReadChangesNothing(t *testing.T) {
	s := load(t, "sector-0001.bin")
	p := measured(t)
	if err := p.SetLighting(p.Zone(ZoneLogo), p.Zone(ZoneWheel)); err != nil {
		t.Fatal(err)
	}
	// The same lighting made anew: entries 2 and 3 stay as read too.
	if err := p.SetLighting(LED{Mode: LEDCycle, PeriodMs: 8000, Intensity: 100}, LED{Mode: LEDCycle, PeriodMs: 8000, Intensity: 100}); err != nil {
		t.Fatal(err)
	}
	if d := differ(p.Bytes(), s); len(d) != 0 {
		t.Fatalf("setting what was read changed the offsets %v", d)
	}
}

func TestSetLightingWritesOnlyTheLEDs(t *testing.T) {
	s := load(t, "sector-0001.bin")
	p := measured(t)
	red := LED{Mode: LEDFixed, R: 0xff}
	cycle := LED{Mode: LEDCycle, PeriodMs: 4000, Intensity: 80}
	if err := p.SetLighting(red, cycle); err != nil {
		t.Fatal(err)
	}
	got := p.Bytes()
	for _, i := range differ(got, s) {
		if (i < 208 || i > 251) && i != 253 && i != 254 {
			t.Errorf("offset %d changed", i)
		}
	}
	if Check(got) != nil {
		t.Error("the check value does not match")
	}
	// The scroll wheel is entry 0, the logo entry 1, and 2 and 3 are
	// their copies.
	wantRed := []byte{0x01, 0xff, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	wantCycle := []byte{0x03, 0, 0, 0, 0, 0, 0x0f, 0xa0, 0x50, 0, 0}
	for i, want := range [][]byte{wantCycle, wantRed, wantCycle, wantRed} {
		at := 208 + 11*i
		if !bytes.Equal(got[at:at+11], want) {
			t.Errorf("entry %d: % x, want % x", i, got[at:at+11], want)
		}
	}
	q, err := Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if !q.LED(0).Same(cycle) || !q.LED(1).Same(red) || !q.LED(2).Same(cycle) || !q.LED(3).Same(red) {
		t.Errorf("parsed back: %+v %+v %+v %+v", q.LED(0), q.LED(1), q.LED(2), q.LED(3))
	}
	if !q.Zone(ZoneLogo).Same(red) || !q.Zone(ZoneWheel).Same(cycle) {
		t.Errorf("zones: logo %+v, scroll wheel %+v", q.Zone(ZoneLogo), q.Zone(ZoneWheel))
	}
}

// One zone changed copies both into the entries for resting, the other as
// read.
func TestSetLightingCopiesBothZones(t *testing.T) {
	p := measured(t)
	if err := p.SetLighting(LED{Mode: LEDOff}, p.Zone(ZoneWheel)); err != nil {
		t.Fatal(err)
	}
	got := p.Bytes()
	if !bytes.Equal(got[219:230], make([]byte, 11)) || !bytes.Equal(got[241:252], make([]byte, 11)) {
		t.Errorf("logo % x, resting % x", got[219:230], got[241:252])
	}
	if !bytes.Equal(got[208:219], measuredLED[:]) || !bytes.Equal(got[230:241], measuredLED[:]) {
		t.Errorf("scroll wheel % x, resting % x", got[208:219], got[230:241])
	}
}

func TestSetLightingKeepsAModeNotKnownOnlyAsRead(t *testing.T) {
	breathing := []byte{0x0a, 0x00, 0x80, 0xff, 0x0f, 0xa0, 0x01, 0x64, 0x00, 0x00, 0x00}
	s := load(t, "sector-0001.bin")
	copy(s[208:], breathing)
	crc := CRC(s[:253])
	s[253], s[254] = byte(crc>>8), byte(crc)
	p, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	wheel := p.Zone(ZoneWheel)
	// The logo changed, the scroll wheel's breathing kept byte for byte.
	if err := p.SetLighting(LED{Mode: LEDFixed, B: 0xff}, wheel); err != nil {
		t.Fatal(err)
	}
	got := p.Bytes()
	if !bytes.Equal(got[208:219], breathing) || !bytes.Equal(got[230:241], breathing) {
		t.Errorf("scroll wheel % x, resting % x", got[208:219], got[230:241])
	}
	// The scroll wheel's breathing given to the logo is refused, and
	// nothing changes.
	before := p.Bytes()
	if err := p.SetLighting(wheel, wheel); !errors.Is(err, ErrLED) {
		t.Errorf("breathing on the logo: %v, want ErrLED", err)
	}
	if !bytes.Equal(p.Bytes(), before) {
		t.Error("a refused lighting changed the profile")
	}
	if err := p.SetLighting(p.Zone(ZoneLogo), LED{Mode: LEDCycle, PeriodMs: 8000}); !errors.Is(err, ErrLED) {
		t.Errorf("intensity 0: %v, want ErrLED", err)
	}
	if !bytes.Equal(p.Bytes(), before) {
		t.Error("a refused lighting changed the profile")
	}
}
