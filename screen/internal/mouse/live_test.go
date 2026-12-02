// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// The zone effects G HUB sent to our G703 in a USB capture on 2026-12-02
// (feature index 07 there, as in the fake): one colour 64c6c6 on the logo,
// a breathing on the scroll wheel and a colour cycle on the logo.
var (
	capturedColour    = []byte{0x11, 0x01, 0x07, 0x1a, 0x01, 0x01, 0x64, 0xc6, 0xc6, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01}
	capturedBreathing = []byte{0x11, 0x01, 0x07, 0x1a, 0x00, 0x03, 0xf8, 0xe7, 0x1c, 0x13, 0x88, 0x00, 0x32, 0x00, 0x00, 0x00, 0x01}
	capturedCycle     = []byte{0x11, 0x01, 0x07, 0x1a, 0x01, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1f, 0x40, 0x64, 0x00, 0x00, 0x01}
)

// The LED entries whose bytes 1 to 10 are the parameters of the captured
// zone effects.
var (
	entryColour    = []byte{0x01, 0x64, 0xc6, 0xc6, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	entryBreathing = []byte{0x0a, 0xf8, 0xe7, 0x1c, 0x13, 0x88, 0x00, 0x32, 0x00, 0x00, 0x00}
)

// liveSent returns the zone effects written to fm, as whole reports.
func liveSent(fm *hidpp.FakeMouse) [][]byte {
	at := slices.Index(fm.Features, hidpp.FeatureRGBEffects)
	if at < 0 {
		return nil
	}
	ix := byte(at + 1)
	var out [][]byte
	for _, tr := range fm.Transports() {
		for _, w := range tr.Written() {
			if w[2] == ix && w[3]>>4 == 1 {
				out = append(out, w)
			}
		}
	}
	return out
}

// report pads b to a long report.
func report(b []byte) []byte {
	out := make([]byte, hidpp.LongLen)
	copy(out, b)
	return out
}

// saveButton saves Scroll Lock on Back, which writes and selects.
func saveButton(t *testing.T, o *mouse.Owner) mouse.Outcome {
	t.Helper()
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	out, err := o.Save(e)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Written {
		t.Fatal("nothing written")
	}
	return out
}

// selectIndex is the place in fm's requests of the last select.
func selectIndex(fm *hidpp.FakeMouse) int {
	at := -1
	for i, r := range fm.Requests() {
		if r.Feature == hidpp.FeatureOnboardProfiles && r.Function == fnSelect {
			at = i
		}
	}
	return at
}

// A save that changes only a button sends entries 0 and 1 live after the
// select: the measured colour cycle to both zones, as G HUB sent it.
func TestSaveSendsTheLightingLive(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	saveButton(t, o)
	got := liveSent(fm)
	wheel := report(capturedCycle)
	wheel[4] = 0x00
	if len(got) != 2 || !bytes.Equal(got[0], wheel) || !bytes.Equal(got[1], report(capturedCycle)) {
		t.Fatalf("sent live:\n% x\nwant\n% x\n% x", got, wheel, report(capturedCycle))
	}
	// After the select, and before the reading after the save.
	rs := fm.Requests()
	sel := selectIndex(fm)
	first := slices.IndexFunc(rs, func(r hidpp.Request) bool { return r.Feature == hidpp.FeatureRGBEffects })
	if sel < 0 || first < sel {
		t.Errorf("the select at %d, the first request to the RGB effects at %d", sel, first)
	}
	if n := slices.IndexFunc(rs[sel:], func(r hidpp.Request) bool { return r.Feature == hidpp.FeatureOnboardProfiles && r.Function == 2 }); n >= 0 && n+sel < first {
		t.Errorf("the mouse was read again before the live send")
	}
	onlyAllowed(t, fm)
}

// Entries with the bytes of the captured one colour and breathing are sent
// with exactly the bytes G HUB sent.
func TestLiveSendIsWhatGHubSent(t *testing.T) {
	fm := measured(t)
	s := withSector(fm.Sectors[1], 208, entryBreathing...)
	fm.Sectors[1] = withSector(s, 219, entryColour...)
	o := mousetest.Owner(t, fm)
	saveButton(t, o)
	got := liveSent(fm)
	if len(got) != 2 || !bytes.Equal(got[0], report(capturedBreathing)) || !bytes.Equal(got[1], report(capturedColour)) {
		t.Fatalf("sent live:\n% x\nwant\n% x\n% x", got, report(capturedBreathing), report(capturedColour))
	}
}

// The live send waits LiveDelay after the select, before its first request
// to the RGB effects.
func TestLiveSendWaitsAfterTheSelect(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	var waited []time.Duration
	at := -1
	o.Sleep = func(d time.Duration) {
		waited = append(waited, d)
		at = len(fm.Requests())
	}
	saveButton(t, o)
	if len(waited) != 1 || waited[0] != mouse.LiveDelay || mouse.LiveDelay != 1500*time.Millisecond {
		t.Fatalf("waited %v, want once %v", waited, 1500*time.Millisecond)
	}
	rs := fm.Requests()
	sel := selectIndex(fm)
	first := slices.IndexFunc(rs, func(r hidpp.Request) bool { return r.Feature == hidpp.FeatureRGBEffects })
	if !(sel >= 0 && sel < at && at <= first) {
		t.Errorf("the select at %d, the wait after %d requests, the first live request at %d", sel, at, first)
	}
}

// A one colour as Commander writes it, with 00 after R G B, is sent with
// 02 there, as G HUB sent it.
func TestLiveSendOneColourAsGHub(t *testing.T) {
	fm := measured(t)
	fm.Sectors[1] = withSector(fm.Sectors[1], 219, 0x01, 0x64, 0xc6, 0xc6, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00)
	o := mousetest.Owner(t, fm)
	saveButton(t, o)
	got := liveSent(fm)
	if len(got) != 2 || !bytes.Equal(got[1], report(capturedColour)) {
		t.Fatalf("sent live:\n% x\nwant for the logo\n% x", got, report(capturedColour))
	}
}

// The position is the one the mouse lists for the effect, not a fixed one.
func TestLiveSendLooksThePositionUp(t *testing.T) {
	fm := measured(t)
	s := withSector(fm.Sectors[1], 208, entryBreathing...)
	fm.Sectors[1] = withSector(s, 219, entryColour...)
	fm.Zones = [][]uint16{{0x000a, 0x0000, 0x0003, 0x0001}, {0x0003, 0x0001, 0x000a, 0x0000}}
	o := mousetest.Owner(t, fm)
	saveButton(t, o)
	got := liveSent(fm)
	if len(got) != 2 || got[0][4] != 0 || got[0][5] != 0 || got[1][4] != 1 || got[1][5] != 1 {
		t.Fatalf("sent live: % x", got)
	}
}

func TestLiveSendSkips(t *testing.T) {
	other := []byte{0x05, 0x00, 0x80, 0xff, 0x0f, 0xa0, 0x01, 0x64, 0x00, 0x00, 0x00}
	for name, c := range map[string]struct {
		change func(fm *hidpp.FakeMouse)
		zones  []byte // the zones sent
		line   string
	}{
		"a mode not known": {func(fm *hidpp.FakeMouse) {
			fm.Sectors[1] = withSector(fm.Sectors[1], 208, other...)
		}, []byte{1}, "mouse: zone 0 not sent live: entry 0 has mode 05"},
		"an effect the zone does not list": {func(fm *hidpp.FakeMouse) {
			fm.Sectors[1] = withSector(fm.Sectors[1], 219, entryColour...)
			fm.Zones[1] = []uint16{0x0000, 0x0003, 0x000a}
		}, []byte{0}, "mouse: zone 1 not sent live: it does not list effect 0001"},
		"a zone the mouse does not have": {func(fm *hidpp.FakeMouse) {
			fm.Zones = fm.Zones[:1]
		}, []byte{0}, "mouse: zone 1 not sent live: its effects could not be read"},
		"no RGB effects": {func(fm *hidpp.FakeMouse) {
			fm.Features[slices.Index(fm.Features, hidpp.FeatureRGBEffects)] = 0x1e22
		}, nil, "mouse: zone 0 not sent live: its effects could not be read"},
	} {
		fm := measured(t)
		c.change(fm)
		o := mousetest.Owner(t, fm)
		lines := logs(o)
		out := saveButton(t, o)
		if out.Reading.Profile == nil {
			t.Errorf("%s: no reading after the save", name)
		}
		var zones []byte
		for _, w := range liveSent(fm) {
			zones = append(zones, w[4])
		}
		if !bytes.Equal(zones, c.zones) {
			t.Errorf("%s: zones %v sent, want %v", name, zones, c.zones)
		}
		if !slices.ContainsFunc(lines(), func(l string) bool { return strings.HasPrefix(l, c.line) }) {
			t.Errorf("%s: no log line %q in %q", name, c.line, lines())
		}
	}
}

// A live send the mouse refuses is logged; the save has succeeded.
func TestAFailedLiveSendDoesNotFailTheSave(t *testing.T) {
	// The place of the first zone effect among the requests, from a run.
	fm := measured(t)
	saveButton(t, mousetest.Owner(t, fm))
	first := slices.IndexFunc(fm.Requests(), func(r hidpp.Request) bool {
		return r.Feature == hidpp.FeatureRGBEffects && r.Function == 1
	})
	if first < 0 {
		t.Fatal("nothing sent live")
	}

	fm = measured(t)
	fm.Fail = map[int]byte{first: 4}
	o := mousetest.Owner(t, fm)
	lines := logs(o)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	out, err := o.Save(e)
	if err != nil || !out.Written || out.Reading.Profile == nil {
		t.Fatalf("%+v, %v", out, err)
	}
	if got := sum(fm.Sectors[1]); got != hashScrollOnBack {
		t.Errorf("sector 1 is %s, want %s", got, hashScrollOnBack)
	}
	if !slices.ContainsFunc(lines(), func(l string) bool { return strings.HasPrefix(l, "mouse: zone 0 could not be sent live: ") }) {
		t.Errorf("no log line in %q", lines())
	}
	// The other zone is still sent.
	if got := liveSent(fm); len(got) != 2 || got[1][4] != 1 {
		t.Errorf("sent live: % x", got)
	}
	allClosed(t, fm)
}

// A mouse that stops answering during the live send is not asked again.
func TestLiveSendStopsWhenTheMouseIsGone(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	ix := byte(slices.Index(fm.Features, hidpp.FeatureRGBEffects) + 1)
	openWith(o, fm, func(req []byte) {
		if req[2] == ix {
			fm.Silent = true
		}
	})
	out, err := o.Save(e)
	if err != nil || !out.Written {
		t.Fatalf("%+v, %v", out, err)
	}
	n := 0
	for _, r := range fm.Requests() {
		if r.Feature == hidpp.FeatureRGBEffects {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d requests to the RGB effects, want 1", n)
	}
}

// A save that changes nothing selects nothing and sends nothing live.
func TestSaveWithoutAChangeSendsNothingLive(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	if _, err := o.Save(readEdit(t, o)); err != nil {
		t.Fatal(err)
	}
	if got := liveSent(fm); len(got) != 0 {
		t.Errorf("sent live: % x", got)
	}
}

// Restore default settings sends the lighting of the profile it selects,
// also when it wrote nothing.
func TestRestoreSendsTheLightingLive(t *testing.T) {
	for name, change := range map[string]bool{"after a change": true, "without a change": false} {
		fm := measured(t)
		o := mousetest.Owner(t, fm)
		if change {
			e := readEdit(t, o)
			e.Lighting = &[g703.LEDZones]g703.LED{{Mode: g703.LEDOff}, {Mode: g703.LEDFixed, G: 0xff}}
			if _, err := o.Save(e); err != nil {
				t.Fatal(err)
			}
		} else {
			saveMeasured(t, o)
		}
		before := len(liveSent(fm))
		if _, err := o.RestoreDefaults(); err != nil {
			t.Fatal(err)
		}
		got := liveSent(fm)[before:]
		wheel := report(capturedCycle)
		wheel[4] = 0x00
		if len(got) != 2 || !bytes.Equal(got[0], wheel) || !bytes.Equal(got[1], report(capturedCycle)) {
			t.Errorf("%s: sent live % x", name, got)
		}
		// Right after the select, the feature lookup aside.
		sel := selectIndex(fm)
		next := slices.IndexFunc(fm.Requests()[sel+1:], func(r hidpp.Request) bool { return r.Feature != 0x0000 })
		if sel < 0 || next < 0 || fm.Requests()[sel+1+next].Feature != hidpp.FeatureRGBEffects {
			t.Errorf("%s: the live send does not follow the select", name)
		}
		onlyAllowed(t, fm)
	}
}

// A save whose read back differs writes back what the mouse held and
// selects it; that lighting is sent live.
func TestSaveReadBackDiffersSendsWhatIsHeldLive(t *testing.T) {
	fm := measured(t)
	held := bytes.Clone(fm.Sectors[1])
	writes := 0
	fm.Stored = func(sector uint16, data []byte) []byte {
		writes++
		if writes == 1 {
			data[100] ^= 0xff
		}
		return data
	}
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Lighting = &[g703.LEDZones]g703.LED{{Mode: g703.LEDOff}, {Mode: g703.LEDFixed, G: 0xff}}
	if _, err := o.Save(e); err == nil {
		t.Fatal("no error")
	}
	if !bytes.Equal(fm.Sectors[1], held) {
		t.Fatal("what the mouse held was not written back")
	}
	got := liveSent(fm)
	if len(got) != 2 || !bytes.Equal(got[1], report(capturedCycle)) {
		t.Errorf("sent live % x", got)
	}
}
