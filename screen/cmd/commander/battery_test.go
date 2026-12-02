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
	"github.com/Bananenbaas/commander/screen/internal/mouse"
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
		if got := tipWith(st, c.part); got != c.want {
			t.Errorf("tipWith(%q) = %q, want %q", c.part, got, c.want)
		}
	}
}

// A long status is cut so that the battery stays whole and the tooltip
// within 127 units.
func TestTipWithBatteryLongStatus(t *testing.T) {
	part := " · G703 95%, charging"
	long := strings.Repeat("the configuration cannot be loaded ", 10)
	got := tipWith(supervisor.State{Phase: supervisor.Failed, Run: none, Err: long}, part)
	if n := units(got); n != 127 {
		t.Errorf("tip of %d units, want 127: %q", n, got)
	}
	if !strings.HasPrefix(got, "Commander: Error: the configuration") || !strings.HasSuffix(got, "…"+part) {
		t.Errorf("tip %q: want the status cut with an ellipsis, then the battery", got)
	}
	// A status that fits with the battery is not cut.
	prefix := "Commander: Error: "
	exact := strings.Repeat("x", 127-units(prefix)-units(part))
	if got := tipWith(supervisor.State{Phase: supervisor.Failed, Run: none, Err: exact}, part); got != prefix+exact+part {
		t.Errorf("a tip of exactly 127 units was cut: %q", got)
	}
	// A part that leaves no room is cut with the rest.
	if got := tipWith(supervisor.State{Phase: supervisor.Starting, Run: none}, strings.Repeat("y", 200)); units(got) != 127 {
		t.Errorf("tip of %d units, want 127", units(got))
	}
}

func TestMouseBattery(t *testing.T) {
	cases := []struct {
		b       mouse.Battery
		err     error
		want    battery.Level
		wantErr error
	}{
		{mouse.Battery{Percent: 95}, nil, battery.Level{Percent: 95}, nil},
		{mouse.Battery{Percent: 75, Charging: true}, nil, battery.Level{Percent: 75, Charging: true}, nil},
		{mouse.Battery{Percent: -1}, mouse.ErrGHub, battery.Unknown, battery.ErrSkipped},
		{mouse.Battery{Percent: -1}, fmt.Errorf("%w: off", mouse.ErrNotFound), battery.Unknown, battery.ErrNotConnected},
	}
	for _, c := range cases {
		got, err := mouseBattery(func() (mouse.Battery, error) { return c.b, c.err })()
		if got != c.want || !errors.Is(err, c.wantErr) {
			t.Errorf("mouseBattery(%+v, %v) = %+v, %v; want %+v, %v", c.b, c.err, got, err, c.want, c.wantErr)
		}
	}
	other := errors.New("no answer")
	if got, err := mouseBattery(func() (mouse.Battery, error) { return mouse.Battery{Percent: 50}, other })(); got.Known() || !errors.Is(err, other) {
		t.Errorf("an error gave %+v, %v", got, err)
	}
	if d := batteryDevices(&mouse.Owner{}); len(d) != 1 || d[0].ID != mouse.ID || d[0].Name != "G703" || d[0].Read == nil {
		t.Errorf("devices %+v", d)
	}
}

// fakeTray records what batteryTray hands the tray.
type fakeTray struct {
	tips    []string
	seconds []second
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

func (f *fakeTray) lastTip() string { return f.tips[len(f.tips)-1] }

func newTestBatteryTray(choice string) (*batteryTray, *fakeTray) {
	devices := []battery.Device{{ID: "g703", Name: "G703"}}
	b := newBatteryTray(devices, choice, supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}}, func(string, ...any) {})
	b.draw = func(percent int, charging bool) ([]byte, error) {
		return []byte(fmt.Sprintf("%d/%v", percent, charging)), nil
	}
	f := &fakeTray{}
	return b, f
}

func levels(l battery.Level, seen bool) []battery.State {
	return []battery.State{{ID: "g703", Name: "G703", Level: l, Seen: seen}}
}

func TestBatteryTrayOff(t *testing.T) {
	b, f := newTestBatteryTray("")
	b.setState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 2}})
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
	b.setState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "SC"}})
	if f.lastTip() != "Commander: SC · G703 95%" {
		t.Fatalf("tip %q", f.lastTip())
	}
}

func TestBatteryTrayIcon(t *testing.T) {
	b, f := newTestBatteryTray("g703")
	b.attach(f)
	want := []second{{true, "-1/false", "G703 battery: not known"}}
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
	want = append(want, second{true, "-1/false", "G703 battery: not known"})
	if f.lastTip() != "Commander: Profile 1" {
		t.Fatalf("tip %q, want no battery while not known", f.lastTip())
	}
	b.setChoice("")
	want = append(want, second{})
	b.setChoice("g703")
	want = append(want, second{true, "-1/false", "G703 battery: not known"})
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
	b := newBatteryTray(nil, "", supervisor.State{}, nil)
	for _, l := range []battery.Level{{Percent: 95}, {Percent: 10, Charging: true}, battery.Unknown} {
		ico, err := b.draw(l.Percent, l.Charging)
		if err != nil || len(ico) < 6 || ico[2] != 1 {
			t.Fatalf("draw %+v: %d bytes, %v", l, len(ico), err)
		}
	}
}
