// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/module"
	padmodule "github.com/Bananenbaas/commander/screen/internal/modules/displaypad"
)

// moduleService is a Service with a DisplayPad loop whose module is on or
// off in its registry; the registry is never started, so nothing opens.
func moduleService(t *testing.T, dir string, off bool) (*Service, *module.Registry, *atomic.Int32) {
	t.Helper()
	set := module.Settings{}
	if off {
		set.Off = []string{"displaypad"}
	}
	reg, err := module.NewRegistry([]module.Module{padmodule.Module{}}, set, nil)
	if err != nil {
		t.Fatal(err)
	}
	var reloads atomic.Int32
	d := (&fake{}).deps(dir)
	d.PadReload = func() { reloads.Add(1) }
	d.Modules = reg
	return newService(t, d), reg, &reloads
}

// TestPadEntryLine: the DisplayPad's entry carries its line and color,
// the sidebar's words for a device module.
func TestPadEntryLine(t *testing.T) {
	s, _, _ := moduleService(t, writeFolder(t), false)
	e := padEntryOf(call(t, s, "state", ""))
	if e["status"] != "not connected" || e["tone"] != "warm" || e["name"] != "DisplayPad" {
		t.Fatalf("not connected: %v", e)
	}
	s.SetModuleState("displaypad", displaypad.Status{Connected: true})
	e = padEntryOf(call(t, s, "state", ""))
	if e["status"] != "connected" || e["tone"] != "ok" || e["connected"] != true {
		t.Fatalf("connected: %v", e)
	}
	// Only the DisplayPad's status is taken, and only from its module.
	s.SetModuleState("g703", displaypad.Status{})
	s.SetModuleState("displaypad", "connected")
	if e = padEntryOf(call(t, s, "state", "")); e["connected"] != true {
		t.Fatalf("a report that is not the DisplayPad's changed it: %v", e)
	}
}

// TestStateListsTheModules: every module built in, on or off, with the
// name of its device, its product and its lead line.
func TestStateListsTheModules(t *testing.T) {
	s, reg, _ := moduleService(t, writeFolder(t), true)
	if err := reg.Rename("displaypad", "Stream pad"); err != nil {
		t.Fatal(err)
	}
	got := asJSON(t, s.state(running)).(map[string]any)["modules"]
	want := []any{map[string]any{
		"id": "displaypad", "name": "Stream pad", "product": "DisplayPad",
		"lead": "Mountain DisplayPad · 12 buttons with a screen each", "on": false, "renamed": true, "buttons": true,
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("modules %v", got)
	}
	if _, ok := asJSON(t, newService(t, (&fake{}).deps(writeFolder(t))).state(running)).(map[string]any)["modules"]; ok {
		t.Fatal("a Commander without modules lists modules")
	}
}

// TestRenamedPadInTheSidebar: the name given shows in the sidebar's entry.
func TestRenamedPadInTheSidebar(t *testing.T) {
	s, reg, _ := moduleService(t, writeFolder(t), false)
	if err := reg.Rename("displaypad", "Stream pad"); err != nil {
		t.Fatal(err)
	}
	if e := padEntryOf(call(t, s, "state", "")); e["name"] != "Stream pad" || e["renamed"] != true {
		t.Fatalf("entry %v", e)
	}
}

// TestPadModuleOffIsNoDisplayPad: with its module off, the window gets
// what it gets from a Commander without a DisplayPad, apart from the list
// of modules: no entry, no state, no game profile row, no target, and its
// calls are refused.
func TestPadModuleOffIsNoDisplayPad(t *testing.T) {
	steps := func(s *Service, dir string) []goldenStep {
		g := &goldenRun{t: t, s: s, dir: dir}
		g.state("state", running)
		g.call("deviceProfile", `{"device":"displaypad","profile":"desktop"}`)
		g.call("saveDeviceProfile", `{"device":"displaypad","profile":"desktop","version":"","buttons":[]}`)
		g.call("saveDisplayPad", `{"brightness":40,"lockPicture":""}`)
		g.call("gameProfile", `{"id":"profiles/sc.toml"}`)
		g.call("gameProfile", `{"id":""}`)
		g.call("placeButton", `{"mode":"copy","device":"kb7","profile":0,"page":1,"position":0,"source":[{"page":1,"position":0,"title":"A","steps":[]}],"to":{"device":"displaypad","profile":"desktop"}}`)
		g.call("saveDeviceProfiles", `{"sides":[{"device":"displaypad","profile":"desktop","version":"","buttons":[]}]}`)
		return g.steps
	}
	dir := writeFolder(t)
	off, _, reloads := moduleService(t, dir, true)
	got := steps(off, dir)
	want := steps(newService(t, (&fake{}).deps(dir)), dir)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("off:\n%v\nwithout a DisplayPad:\n%v", got, want)
	}
	if reloads.Load() != 0 {
		t.Fatalf("%d reloads of a DisplayPad whose module is off", reloads.Load())
	}

	// Switched on, the same calls reach it.
	on, _, _ := moduleService(t, dir, false)
	if steps(on, dir)[1].Error != "" {
		t.Fatal("deviceProfile refused with the module on")
	}
}

// The approved texts of a switch that could not be saved, per cause: the
// settings file could not be saved, could not be read, and a cause
// Commander cannot name, which keeps the text it always had.
func TestSwitchFailedTexts(t *testing.T) {
	notSaved := &appdata.SettingsError{Err: os.ErrPermission}
	notRead := &appdata.SettingsError{Read: true, Err: errors.New("reading settings.toml: bad")}
	other := os.ErrPermission
	g703 := module.DeviceName{Name: "G703"}
	board := module.DeviceName{Name: "My board", Given: true}
	for _, c := range []struct {
		on   bool
		n    module.DeviceName
		err  error
		want string
	}{
		{false, g703, notSaved, "Could not switch off the G703. Commander can't save its settings."},
		{true, g703, notSaved, "Could not switch on the G703. Commander can't save its settings."},
		{false, g703, notRead, "Could not switch off the G703. Commander can't read its settings."},
		{true, g703, notRead, "Could not switch on the G703. Commander can't read its settings."},
		{false, g703, other, "Could not switch off the G703. The reason is in the log."},
		{true, g703, other, "Could not switch on the G703. The reason is in the log."},
		{false, board, notSaved, "Could not switch off My board. Commander can't save its settings."},
		{true, board, notRead, "Could not switch on My board. Commander can't read its settings."},
		{true, board, other, "Could not switch on My board. The reason is in the log."},
		// Wrapped on its way up, the cause is still found.
		{false, board, fmt.Errorf("saving: %w", notRead), "Could not switch off My board. Commander can't read its settings."},
	} {
		if got := switchFailedText(c.on, c.n, c.err); got != c.want {
			t.Errorf("%v %q %v: %q, want %q", c.on, c.n.Name, c.err, got, c.want)
		}
	}
}

func TestSetDevice(t *testing.T) {
	s, reg, _ := moduleService(t, writeFolder(t), false)
	m := call(t, s, "setDevice", `{"id":"displaypad","on":false}`)
	if m["ok"] != true || reg.On("displaypad") || m["modules"].([]any)[0].(map[string]any)["on"] != false {
		t.Fatalf("off: %v", m)
	}
	waitState(t, s, `"modules":[{"id":"displaypad","name":"DisplayPad","product":"DisplayPad"`)
	if padEntryOf(call(t, s, "state", "")) != nil {
		t.Fatal("the sidebar lists a DisplayPad switched off")
	}
	if m = call(t, s, "setDevice", `{"id":"displaypad","on":true}`); m["ok"] != true || !reg.On("displaypad") {
		t.Fatalf("on: %v", m)
	}
	if padEntryOf(call(t, s, "state", "")) == nil {
		t.Fatal("the sidebar does not list a DisplayPad switched on")
	}
	for _, bad := range []string{`{"id":"nope","on":true}`, `{"id":"displaypad"}`, `[]`} {
		if _, err := s.Handle(t.Context(), "setDevice", []byte(bad)); err == nil {
			t.Errorf("setDevice %s answered", bad)
		}
	}
	if _, err := newService(t, (&fake{}).deps(writeFolder(t))).Handle(t.Context(), "setDevice", []byte(`{"id":"displaypad","on":false}`)); err == nil {
		t.Error("setDevice answered without modules")
	}
}

func TestSetDeviceNotSaved(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{os.ErrPermission, "Could not switch off the DisplayPad. The reason is in the log."},
		{&appdata.SettingsError{Err: os.ErrPermission}, "Could not switch off the DisplayPad. Commander can't save its settings."},
		{&appdata.SettingsError{Read: true, Err: os.ErrPermission}, "Could not switch off the DisplayPad. Commander can't read its settings."},
	} {
		reg, err := module.NewRegistry([]module.Module{padmodule.Module{}}, module.Settings{}, func(module.Settings) error { return c.err })
		if err != nil {
			t.Fatal(err)
		}
		d := (&fake{}).deps(writeFolder(t))
		d.PadReload, d.Modules = func() {}, reg
		s := newService(t, d)
		m := call(t, s, "setDevice", `{"id":"displaypad","on":false}`)
		if m["ok"] != false || m["error"] != c.want || !reg.On("displaypad") {
			t.Fatalf("answer %v, want %q", m, c.want)
		}
	}
}

func TestRenameDevice(t *testing.T) {
	s, reg, _ := moduleService(t, writeFolder(t), false)
	m := call(t, s, "renameDevice", `{"id":"displaypad","name":" Stream pad "}`)
	mods := m["modules"].([]any)
	if m["ok"] != true || reg.Name("displaypad") != "Stream pad" || mods[0].(map[string]any)["renamed"] != true {
		t.Fatalf("rename: %v", m)
	}
	waitState(t, s, `"name":"Stream pad"`)
	if e := padEntryOf(call(t, s, "state", "")); e["name"] != "Stream pad" {
		t.Fatalf("entry %v", e)
	}
	// Use the product name.
	if m = call(t, s, "renameDevice", `{"id":"displaypad","name":""}`); m["ok"] != true || reg.Renamed("displaypad") {
		t.Fatalf("back to the product name: %v", m)
	}
	for _, bad := range []string{`{"id":"nope","name":"x"}`, `{"id":"displaypad"}`, `{"id":"displaypad","name":"` + strings.Repeat("x", 33) + `"}`} {
		if _, err := s.Handle(t.Context(), "renameDevice", []byte(bad)); err == nil {
			t.Errorf("renameDevice %s answered", bad)
		}
	}
	if reg.Renamed("displaypad") {
		t.Fatal("a refused name was taken")
	}

	// A name that cannot be saved: the raw error stays in the log, and the
	// answer names the cause where Commander knows it. The window puts
	// "Could not save." in front.
	for _, c := range []struct {
		err  error
		want string
	}{
		{os.ErrPermission, "renameDevice: The reason is in the log."},
		{&appdata.SettingsError{Err: os.ErrPermission}, "renameDevice: Commander can't save its settings."},
		{&appdata.SettingsError{Read: true, Err: os.ErrPermission}, "renameDevice: Commander can't read its settings."},
	} {
		failing, err := module.NewRegistry([]module.Module{padmodule.Module{}}, module.Settings{}, func(module.Settings) error { return c.err })
		if err != nil {
			t.Fatal(err)
		}
		d := (&fake{}).deps(writeFolder(t))
		d.PadReload, d.Modules = func() {}, failing
		_, err = newService(t, d).Handle(t.Context(), "renameDevice", []byte(`{"id":"displaypad","name":"x"}`))
		if err == nil || err.Error() != c.want {
			t.Fatalf("not saved: %v, want %q", err, c.want)
		}
	}
}

// TestGameSaveKeepsThePadFiles: a game profile saved while the
// DisplayPad's module is off leaves devices/displaypad/ as it is.
func TestGameSaveKeepsThePadFiles(t *testing.T) {
	dir := writeFolder(t)
	padDir := filepath.Join(dir, "devices", "displaypad", "profiles")
	if err := os.MkdirAll(padDir, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(padDir, "sc.toml")
	body := []byte("# kept as it is\n[[button]]\nposition = 3\ntitle = \"Gear\"\naction = [\"N\"]\n")
	if err := os.WriteFile(file, body, 0o600); err != nil {
		t.Fatal(err)
	}
	s, _, _ := moduleService(t, dir, true)
	m := call(t, s, "saveGameProfile", argsOf(t, map[string]any{
		"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml"),
		"name": "Star Citizen 2", "program": "StarCitizen.exe", "kb7": 2,
	}))
	if m["ok"] != true {
		t.Fatalf("save: %v", m)
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != string(body) {
		t.Fatalf("devices/displaypad/profiles/sc.toml after the save: %q, %v", got, err)
	}
}
