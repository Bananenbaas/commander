// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"bytes"
	"encoding/hex"
	"slices"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func report(t *testing.T, text string) []byte {
	t.Helper()
	data, err := hex.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return append(data, make([]byte, reportLen-len(data))...)
}

const measuredState = "1114000002bf00f0cc20011e001e00010213141500003200008080"

func measuredDock() layout.EverestDock {
	return layout.EverestDock{
		Clock: "digital", MenuColor: "#F0CC20", Screensaver: true, ScreensaverAfter: 30, ScreensaverShows: "picture", ScreenOffAfter: 30,
		Menus: layout.EverestMenus{Clock: true, Profile: true, Lighting: true, Volume: true, Brightness: true, PCInfo: true},
	}
}

func TestDockSettingsMeasured(t *testing.T) {
	state := report(t, measuredState)
	if got := dockOf(state); got != measuredDock() {
		t.Fatalf("%+v", got)
	}
	for _, c := range []struct {
		change func(*layout.EverestDock)
		want   string
	}{
		{func(d *layout.EverestDock) {}, "1114000102bf00f0cc20011e001e00010213141500003200008080"},
		{func(d *layout.EverestDock) { d.Menus.Clock = false }, "1114000102be00f0cc20011e001e00010213141500003200008080"},
		{func(d *layout.EverestDock) { d.Menus.Profile = false }, "1114000102bd00f0cc20011e001e00010213141500003200008080"},
		{func(d *layout.EverestDock) { d.Menus.Lighting = false }, "1114000102bb00f0cc20011e001e00010213141500003200008080"},
		{func(d *layout.EverestDock) { d.Menus.Volume = false }, "1114000102b700f0cc20011e001e00010213141500003200008080"},
		{func(d *layout.EverestDock) { d.Menus.Brightness = false }, "1114000102af00f0cc20011e001e00010213141500003200008080"},
		{func(d *layout.EverestDock) { d.Menus.PCInfo = false }, "11140001029f00f0cc20011e001e00010213141500003200008080"},
		{func(d *layout.EverestDock) { d.MenuColor = "#2DE217" }, "1114000102bf002de217011e001e00010213141500003200008080"},
		{func(d *layout.EverestDock) { d.ScreenOff, d.ScreensaverAfter = true, 60 }, "1114000102bf00f0cc20033c001e00010213141500003200008080"},
		{func(d *layout.EverestDock) { d.Screensaver, d.ScreenOffAfter = false, 3600 }, "1114000102bf00f0cc20001e00100e010213141500003200008080"},
	} {
		d := measuredDock()
		c.change(&d)
		got := dockCommand(state, d)
		if !bytes.Equal(got, report(t, c.want)) || !dockAllowed(got, state) {
			t.Errorf("got %x, want %s", got, c.want)
		}
		got[3] = 0
		if back := dockOf(got); back != d {
			t.Errorf("read back %+v, want %+v", back, d)
		}
	}
	for shows, half := range map[string]byte{"picture": 0, "clock": 1, "stopwatch": 3, "timer": 4, "volume": 7, "brightness": 8, "cpu": 9, "gpu": 10, "disk": 11, "internet": 12, "memory": 13, "apm": 14} {
		d := measuredDock()
		d.ScreensaverShows = shows
		got := dockCommand(state, d)
		if got[10] != half<<4|1 || !dockAllowed(got, state) || dockOf(got).ScreensaverShows != shows {
			t.Errorf("%s: %x", shows, got)
		}
	}
	for _, shows := range layout.EverestShows {
		if _, ok := showsCode(shows); !ok {
			t.Errorf("no code for %s", shows)
		}
	}
	d := measuredDock()
	d.ScreenOffAfter = 4
	if dockCommand(state, d) != nil {
		t.Error("made a command of settings that don't check")
	}
}

func TestDockSettingsOutOfRangeAreReadInRange(t *testing.T) {
	state := report(t, "1114000002c000000000250000ffff")
	got := dockOf(state)
	if err := got.Check(); err != nil {
		t.Fatal(err)
	}
	if got.ScreensaverAfter != 5 || got.ScreenOffAfter != 3600 || !got.Menus.Clock || got.ScreensaverShows != "clock" {
		t.Fatalf("%+v", got)
	}
}

func TestDockSettingsChangeNoOtherByte(t *testing.T) {
	state := report(t, measuredState)
	for i := range state {
		state[i] |= byte(i) & 0x15
	}
	copy(state, []byte{0x11, 0x14, 0, 0, 1})
	d := measuredDock()
	good := dockCommand(state, d)
	if !dockAllowed(good, state) {
		t.Fatalf("refused %x", good)
	}
	free := []int{5, 7, 8, 9, 10, 11, 12, 13, 14}
	for i := range good {
		if slices.Contains(free, i) {
			continue
		}
		for bit := range 8 {
			bad := bytes.Clone(good)
			bad[i] ^= 1 << bit
			if dockAllowed(bad, state) {
				t.Errorf("allowed %x at %d", bad[i], i)
			}
		}
	}
	for what, change := range map[string]func(b []byte){
		"APM counter":          func(b []byte) { b[5] ^= 0x40 },
		"Custom mode":          func(b []byte) { b[5] ^= 0x80 },
		"no menu":              func(b []byte) { b[5] &^= 0x3f },
		"bit 04":               func(b []byte) { b[10] ^= 0x04 },
		"bit 08":               func(b []byte) { b[10] ^= 0x08 },
		"screensaver 2":        func(b []byte) { b[10] = b[10]&0x0f | 0x20 },
		"screensaver 5":        func(b []byte) { b[10] = b[10]&0x0f | 0x50 },
		"screensaver 6":        func(b []byte) { b[10] = b[10]&0x0f | 0x60 },
		"screensaver f":        func(b []byte) { b[10] = b[10]&0x0f | 0xf0 },
		"4 seconds":            func(b []byte) { b[11], b[12] = 4, 0 },
		"3601 seconds":         func(b []byte) { b[11], b[12] = 0x11, 0x0e },
		"4 seconds to off":     func(b []byte) { b[13], b[14] = 4, 0 },
		"3601 seconds to off":  func(b []byte) { b[13], b[14] = 0x11, 0x0e },
		"the other byte order": func(b []byte) { b[13], b[14] = 0x0e, 0x10 },
	} {
		bad := bytes.Clone(good)
		change(bad)
		if dockAllowed(bad, state) {
			t.Errorf("allowed %s", what)
		}
	}
	for what, answer := range map[string][]byte{
		"no answer":        nil,
		"a short answer":   state[:63],
		"an answer before": report(t, measuredState),
		"a written answer": good,
	} {
		if dockAllowed(good, answer) {
			t.Errorf("allowed after %s", what)
		}
	}
	for _, side := range []byte{0, 3} {
		away := bytes.Clone(state)
		away[4] = side
		if dockAllowed(dockCommand(away, d), away) {
			t.Errorf("allowed with side %d", side)
		}
	}
	if Allowed(good) {
		t.Error("allowed without an answer")
	}
	if dockAllowed(good[:63], state) || dockAllowed(append(bytes.Clone(good), 0), state) {
		t.Error("allowed another length")
	}
}

func TestClockMeasured(t *testing.T) {
	at := time.Date(2026, 12, 28, 16, 18, 13, 0, time.UTC)
	for form, want := range map[string]string{"digital": "1184000100000c1c10120d0100", "analog": "1184000100000c1c10120d0001"} {
		if got := clockCommand(at, form); !bytes.Equal(got, report(t, want)) || !Allowed(got) {
			t.Errorf("%s: %x", form, got)
		}
	}
	for _, bad := range []string{
		"1184", "1184000000000c1c10120d0100", "1184000100000d1c10120d0100", "118400010000001c10120d0100", "1184000100000c0010120d0100",
		"1184000100000c2010120d0100", "1184000100000c1c18120d0100", "1184000100000c1c103c0d0100", "1184000100000c1c10123c0100",
		"1184000100000c1c10120d0000", "1184000100000c1c10120d0101", "1184000100000c1c10120d0200", "1184000100000c1c10120d010001",
		"1184010100000c1c10120d0100", "1184000101000c1c10120d0100", "1184000100010c1c10120d0100",
	} {
		if Allowed(report(t, bad)) {
			t.Errorf("allowed %s", bad)
		}
	}
	if clockCommand(at, "round") != nil {
		t.Error("made a clock that doesn't exist")
	}
}

func TestValuesMeasured(t *testing.T) {
	for want, got := range map[string][]byte{
		"118100002c": valueCommand(0, 44), "118101000d": valueCommand(1, 13), "1181020001": valueCommand(2, 1), "1181030000": valueCommand(3, 0),
		"1181040025": valueCommand(4, 37), "118300005e": volumeCommand(94), "1181000064": valueCommand(0, 140), "1183000000": volumeCommand(-1),
	} {
		if !bytes.Equal(got, report(t, want)) || !Allowed(got) {
			t.Errorf("%x, want %s", got, want)
		}
	}
	for _, bad := range []string{
		"1181050007", "1181060007", "118100012c", "1181000065", "118100002c01", "1183000065", "1183010000", "1183000100", "118300005e01",
		"1180000001", "1182000001", "1185000001", "11120000", "1101000002", "1355", "140000000206", "aa552103", "aa5522", "1200000032",
	} {
		if Allowed(report(t, bad)) || dockAllowed(report(t, bad), report(t, measuredState)) {
			t.Errorf("allowed %s", bad)
		}
	}
}

func TestWhatTheDockShows(t *testing.T) {
	for _, c := range []struct {
		menu, saver byte
		want        []byte
		volume      bool
	}{
		{0x00, 0x00, nil, false},
		{0x61, 0x00, []byte{0}, false},
		{0x62, 0x00, []byte{1}, false},
		{0x65, 0x00, []byte{4}, false},
		{0x60, 0x00, nil, false},
		{0x66, 0x00, nil, false},
		{0x71, 0x00, nil, false},
		{0x41, 0x00, nil, true},
		{0x51, 0x00, nil, false},
		{0x14, 0x11, nil, false},
		{0x00, 0x90, nil, false},
		{0x00, 0x91, []byte{0}, false},
		{0x00, 0xd3, []byte{4}, false},
		{0x00, 0xe1, nil, false},
		{0x61, 0x91, []byte{0}, false},
		{0x62, 0xb1, []byte{1, 2}, false},
		{0x00, 0x71, nil, true},
		{0x00, 0x70, nil, false},
	} {
		b := report(t, measuredState)
		b[6], b[10] = c.menu, c.saver
		if got, volume := dockShows(b); !slices.Equal(got, c.want) || volume != c.volume {
			t.Errorf("menu %02x, screensaver %02x: %v %v", c.menu, c.saver, got, volume)
		}
	}
}
