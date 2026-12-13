// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func TestTipWithBattery(t *testing.T) {
	st := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "SC"}}
	cases := []struct {
		part, want string
	}{
		{"", "Commander: SC"},
		{" · G703 95%", "Commander: SC · G703 95%"},
		{" · G703 95%, charging", "Commander: SC · G703 95%, charging"},
	}
	for _, c := range cases {
		if got := tipWith(st, kb7Product, c.part); got != c.want {
			t.Errorf("tipWith(%q) = %q, want %q", c.part, got, c.want)
		}
	}
}

// A long status is cut so that the battery stays whole and the tooltip
// within 127 units.
func TestTipWithBatteryLongStatus(t *testing.T) {
	part := " · G703 95%, charging"
	long := strings.Repeat("the configuration cannot be loaded ", 10)
	got := tipWith(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: long}}, kb7Product, part)
	if n := units(got); n != 127 {
		t.Errorf("tip of %d units, want 127: %q", n, got)
	}
	if !strings.HasPrefix(got, "Commander: the configuration") || !strings.HasSuffix(got, "…"+part) {
		t.Errorf("tip %q: want the status cut with an ellipsis, then the battery", got)
	}
	// A status that fits with the battery is not cut.
	prefix := "Commander: "
	exact := strings.Repeat("x", 127-units(prefix)-units(part))
	if got := tipWith(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: exact}}, kb7Product, part); got != prefix+exact+part {
		t.Errorf("a tip of exactly 127 units was cut: %q", got)
	}
	// A part that leaves no room is cut with the rest.
	if got := tipWith(supervisor.State{Phase: supervisor.Starting, Run: none}, kb7Product, strings.Repeat("y", 200)); units(got) != 127 {
		t.Errorf("tip of %d units, want 127", units(got))
	}
}

// fakeTray records what batteryTray hands the tray.
type fakeTray struct {
	tips    []string
	seconds []second
	mains   []string
}

type second struct {
	on  bool
	ico string
	tip string
}

func (f *fakeTray) SetTip(s string) { f.tips = append(f.tips, s) }
func (f *fakeTray) SetSecond(ico []byte, tip string) {
	f.seconds = append(f.seconds, second{len(ico) > 0, string(ico), tip})
}

func (f *fakeTray) SetMain(ico []byte) { f.mains = append(f.mains, string(ico)) }

func (f *fakeTray) lastTip() string { return f.tips[len(f.tips)-1] }

// newTestBatteryTray has the battery as an icon of its own, as the tests
// of the second icon want it.
func newTestBatteryTray(choice string) (*batteryTray, *fakeTray) {
	devices := []battery.Device{{ID: "g703", Name: "G703"}}
	b := newBatteryTray(devices, choice, true, supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}}, nil, func(string, ...any) {})
	b.draw = func(percent int, charging bool) ([]byte, error) {
		return []byte(fmt.Sprintf("%d/%v", percent, charging)), nil
	}
	f := &fakeTray{}
	return b, f
}

func levels(l battery.Level, seen bool) []battery.State {
	return []battery.State{{ID: "g703", Name: "G703", Level: l, Seen: seen}}
}

// TestBatteryTrayLevel: the level the window's page takes while the mouse
// charges is the reader's, as the tooltips show it.
func TestBatteryTrayLevel(t *testing.T) {
	b, f := newTestBatteryTray("")
	b.attach(f)
	if got := b.level("g703"); got != battery.Unknown {
		t.Fatalf("level before a read = %+v, want unknown", got)
	}
	b.setLevels(levels(battery.Level{Percent: 95, Charging: true}, true))
	if got := b.level("g703"); got != (battery.Level{Percent: 95, Charging: true}) {
		t.Fatalf("level = %+v, want 95%%, charging", got)
	}
	if got := b.level("other"); got != battery.Unknown {
		t.Fatalf("level of a device not read = %+v, want unknown", got)
	}
}

func TestBatteryTrayOff(t *testing.T) {
	b, f := newTestBatteryTray("")
	b.setState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 2}}, true)
	if len(f.tips) != 0 {
		t.Fatal("a tip before the tray is there")
	}
	b.attach(f)
	if f.lastTip() != "Commander: Profile 3" {
		t.Fatalf("tip %q", f.lastTip())
	}
	if !reflect.DeepEqual(f.seconds, []second{{}}) {
		t.Fatalf("seconds %+v, want the battery icon off", f.seconds)
	}
	// The tooltip carries the battery also while the icon is off.
	b.setLevels(levels(battery.Level{Percent: 95}, true))
	if f.lastTip() != "Commander: Profile 3 · G703 95%" {
		t.Fatalf("tip %q", f.lastTip())
	}
	if len(f.seconds) != 1 {
		t.Fatalf("the battery icon was given again while off: %+v", f.seconds)
	}
	b.setState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "SC"}}, true)
	if f.lastTip() != "Commander: SC · G703 95%" {
		t.Fatalf("tip %q", f.lastTip())
	}
}

func TestBatteryTrayIcon(t *testing.T) {
	b, f := newTestBatteryTray("g703")
	b.attach(f)
	want := []second{{true, "-1/false", "G703 battery: unknown"}}
	if !reflect.DeepEqual(f.seconds, want) {
		t.Fatalf("seconds %+v, want %+v", f.seconds, want)
	}
	b.setLevels(levels(battery.Level{Percent: 95}, true))
	want = append(want, second{true, "95/false", "G703 battery: 95%"})
	// The same level again changes nothing.
	b.setLevels(levels(battery.Level{Percent: 95}, true))
	b.setLevels(levels(battery.Level{Percent: 95, Charging: true}, true))
	want = append(want, second{true, "95/true", "G703 battery: 95%, charging"})
	if f.lastTip() != "Commander: Profile 1 · G703 95%, charging" {
		t.Fatalf("tip %q", f.lastTip())
	}
	b.setLevels(levels(battery.Unknown, true))
	want = append(want, second{true, "-1/false", "G703 battery: unknown"})
	if f.lastTip() != "Commander: Profile 1" {
		t.Fatalf("tip %q, want no battery while not known", f.lastTip())
	}
	b.setChoice("")
	want = append(want, second{})
	b.setChoice("g703")
	want = append(want, second{true, "-1/false", "G703 battery: unknown"})
	// An id that is not a device is off.
	b.setChoice("m2")
	want = append(want, second{})
	if !reflect.DeepEqual(f.seconds, want) {
		t.Fatalf("seconds\n%+v\nwant\n%+v", f.seconds, want)
	}
}

// Explorer restarting is the tray's to handle; a new attach gives the
// icon again.
func TestBatteryTrayAttachGivesAgain(t *testing.T) {
	b, f := newTestBatteryTray("g703")
	b.attach(f)
	b.attach(f)
	if len(f.seconds) != 2 {
		t.Fatalf("seconds %+v", f.seconds)
	}
}

func TestBatteryTrayDrawFails(t *testing.T) {
	b, f := newTestBatteryTray("g703")
	b.draw = func(int, bool) ([]byte, error) { return nil, errors.New("no") }
	b.attach(f)
	if len(f.seconds) != 0 {
		t.Fatalf("seconds %+v after a failed drawing", f.seconds)
	}
}

// The setting offers a device once its battery was read, and the one
// chosen.
func TestBatteryTrayDevices(t *testing.T) {
	b, _ := newTestBatteryTray("")
	if d := b.devices(); d == nil || len(d) != 0 {
		t.Fatalf("devices %+v, want an empty list", d)
	}
	b.setLevels(levels(battery.Unknown, true))
	want := []control.BatteryDevice{{ID: "g703", Name: "G703"}}
	if d := b.devices(); !reflect.DeepEqual(d, want) {
		t.Fatalf("devices %+v", d)
	}
	b, _ = newTestBatteryTray("g703")
	if d := b.devices(); !reflect.DeepEqual(d, want) {
		t.Fatalf("devices with the G703 chosen %+v", d)
	}
}

// The real drawing makes an ICO file for every battery state.
func TestBatteryTrayDraws(t *testing.T) {
	b := newBatteryTray(nil, "", false, supervisor.State{}, nil, nil)
	for _, l := range []battery.Level{{Percent: 95}, {Percent: 10, Charging: true}, battery.Unknown} {
		ico, err := b.draw(l.Percent, l.Charging)
		if err != nil || len(ico) < 6 || ico[2] != 1 {
			t.Fatalf("draw %+v: %d bytes, %v", l, len(ico), err)
		}
	}
}

// Without an icon of its own Commander's icon turns into the battery: the
// second icon stays away, and the choice changes both at once.
func TestBatteryTrayInCommandersIcon(t *testing.T) {
	b, f := newTestBatteryTray("g703")
	b.own = false
	b.attach(f)
	b.setLevels(levels(battery.Level{Percent: 95}, true))
	// The same level again changes nothing.
	b.setLevels(levels(battery.Level{Percent: 95}, true))
	if want := []string{"-1/false", "95/false"}; !reflect.DeepEqual(f.mains, want) {
		t.Fatalf("mains %q, want %q", f.mains, want)
	}
	for _, s := range f.seconds {
		if s.on {
			t.Fatalf("a second icon while the battery is in Commander's icon: %+v", f.seconds)
		}
	}
	if f.lastTip() != "Commander: Profile 1 · G703 95%" {
		t.Fatalf("tip %q", f.lastTip())
	}
	b.setOwn(true)
	if last := f.seconds[len(f.seconds)-1]; !last.on || last.ico != "95/false" || f.mains[len(f.mains)-1] != "" {
		t.Fatalf("an icon of its own: second %+v, mains %q", last, f.mains)
	}
	b.setOwn(false)
	if last := f.seconds[len(f.seconds)-1]; last.on || f.mains[len(f.mains)-1] != "95/false" {
		t.Fatalf("back in Commander's icon: second %+v, mains %q", last, f.mains)
	}
	// Off gives the helmet back.
	b.setChoice("")
	if f.mains[len(f.mains)-1] != "" {
		t.Fatalf("mains %q, want the helmet back when off", f.mains)
	}
}
