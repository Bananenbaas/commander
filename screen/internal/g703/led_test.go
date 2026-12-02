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

// withLEDs is the measured profile with the four LED entries given, the
// check value made right.
func withLEDs(t *testing.T, entries ...[LEDSize]byte) *Profile {
	t.Helper()
	s := load(t, "sector-0001.bin")
	for i, e := range entries {
		copy(s[208+11*i:], e[:])
	}
	crc := CRC(s[:253])
	s[253], s[254] = byte(crc>>8), byte(crc)
	p, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDim(t *testing.T) {
	for name, c := range map[string]struct {
		l          LED
		brightness int
		want       LED
	}{
		"a cycle at 50":           {LED{Mode: LEDCycle, PeriodMs: 8000, Intensity: 100}, 50, LED{Mode: LEDCycle, PeriodMs: 8000, Intensity: 50}},
		"a cycle at intensity 0":  {LED{Mode: LEDCycle, PeriodMs: 8000}, 30, LED{Mode: LEDCycle, PeriodMs: 8000, Intensity: 30}},
		"a cycle at least 1":      {LED{Mode: LEDCycle, PeriodMs: 1000, Intensity: 10}, 1, LED{Mode: LEDCycle, PeriodMs: 1000, Intensity: 1}},
		"a breathing":             {LED{Mode: LEDBreathing, R: 0xff, B: 0x10, PeriodMs: 4000, Waveform: 2, Intensity: 80}, 25, LED{Mode: LEDBreathing, R: 0xff, B: 0x10, PeriodMs: 4000, Waveform: 2, Intensity: 20}},
		"one colour":              {LED{Mode: LEDFixed, R: 0xff, G: 0x80, B: 0x01}, 50, LED{Mode: LEDFixed, R: 0x80, G: 0x40, B: 0x01}},
		"off":                     {LED{Mode: LEDOff}, 50, LED{Mode: LEDOff}},
		"one colour at 100":       {LED{Mode: LEDFixed, R: 0xff}, 100, LED{Mode: LEDFixed, R: 0xff}},
		"a breathing at 100 kept": {LED{Mode: LEDBreathing, G: 1, PeriodMs: 1000, Intensity: 0}, 100, LED{Mode: LEDBreathing, G: 1, PeriodMs: 1000, Intensity: 0}},
	} {
		if got := Dim(c.l, c.brightness); !got.Same(c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	// A mode not known stays as it is.
	other := ParseLED([LEDSize]byte{0x05, 0x01, 0x02})
	if got := Dim(other, 10); !got.Same(other) {
		t.Errorf("a mode not known: %+v", got)
	}
}

func TestStillAsRead(t *testing.T) {
	cycle100 := measuredLED
	cycle50 := measuredWakeLED
	red := [LEDSize]byte{0x01, 0xff}
	redHalf := [LEDSize]byte{0x01, 0x80}
	off := [LEDSize]byte{}
	other := [LEDSize]byte{0x05, 0x00, 0x80}
	blue := [LEDSize]byte{0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x64}
	blue37 := [LEDSize]byte{0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x25}
	for name, c := range map[string]struct {
		entries    [4][LEDSize]byte // wheel, logo, wheel still, logo still
		kind       int
		brightness int
	}{
		// What our G703 came with: a colour cycle at 50 under one at 100.
		"factory": {[4][LEDSize]byte{cycle100, cycle100, cycle50, cycle50}, StillDimmed, 50},
		// What Commander wrote before this setting: copies.
		"copies":                     {[4][LEDSize]byte{red, cycle100, red, cycle100}, StillDimmed, 100},
		"copies of a mode not known": {[4][LEDSize]byte{other, red, other, red}, StillDimmed, 100},
		"one colour at half":         {[4][LEDSize]byte{red, cycle100, redHalf, cycle50}, StillDimmed, 50},
		"a breathing at 37":          {[4][LEDSize]byte{off, blue, off, blue37}, StillDimmed, 37},
		"both off":                   {[4][LEDSize]byte{red, cycle100, off, off}, StillOff, StillBrightness},
		"all off":                    {[4][LEDSize]byte{off, off, off, off}, StillOff, StillBrightness},
		"two brightnesses":           {[4][LEDSize]byte{red, cycle100, redHalf, blue}, StillOwn, StillBrightness},
		"another colour":             {[4][LEDSize]byte{red, cycle100, blue, cycle100}, StillOwn, StillBrightness},
		"one off, one copied":        {[4][LEDSize]byte{red, cycle100, off, cycle100}, StillOwn, StillBrightness},
		"brighter than in use":       {[4][LEDSize]byte{cycle50, cycle50, cycle100, cycle100}, StillOwn, StillBrightness},
	} {
		p := withLEDs(t, c.entries[:]...)
		s := p.Still()
		if s.Kind != c.kind || s.Brightness != c.brightness {
			t.Errorf("%s: kind %d at %d, want %d at %d", name, s.Kind, s.Brightness, c.kind, c.brightness)
		}
		// The zones are the entries as read, the logo first.
		if !s.Zones[ZoneWheel].Same(ParseLED(c.entries[2])) || !s.Zones[ZoneLogo].Same(ParseLED(c.entries[3])) {
			t.Errorf("%s: zones %+v", name, s.Zones)
		}
	}
}

// Brightnesses that round to the same bytes: the middle of them.
func TestStillDimmedRounded(t *testing.T) {
	cycle30 := [LEDSize]byte{0x03, 0, 0, 0, 0, 0, 0x1f, 0x40, 30}
	cycle15 := [LEDSize]byte{0x03, 0, 0, 0, 0, 0, 0x1f, 0x40, 15}
	p := withLEDs(t, cycle30, cycle30, cycle15, cycle15)
	// 30 at 49, 50 and 51 % is 15.
	if s := p.Still(); s.Kind != StillDimmed || s.Brightness != 50 {
		t.Errorf("%+v", s)
	}
	cycle10 := [LEDSize]byte{0x03, 0, 0, 0, 0, 0, 0x1f, 0x40, 10}
	cycle3 := [LEDSize]byte{0x03, 0, 0, 0, 0, 0, 0x1f, 0x40, 3}
	p = withLEDs(t, cycle10, cycle10, cycle3, cycle3)
	// 10 at 25 to 34 % is 3.
	if s := p.Still(); s.Kind != StillDimmed || s.Brightness != 29 {
		t.Errorf("%+v", s)
	}
	// Saved again as read, the bytes stay.
	before := p.Bytes()
	if err := p.SetLighting(p.Zone(ZoneLogo), p.Zone(ZoneWheel), p.Still()); err != nil {
		t.Fatal(err)
	}
	if d := differ(p.Bytes(), before); len(d) != 0 {
		t.Errorf("offsets %v changed", d)
	}
}

// The lighting and the setting as read keep all four entries byte for
// byte, also bytes their modes do not use.
func TestSetLightingAsReadChangesNothing(t *testing.T) {
	stray := [LEDSize]byte{0x01, 0x10, 0x20, 0x30, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0x01, 0x02}
	offStray := [LEDSize]byte{0x00, 0x00, 0x07}
	other := [LEDSize]byte{0x05, 0x00, 0x80, 0xff, 0x0f, 0xa0, 0x01, 0x64, 0x00, 0x00, 0x00}
	for name, p := range map[string]*Profile{
		"measured":       measured(t),
		"copies":         withLEDs(t, stray, measuredLED, stray, measuredLED),
		"off with bytes": withLEDs(t, stray, measuredLED, offStray, offStray),
		"own":            withLEDs(t, measuredLED, stray, other, stray),
	} {
		before := p.Bytes()
		if err := p.SetLighting(p.Zone(ZoneLogo), p.Zone(ZoneWheel), p.Still()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if d := differ(p.Bytes(), before); len(d) != 0 {
			t.Errorf("%s: offsets %v changed", name, d)
		}
	}
	// The same lighting made anew, and Dimmed at 50 made anew.
	p := measured(t)
	cycle := LED{Mode: LEDCycle, PeriodMs: 8000, Intensity: 100}
	if err := p.SetLighting(cycle, cycle, Still{Kind: StillDimmed, Brightness: 50}); err != nil {
		t.Fatal(err)
	}
	if d := differ(p.Bytes(), load(t, "sector-0001.bin")); len(d) != 0 {
		t.Fatalf("setting what was read changed the offsets %v", d)
	}
}

func TestSetLightingWritesOnlyTheLEDs(t *testing.T) {
	s := load(t, "sector-0001.bin")
	p := measured(t)
	red := LED{Mode: LEDFixed, R: 0xff}
	cycle := LED{Mode: LEDCycle, PeriodMs: 4000, Intensity: 80}
	if err := p.SetLighting(red, cycle, Still{Kind: StillDimmed, Brightness: 50}); err != nil {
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
	// theirs at half the brightness.
	wantRed := []byte{0x01, 0xff, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	wantCycle := []byte{0x03, 0, 0, 0, 0, 0, 0x0f, 0xa0, 0x50, 0, 0}
	wantRedHalf := []byte{0x01, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	wantCycleHalf := []byte{0x03, 0, 0, 0, 0, 0, 0x0f, 0xa0, 0x28, 0, 0}
	for i, want := range [][]byte{wantCycle, wantRed, wantCycleHalf, wantRedHalf} {
		at := 208 + 11*i
		if !bytes.Equal(got[at:at+11], want) {
			t.Errorf("entry %d: % x, want % x", i, got[at:at+11], want)
		}
	}
	q, err := Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if !q.Zone(ZoneLogo).Same(red) || !q.Zone(ZoneWheel).Same(cycle) {
		t.Errorf("zones: logo %+v, scroll wheel %+v", q.Zone(ZoneLogo), q.Zone(ZoneWheel))
	}
	if st := q.Still(); st.Kind != StillDimmed || st.Brightness != 50 {
		t.Errorf("read back as %+v", st)
	}
}

func TestSetLightingStillOwnAndOff(t *testing.T) {
	red := LED{Mode: LEDFixed, R: 0xff}
	blue := LED{Mode: LEDBreathing, B: 0xff, PeriodMs: 4000, Intensity: 100}
	green := LED{Mode: LEDFixed, G: 0xff}
	cycle := LED{Mode: LEDCycle, PeriodMs: 2000, Intensity: 40}

	p := measured(t)
	if err := p.SetLighting(red, cycle, Still{Kind: StillOwn, Zones: [LEDZones]LED{ZoneLogo: blue, ZoneWheel: green}}); err != nil {
		t.Fatal(err)
	}
	got := p.Bytes()
	wantBlue := []byte{0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x64, 0x00, 0x00, 0x00}
	wantGreen := []byte{0x01, 0x00, 0xff, 0, 0, 0, 0, 0, 0, 0, 0}
	if !bytes.Equal(got[230:241], wantGreen) || !bytes.Equal(got[241:252], wantBlue) {
		t.Errorf("scroll wheel still % x, logo still % x", got[230:241], got[241:252])
	}
	if st := p.Still(); st.Kind != StillOwn || !st.Zones[ZoneLogo].Same(blue) || !st.Zones[ZoneWheel].Same(green) {
		t.Errorf("read back as %+v", st)
	}

	p = measured(t)
	if err := p.SetLighting(red, cycle, Still{Kind: StillOff}); err != nil {
		t.Fatal(err)
	}
	got = p.Bytes()
	if !bytes.Equal(got[230:252], make([]byte, 22)) {
		t.Errorf("still % x", got[230:252])
	}
	if st := p.Still(); st.Kind != StillOff {
		t.Errorf("read back as %+v", st)
	}
	if Check(got) != nil {
		t.Error("the check value does not match")
	}
}

// The setting as read with the lighting in use changed: Dimmed follows the
// new lighting, Own and Off stay as they are.
func TestSetLightingStillAsReadFollows(t *testing.T) {
	red := LED{Mode: LEDFixed, R: 0xff}
	p := measured(t)
	if err := p.SetLighting(red, p.Zone(ZoneWheel), p.Still()); err != nil {
		t.Fatal(err)
	}
	got := p.Bytes()
	wantRedHalf := []byte{0x01, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	if !bytes.Equal(got[241:252], wantRedHalf) || !bytes.Equal(got[230:241], measuredWakeLED[:]) {
		t.Errorf("scroll wheel still % x, logo still % x", got[230:241], got[241:252])
	}

	blue := [LEDSize]byte{0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x64}
	p = withLEDs(t, measuredLED, measuredLED, blue, blue)
	if err := p.SetLighting(red, red, p.Still()); err != nil {
		t.Fatal(err)
	}
	got = p.Bytes()
	if !bytes.Equal(got[230:241], blue[:]) || !bytes.Equal(got[241:252], blue[:]) {
		t.Errorf("own: still % x", got[230:252])
	}
}

func TestSetLightingKeepsAModeNotKnownOnlyAsRead(t *testing.T) {
	other := [LEDSize]byte{0x05, 0x00, 0x80, 0xff, 0x0f, 0xa0, 0x01, 0x64, 0x00, 0x00, 0x00}
	p := withLEDs(t, other, measuredLED, other, measuredLED)
	wheel := p.Zone(ZoneWheel)
	// The logo changed, the scroll wheel's mode kept byte for byte, and
	// Dimmed keeps it as it is while still.
	if err := p.SetLighting(LED{Mode: LEDFixed, B: 0xff}, wheel, Still{Kind: StillDimmed, Brightness: 50}); err != nil {
		t.Fatal(err)
	}
	got := p.Bytes()
	if !bytes.Equal(got[208:219], other[:]) || !bytes.Equal(got[230:241], other[:]) {
		t.Errorf("scroll wheel % x, still % x", got[208:219], got[230:241])
	}
	// The scroll wheel's mode given to the logo is refused, and
	// nothing changes.
	before := p.Bytes()
	if err := p.SetLighting(wheel, wheel, p.Still()); !errors.Is(err, ErrLED) {
		t.Errorf("the mode on the logo: %v, want ErrLED", err)
	}
	if err := p.SetLighting(p.Zone(ZoneLogo), wheel, Still{Kind: StillOwn, Zones: [LEDZones]LED{ZoneLogo: wheel, ZoneWheel: wheel}}); !errors.Is(err, ErrLED) {
		t.Errorf("the mode on the logo while still: %v, want ErrLED", err)
	}
	if err := p.SetLighting(p.Zone(ZoneLogo), LED{Mode: LEDCycle, PeriodMs: 8000}, p.Still()); !errors.Is(err, ErrLED) {
		t.Errorf("intensity 0: %v, want ErrLED", err)
	}
	for _, b := range []int{0, 101} {
		if err := p.SetLighting(p.Zone(ZoneLogo), wheel, Still{Kind: StillDimmed, Brightness: b}); !errors.Is(err, ErrLED) {
			t.Errorf("dimmed to %d: %v, want ErrLED", b, err)
		}
	}
	if err := p.SetLighting(p.Zone(ZoneLogo), wheel, Still{Kind: 7}); !errors.Is(err, ErrLED) {
		t.Errorf("kind 7: %v, want ErrLED", err)
	}
	if !bytes.Equal(p.Bytes(), before) {
		t.Error("a refused lighting changed the profile")
	}
}

// A breathing is written on either zone, and dimmed while still.
func TestSetLightingBreathing(t *testing.T) {
	p := measured(t)
	blue := LED{Mode: LEDBreathing, B: 0xff, PeriodMs: 4000, Intensity: 100}
	red := LED{Mode: LEDBreathing, R: 0xff, PeriodMs: 1000, Intensity: 40}
	if err := p.SetLighting(blue, red, Still{Kind: StillDimmed, Brightness: 50}); err != nil {
		t.Fatal(err)
	}
	got := p.Bytes()
	wantBlue := []byte{0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x64, 0x00, 0x00, 0x00}
	wantRed := []byte{0x0a, 0xff, 0x00, 0x00, 0x03, 0xe8, 0x00, 0x28, 0x00, 0x00, 0x00}
	wantBlueHalf := []byte{0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x32, 0x00, 0x00, 0x00}
	wantRedHalf := []byte{0x0a, 0xff, 0x00, 0x00, 0x03, 0xe8, 0x00, 0x14, 0x00, 0x00, 0x00}
	for i, want := range [][]byte{wantRed, wantBlue, wantRedHalf, wantBlueHalf} {
		at := 208 + 11*i
		if !bytes.Equal(got[at:at+11], want) {
			t.Errorf("entry %d: % x, want % x", i, got[at:at+11], want)
		}
	}
	if Check(got) != nil {
		t.Error("the check value does not match")
	}
}
