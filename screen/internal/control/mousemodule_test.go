// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/module"
	padmodule "github.com/Bananenbaas/commander/screen/internal/modules/displaypad"
	mousemodule "github.com/Bananenbaas/commander/screen/internal/modules/logitech"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

// mouseOpens counts how often the fake G703 of runningModules was opened.
var mouseOpens atomic.Int32

// runningModules is a registry that runs with the G703's module over the
// fake mouse fm and the DisplayPad's module without a DisplayPad, as
// Commander has them; the modules in off are switched off. The G703's
// owner keeps its files in dir.
func runningModules(t *testing.T, dir string, fm *hidpp.FakeMouse, off ...string) *module.Registry {
	t.Helper()
	reg, err := module.NewRegistry([]module.Module{
		mousemodule.Module{Open: func() (*hidpp.Device, error) {
			mouseOpens.Add(1)
			return fm.Device(), nil
		}},
		padmodule.Module{Open: func() (displaypad.Transport, error) { return nil, displaypad.ErrNotFound }},
	}, module.Settings{Off: off}, nil)
	if err != nil {
		t.Fatal(err)
	}
	reg.Start(context.Background(), func(module.Info) module.Host {
		return module.Host{
			Dir: dir, Version: "test", Logf: func(string, ...any) {},
			Running:  func([]string) (map[string]bool, error) { return map[string]bool{}, nil },
			NewSteps: func() *run.Steps { return run.StartSteps(&action.Executor{Sleep: time.Sleep}, func(string, ...any) {}) },
		}
	})
	t.Cleanup(func() { reg.Stop(5 * time.Second) })
	return reg
}

// mouseModuleService is a Service whose G703 is a device module, on or
// off.
func mouseModuleService(t *testing.T, dir string, off bool) (*Service, *module.Registry) {
	t.Helper()
	var list []string
	if off {
		list = []string{"g703"}
	}
	d := (&fake{}).deps(dir)
	d.Modules = runningModules(t, dir, mousetest.Measured(t, mouseTestdata), list...)
	d.PadReload = func() {}
	return newService(t, d), d.Modules
}

func mouseEntryOf(m map[string]any) map[string]any {
	for _, d := range m["devices"].([]any) {
		if e := d.(map[string]any); e["id"] == "g703" {
			return e
		}
	}
	return nil
}

// TestMouseModuleOffIsNoMouse: with its module off, the window gets what it
// gets from a Commander without a G703, apart from the list of modules: no
// entry, its calls answered as not available, not in the battery choice.
// Nothing opens the mouse.
func TestMouseModuleOffIsNoMouse(t *testing.T) {
	steps := func(s *Service, dir string) []goldenStep {
		g := &goldenRun{t: t, s: s, dir: dir}
		g.state("state", running)
		g.call("state", "")
		g.call("mouse", "")
		g.call("mouse", `{"device":"g703"}`)
		g.call("saveMouse", `{"device":"g703","profile":{"sector":1,"base":""}}`)
		g.call("restoreMouseDefaults", `{"device":"g703"}`)
		g.call("settings", "")
		g.call("saveSettings", `{"batteryTray":"g703"}`)
		g.call("gameProfile", `{"id":"profiles/sc.toml"}`)
		return g.steps
	}
	dir := writeFolder(t)
	// The G703 was used here before: its folder is there.
	if err := os.MkdirAll(filepath.Join(dir, "devices", "g703"), 0o700); err != nil {
		t.Fatal(err)
	}
	wire := func(d *Deps) {
		(&batteryFake{chosen: "g703"}).wire(d)
		d.PadReload = func() {}
	}
	before := mouseOpens.Load()
	d := (&fake{}).deps(dir)
	d.Modules = runningModules(t, dir, mousetest.Measured(t, mouseTestdata), "g703")
	wire(&d)
	got := steps(newService(t, d), dir)
	if n := mouseOpens.Load() - before; n != 0 {
		t.Fatalf("the G703 was opened %d times while its module is off", n)
	}
	// A Commander without a G703, with the DisplayPad's module as it is.
	without := (&fake{}).deps(dir)
	reg, err := module.NewRegistry([]module.Module{padmodule.Module{}}, module.Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	without.Modules = reg
	wire(&without)
	want := steps(newService(t, without), dir)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("off:\n%v\nwithout a G703:\n%v", got, want)
	}
	// The battery icon's device is not offered and counts as Off.
	set := got[6].Answer.(map[string]any)
	if set["batteryTray"] != "" || len(set["batteryDevices"].([]any)) != 0 || got[7].Error == "" {
		t.Fatalf("settings %v, saving it: %+v", set, got[7])
	}

	// Switched on, the same calls reach the mouse and it is offered.
	on, _ := mouseModuleService(t, dir, false)
	(&batteryFake{chosen: "g703"}).wire(&on.d)
	onSteps := steps(on, dir)
	if m := onSteps[2].Answer.(map[string]any); m["found"] != true {
		t.Fatalf("mouse with the module on: %v", m)
	}
	if set := onSteps[6].Answer.(map[string]any); set["batteryTray"] != "g703" || len(set["batteryDevices"].([]any)) != 1 {
		t.Fatalf("settings with the module on: %v", set)
	}
}

// TestMouseModuleEntry: the G703's entry sits between the KB7 and the
// DisplayPad and carries the sidebar's words for a device module and the
// name given to it; the state lists its module with its lead line.
func TestMouseModuleEntry(t *testing.T) {
	dir := writeFolder(t)
	if err := os.MkdirAll(filepath.Join(dir, "devices", "g703"), 0o700); err != nil {
		t.Fatal(err)
	}
	s, reg := mouseModuleService(t, dir, false)
	st := asJSON(t, s.state(running)).(map[string]any)
	var ids []string
	for _, d := range st["devices"].([]any) {
		ids = append(ids, d.(map[string]any)["id"].(string))
	}
	if !reflect.DeepEqual(ids, []string{"kb7", "g703", "displaypad"}) {
		t.Fatalf("devices %v", ids)
	}
	want := map[string]any{"id": "g703", "name": "G703", "known": true, "connected": false, "status": "not connected", "tone": "warm"}
	if e := mouseEntryOf(st); !reflect.DeepEqual(e, want) {
		t.Fatalf("entry %v", e)
	}
	if m := st["modules"].([]any)[0]; !reflect.DeepEqual(m, map[string]any{
		"id": "g703", "name": "G703", "product": "G703", "lead": "Logitech G703 LIGHTSPEED · wireless mouse",
		"on": true, "renamed": false, "buttons": false,
	}) {
		t.Fatalf("module %v", m)
	}
	if m := call(t, s, "mouse", ""); m["found"] != true {
		t.Fatalf("mouse: %v", m)
	}
	if err := reg.Rename("g703", "Desk mouse"); err != nil {
		t.Fatal(err)
	}
	want["name"], want["renamed"], want["connected"], want["status"], want["tone"] = "Desk mouse", true, true, "connected", "ok"
	if e := mouseEntryOf(asJSON(t, s.state(running)).(map[string]any)); !reflect.DeepEqual(e, want) {
		t.Fatalf("entry after a read and a rename %v", e)
	}
	// The battery choice shows the name the user gave.
	(&batteryFake{}).wire(&s.d)
	if got := devicesOf(t, call(t, s, "settings", "")); !reflect.DeepEqual(got, []BatteryDevice{{ID: "g703", Name: "Desk mouse"}}) {
		t.Fatalf("battery devices %+v", got)
	}
}

// TestSetDeviceMouse: switched off in Settings, the G703 leaves the sidebar
// and its calls are refused; switched on again it is back, not connected
// until a check finds it.
func TestSetDeviceMouse(t *testing.T) {
	s, reg := mouseModuleService(t, writeFolder(t), false)
	if m := call(t, s, "mouse", ""); m["found"] != true {
		t.Fatalf("mouse: %v", m)
	}
	if m := call(t, s, "setDevice", `{"id":"g703","on":false}`); m["ok"] != true || reg.On("g703") {
		t.Fatalf("off: %v", m)
	}
	if e := mouseEntryOf(asJSON(t, s.state(running)).(map[string]any)); e != nil {
		t.Fatalf("the sidebar lists a G703 switched off: %v", e)
	}
	before := mouseOpens.Load()
	if m := call(t, s, "mouse", ""); m["ok"] != false || m["found"] == true {
		t.Fatalf("mouse while off: %v", m)
	}
	if mouseOpens.Load() != before {
		t.Fatal("the mouse call opened a G703 switched off")
	}
	if m := call(t, s, "setDevice", `{"id":"g703","on":true}`); m["ok"] != true || !reg.On("g703") {
		t.Fatalf("on: %v", m)
	}
	e := mouseEntryOf(asJSON(t, s.state(running)).(map[string]any))
	if e == nil || e["known"] != true || e["connected"] != false {
		t.Fatalf("entry after switching on: %v", e)
	}
}

// TestServiceOfAModuleSwitchedOff: the Windows service of a device whose
// module is off is neither read nor switched.
func TestServiceOfAModuleSwitchedOff(t *testing.T) {
	var asked atomic.Int32
	for _, off := range []bool{true, false} {
		asked.Store(0)
		s, _ := mouseModuleService(t, writeFolder(t), off)
		s.d.ServiceState = func(string) (winsvc.State, error) { asked.Add(1); return winsvc.State{}, nil }
		s.d.SwitchService = func(string, bool) error { asked.Add(1); return nil }
		a := call(t, s, "service", `{"device":"g703"}`)
		b := call(t, s, "switchService", `{"device":"g703","on":true}`)
		if off && (a["ok"] != false || b["ok"] != false || asked.Load() != 0) {
			t.Fatalf("off: service %v, switchService %v, asked %d times", a, b, asked.Load())
		}
		if !off && (a["ok"] != true || b["ok"] != true) {
			t.Fatalf("on: service %v, switchService %v", a, b)
		}
	}
}

// TestPadServiceOfAModuleSwitchedOff: the DisplayPad's Windows service is
// neither read nor switched while its module is off, as the G703's.
func TestPadServiceOfAModuleSwitchedOff(t *testing.T) {
	for _, off := range []bool{true, false} {
		var asked atomic.Int32
		dir := writeFolder(t)
		var list []string
		if off {
			list = []string{"displaypad"}
		}
		d := (&fake{}).deps(dir)
		d.Modules = runningModules(t, dir, mousetest.Measured(t, mouseTestdata), list...)
		d.PadReload = func() {}
		s := newService(t, d)
		s.d.ServiceState = func(string) (winsvc.State, error) { asked.Add(1); return winsvc.State{}, nil }
		s.d.SwitchService = func(string, bool) error { asked.Add(1); return nil }
		a := call(t, s, "service", `{"device":"displaypad"}`)
		b := call(t, s, "switchService", `{"device":"displaypad","on":true}`)
		if off && (a["ok"] != false || b["ok"] != false || asked.Load() != 0) {
			t.Fatalf("off: service %v, switchService %v, asked %d times", a, b, asked.Load())
		}
		if !off && (a["ok"] != true || b["ok"] != true) {
			t.Fatalf("on: service %v, switchService %v", a, b)
		}
	}
}

// TestSettingsFollowDevices: "Follow the profile of" offers the KB7 besides
// None.
func TestSettingsFollowDevices(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	got := call(t, s, "settings", "")["followDevices"]
	if want := []any{map[string]any{"id": "kb7", "name": "KB7"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("followDevices %v", got)
	}
}
