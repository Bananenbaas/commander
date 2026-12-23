// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// batteryFake is the setting "Battery in the notification area" as
// Commander keeps it, and the devices it offers.
type batteryFake struct {
	chosen  string
	offered []BatteryDevice
	saves   []string
}

func (b *batteryFake) wire(d *Deps) {
	d.BatteryTray = func() (string, error) { return b.chosen, nil }
	d.SetBatteryTray = func(id string) error { b.chosen = id; b.saves = append(b.saves, id); return nil }
	d.BatteryDevices = func() []BatteryDevice { return b.offered }
}

// devicesOf reads batteryDevices of a settings answer.
func devicesOf(t *testing.T, m map[string]any) []BatteryDevice {
	t.Helper()
	raw, err := json.Marshal(m["batteryDevices"])
	if err != nil {
		t.Fatal(err)
	}
	var out []BatteryDevice
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("batteryDevices %s: %v", raw, err)
	}
	if out == nil {
		t.Fatalf("batteryDevices is %s, want a list", raw)
	}
	return out
}

// Without the setting the answer says Off and offers nothing.
func TestSettingsWithoutBatteryTray(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	m := call(t, s, "settings", "")
	if m["batteryTray"] != "" || len(devicesOf(t, m)) != 0 {
		t.Fatalf("settings %v", m)
	}
	if _, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"batteryTray":"g703"}`)); err == nil {
		t.Fatal("a device saved without the setting")
	}
	call(t, s, "saveSettings", `{"batteryTray":""}`)
}

// The setting round trip: a device offered is saved and read back, Off
// takes it away again.
func TestSaveBatteryTray(t *testing.T) {
	b := &batteryFake{offered: []BatteryDevice{{ID: "g703", Name: "G703"}}}
	d := (&fake{}).deps(writeFolder(t))
	b.wire(&d)
	s := newService(t, d)
	m := call(t, s, "settings", "")
	if m["batteryTray"] != "" {
		t.Fatalf("batteryTray %v, want Off", m["batteryTray"])
	}
	if got := devicesOf(t, m); !reflect.DeepEqual(got, b.offered) {
		t.Fatalf("devices %+v", got)
	}
	m = call(t, s, "saveSettings", `{"batteryTray":"g703"}`)
	if m["batteryTray"] != "g703" || b.chosen != "g703" {
		t.Fatalf("after the save: %v, chosen %q", m["batteryTray"], b.chosen)
	}
	if m = call(t, s, "settings", ""); m["batteryTray"] != "g703" {
		t.Fatalf("read back %v", m["batteryTray"])
	}
	m = call(t, s, "saveSettings", `{"batteryTray":""}`)
	if m["batteryTray"] != "" || b.chosen != "" {
		t.Fatalf("Off: %v, chosen %q", m["batteryTray"], b.chosen)
	}
	if !reflect.DeepEqual(b.saves, []string{"g703", ""}) {
		t.Fatalf("saves %q", b.saves)
	}
	// Other settings leave it alone.
	call(t, s, "saveSettings", `{"theme":"dark"}`)
	if len(b.saves) != 2 {
		t.Fatalf("saving the theme saved the battery: %q", b.saves)
	}
}

// A device that is not offered is refused before anything is saved.
func TestSaveBatteryTrayRefusesUnknown(t *testing.T) {
	f := &fake{theme: "light"}
	b := &batteryFake{offered: []BatteryDevice{{ID: "g703", Name: "G703"}}}
	d := f.deps(writeFolder(t))
	b.wire(&d)
	s := newService(t, d)
	_, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"theme":"dark","batteryTray":"m2"}`))
	if err == nil || !strings.HasPrefix(err.Error(), "saveSettings: ") {
		t.Fatalf("err %v", err)
	}
	if f.theme != "light" || len(f.sets) != 0 || len(b.saves) != 0 {
		t.Fatalf("something was saved: theme %q, sets %v, battery %q", f.theme, f.sets, b.saves)
	}
}

// The G703 is offered once the window knows it, also before Commander
// read its battery, and only once.
func TestBatteryDevicesKnowTheMouse(t *testing.T) {
	fm := mousetest.Measured(t, mouseTestdata)
	o := mousetest.Owner(t, fm)
	d := (&fake{}).deps(writeFolder(t))
	o.Dir = d.Dir
	d.Mouse = o
	b := &batteryFake{}
	b.wire(&d)
	s := newService(t, d)
	if got := devicesOf(t, call(t, s, "settings", "")); len(got) != 0 {
		t.Fatalf("devices before the G703 is known: %+v", got)
	}
	if err := os.MkdirAll(filepath.Join(d.Dir, "devices", "g703"), 0o700); err != nil {
		t.Fatal(err)
	}
	want := []BatteryDevice{{ID: "g703", Name: "G703"}}
	if got := devicesOf(t, call(t, s, "settings", "")); !reflect.DeepEqual(got, want) {
		t.Fatalf("devices %+v, want %+v", got, want)
	}
	b.offered = want
	if got := devicesOf(t, call(t, s, "settings", "")); !reflect.DeepEqual(got, want) {
		t.Fatalf("devices %+v, want the G703 once", got)
	}
	call(t, s, "saveSettings", `{"batteryTray":"g703"}`)
	if b.chosen != "g703" {
		t.Fatalf("chosen %q", b.chosen)
	}
}

// TestBatteryDevicesTakeTheGivenName: the battery choice names a device as
// the sidebar does, the product's name byte for byte until the user gives
// one, and follows a rename at once, without a new Service. A device the
// registry does not know keeps the name it came with.
func TestBatteryDevicesTakeTheGivenName(t *testing.T) {
	dir := writeFolder(t)
	if err := os.MkdirAll(filepath.Join(dir, "devices", "g703"), 0o700); err != nil {
		t.Fatal(err)
	}
	s, reg := mouseModuleService(t, dir, false)
	b := &batteryFake{offered: []BatteryDevice{{ID: "g703", Name: "G703"}, {ID: "m2", Name: "M2"}}}
	b.wire(&s.d)
	for _, name := range []string{"", "My board", "keys", "Flight stick side keyboard no. 2", ""} {
		if err := reg.Rename("g703", name); err != nil {
			t.Fatal(err)
		}
		want := name
		if want == "" {
			want = "G703"
		}
		got := devicesOf(t, call(t, s, "settings", ""))
		if !reflect.DeepEqual(got, []BatteryDevice{{ID: "g703", Name: want}, {ID: "m2", Name: "M2"}}) {
			t.Fatalf("named %q: devices %+v", name, got)
		}
		if raw, _ := json.Marshal(got[0]); name == "" && string(raw) != `{"id":"g703","name":"G703"}` {
			t.Fatalf("with the product's name: %s", raw)
		}
	}
	if b.offered[0].Name != "G703" {
		t.Fatalf("the list Commander supplied was changed: %+v", b.offered)
	}
}

// "Show it as": Commander's icon until an icon of its own is saved, read
// back in the settings; without the setting a save is refused.
func TestSaveBatteryOwnIcon(t *testing.T) {
	d := (&fake{}).deps(writeFolder(t))
	s := newService(t, d)
	if m := call(t, s, "settings", ""); m["batteryOwnIcon"] != false {
		t.Fatalf("batteryOwnIcon %v without the setting", m["batteryOwnIcon"])
	}
	if _, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"batteryOwnIcon":true}`)); err == nil {
		t.Fatal("saved without the setting")
	}
	own, saves := false, 0
	d.BatteryOwnIcon = func() (bool, error) { return own, nil }
	d.SetBatteryOwnIcon = func(o bool) error { own = o; saves++; return nil }
	s = newService(t, d)
	if m := call(t, s, "settings", ""); m["batteryOwnIcon"] != false {
		t.Fatalf("batteryOwnIcon %v, want Commander's icon first", m["batteryOwnIcon"])
	}
	if m := call(t, s, "saveSettings", `{"batteryOwnIcon":true}`); m["batteryOwnIcon"] != true || !own {
		t.Fatalf("after the save: %v, own %v", m["batteryOwnIcon"], own)
	}
	if m := call(t, s, "saveSettings", `{"batteryOwnIcon":false}`); m["batteryOwnIcon"] != false || own {
		t.Fatalf("back: %v, own %v", m["batteryOwnIcon"], own)
	}
	// Other settings leave it alone.
	call(t, s, "saveSettings", `{"theme":"dark"}`)
	if saves != 2 {
		t.Fatalf("%d saves, want 2", saves)
	}
}
