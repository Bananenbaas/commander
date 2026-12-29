// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTheDevicesOwnSettingGoesFirst(t *testing.T) {
	for _, tt := range []struct {
		all, this Setting
		on        bool
	}{
		{NotSet, NotSet, false}, {TurnedOff, NotSet, false}, {TurnedOn, NotSet, true},
		{NotSet, TurnedOn, true}, {TurnedOff, TurnedOn, true}, {TurnedOn, TurnedOff, false}, {TurnedOn, TurnedOn, true},
	} {
		if got := (WindowsLighting{All: tt.all, This: tt.this}).on(); got != tt.on {
			t.Errorf("%+v: %v", tt, got)
		}
	}
}

func TestAnUnsetDynamicLightingIsAskedOnce(t *testing.T) {
	b := gigabyteBench(t, 0x5711)
	b.cs = append(b.cs, lampArray(0x5711))
	b.press("1", "")
	b.then(key2{after: time.Second, do: func() {
		if b.opened != 0 {
			t.Error("opened before the tester looked")
		}
	}})
	b.press("n", "n", "stop", "n", "")
	b.run()
	p := it5711Packets()
	wantReports(t, b.fakes[0].Sent, slices.Concat(p[:7], p[7:9], p[13:15], p[15:17]))
	if n := strings.Count(b.out.String(), "Dynamic Lighting in Windows may be on for the Gigabyte lighting controller."); n != 1 {
		t.Errorf("asked %d times", n)
	}
	wants(t, "report", b.report.String(), "Paused: Dynamic Lighting in Windows may be on",
		textLooked+"\nDynamic Lighting in Windows: not set for all devices, not set for this one\n")

	b = gigabyteBench(t, 0x5711)
	b.cs = append(b.cs, lampArray(0x5711))
	b.press("1", "").then(key2{after: time.Second, do: func() { b.lighting.All = TurnedOn }}).press("stop", "n", "")
	b.run()
	if b.opened != 0 {
		t.Error("opened while Dynamic Lighting was on")
	}
	wants(t, "screen", b.out.String(), "Dynamic Lighting in Windows is on for the ")

	b = gigabyteBench(t, 0x5711)
	b.cs = append(b.cs, lampArray(0x5711))
	b.press("1", "", "s", "", "s", "n", "")
	if code := b.run(); code != 0 || b.opened != 0 {
		t.Errorf("code %d, opened %d times after leaving the device out", code, b.opened)
	}
}

func TestDynamicLightingPausesTheDevice(t *testing.T) {
	b := gigabyteBench(t, 0x5711)
	b.cs = append(b.cs, lampArray(0x5711))
	b.lighting = WindowsLighting{All: TurnedOn}
	b.press("1", "", "").then(key2{after: time.Second, do: func() { b.lighting = WindowsLighting{All: TurnedOff, This: TurnedOff} }})
	b.press("", "").then(key2{text: "one light", after: 3 * time.Second, do: func() { b.lighting.This = TurnedOn }})
	b.then(key2{after: time.Second, do: func() { b.lighting.This = TurnedOff }}).press("n", "stop", "n", "")
	b.run()
	if b.opened != 2 {
		t.Errorf("opened %d times, want 2", b.opened)
	}
	p := it5711Packets()
	wantReports(t, slices.Concat(b.fakes[0].Sent, b.fakes[1].Sent), slices.Concat(p[:7], p[:3], p[7:9], p[13:15], p[15:17]))
	if slices.ContainsFunc(b.asked, func(s string) bool { return s != "the lamps" }) {
		t.Errorf("asked Windows about %q", b.asked)
	}
	if n := strings.Count(b.out.String(), "Dynamic Lighting in Windows is on for the "); n != 3 {
		t.Errorf("asked %d times to turn it off", n)
	}
	wants(t, "report", b.report.String(), "Dynamic Lighting in Windows: on for all devices, not set for this one\n", "Paused: Dynamic Lighting in Windows is on")
}

func TestDynamicLightingThatCantReachTheDevice(t *testing.T) {
	b := gigabyteBench(t, 0x8297)
	b.lighting = WindowsLighting{All: TurnedOn}
	b.press("1", "", "stop", "n", "")
	b.run()
	if b.opened != 1 || len(b.asked) != 0 {
		t.Errorf("opened %d times, asked Windows about %q", b.opened, b.asked)
	}
	wants(t, "report", b.report.String(), "Dynamic Lighting in Windows: not offered by this device\n")
}

func TestAnUnknownDynamicLightingSettingSendsNothing(t *testing.T) {
	b := gigabyteBench(t, 0x5711)
	b.cs = append(b.cs, lampArray(0x5711))
	b.lightingErr = errors.New("no access")
	b.press("1", "", "", "stop", "n", "")
	b.run()
	if b.opened != 0 {
		t.Errorf("opened %d times", b.opened)
	}
	wants(t, "screen", b.out.String(), "couldn't check whether Dynamic Lighting is on")
	wants(t, "report", b.report.String(), "Dynamic Lighting in Windows: couldn't be checked (no access)\n")
}
