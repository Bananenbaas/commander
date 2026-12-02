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
		// The breathing written and seen working on our G703 on
		// 2026-12-02: blue, 4000 ms, waveform 00, 100.
		"breathing":             {LED{Mode: LEDBreathing, B: 0xff, PeriodMs: 4000, Intensity: 100}, [LEDSize]byte{0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x64, 0x00, 0x00, 0x00}},
		"breathing at 1 %":      {LED{Mode: LEDBreathing, R: 0x12, G: 0x34, B: 0x56, PeriodMs: 10000, Intensity: 1}, [LEDSize]byte{0x0a, 0x12, 0x34, 0x56, 0x27, 0x10, 0x00, 0x01}},
		"breathing, a waveform": {LED{Mode: LEDBreathing, R: 1, PeriodMs: 1000, Intensity: 50, Waveform: 2}, [LEDSize]byte{0x0a, 0x01, 0, 0, 0x03, 0xe8, 0x02, 0x32}},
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
		"a cycle of 0 ms":            {Mode: LEDCycle, Intensity: 100},
		"intensity 0":                {Mode: LEDCycle, PeriodMs: 8000},
		"intensity 101":              {Mode: LEDCycle, PeriodMs: 8000, Intensity: 101},
		"a breathing of 0 ms":        {Mode: LEDBreathing, B: 0xff, Intensity: 100},
		"a breathing at intensity 0": {Mode: LEDBreathing, B: 0xff, PeriodMs: 4000},
		"a breathing at 101":         {Mode: LEDBreathing, B: 0xff, PeriodMs: 4000, Intensity: 101},
		"a mode not known":           {Mode: 0x05},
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

	// A breathing with waveform 01 and a byte after its fields keeps both
	// as read; changed, it keeps the waveform it holds and the bytes it
	// does not use are 00.
	breathing := [LEDSize]byte{0x0a, 0xff, 0x00, 0x00, 0x0f, 0xa0, 0x01, 0x64, 0x00, 0x00, 0x07}
	b := ParseLED(breathing)
	if !b.Known() || b.R != 0xff || b.G != 0 || b.B != 0 || b.PeriodMs != 4000 || b.Waveform != 1 || b.Intensity != 100 {
		t.Errorf("breathing parsed as %+v", b)
	}
	if got, err := b.Bytes(); err != nil || got != breathing {
		t.Errorf("breathing as read: % x, %v", got, err)
	}
	b.PeriodMs = 2000
	got, err = b.Bytes()
	if want := [LEDSize]byte{0x0a, 0xff, 0x00, 0x00, 0x07, 0xd0, 0x01, 0x64}; err != nil || got != want {
		t.Errorf("breathing changed: % x, %v; want % x", got, err, want)
	}
	// The other fields of a breathing make it light otherwise.
	for name, f := range map[string]func(*LED){
		"colour":    func(l *LED) { l.G = 1 },
		"period":    func(l *LED) { l.PeriodMs = 4001 },
		"intensity": func(l *LED) { l.Intensity = 99 },
		"waveform":  func(l *LED) { l.Waveform = 0 },
	} {
		c := ParseLED(breathing)
		f(&c)
		if c.Same(ParseLED(breathing)) {
			t.Errorf("a breathing with another %s is the same", name)
		}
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
	other := []byte{0x05, 0x00, 0x80, 0xff, 0x0f, 0xa0, 0x01, 0x64, 0x00, 0x00, 0x00}
	s := load(t, "sector-0001.bin")
	copy(s[208:], other)
	crc := CRC(s[:253])
	s[253], s[254] = byte(crc>>8), byte(crc)
	p, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	wheel := p.Zone(ZoneWheel)
	// The logo changed, the scroll wheel's mode kept byte for byte.
	if err := p.SetLighting(LED{Mode: LEDFixed, B: 0xff}, wheel); err != nil {
		t.Fatal(err)
	}
	got := p.Bytes()
	if !bytes.Equal(got[208:219], other) || !bytes.Equal(got[230:241], other) {
		t.Errorf("scroll wheel % x, resting % x", got[208:219], got[230:241])
	}
	// The scroll wheel's mode given to the logo is refused, and
	// nothing changes.
	before := p.Bytes()
	if err := p.SetLighting(wheel, wheel); !errors.Is(err, ErrLED) {
		t.Errorf("the mode on the logo: %v, want ErrLED", err)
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

// A breathing is written on either zone, and copied for resting.
func TestSetLightingBreathing(t *testing.T) {
	p := measured(t)
	blue := LED{Mode: LEDBreathing, B: 0xff, PeriodMs: 4000, Intensity: 100}
	red := LED{Mode: LEDBreathing, R: 0xff, PeriodMs: 1000, Intensity: 40}
	if err := p.SetLighting(blue, red); err != nil {
		t.Fatal(err)
	}
	got := p.Bytes()
	wantBlue := []byte{0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x64, 0x00, 0x00, 0x00}
	wantRed := []byte{0x0a, 0xff, 0x00, 0x00, 0x03, 0xe8, 0x00, 0x28, 0x00, 0x00, 0x00}
	for i, want := range [][]byte{wantRed, wantBlue, wantRed, wantBlue} {
		at := 208 + 11*i
		if !bytes.Equal(got[at:at+11], want) {
			t.Errorf("entry %d: % x, want % x", i, got[at:at+11], want)
		}
	}
	if Check(got) != nil {
		t.Error("the check value does not match")
	}
}
