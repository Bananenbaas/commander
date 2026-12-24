// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/bridge"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

const profile0 = `
profile = 0

[light]
fps = 30

[[light.layer]]
effect = "wave"
colors = ["#0040FF", "#00C0FF"]
speed = 0.5
direction = "right"

[[button]]
page = 1
position = 0
title = "Browser"
action = ["A"]

[[button]]
page = 1
position = 1
title = "Two"
action = ["B"]
`

const gameSC = `
name = "Star Citizen"
program = "StarCitizen.exe"

[devices]
kb7 = 2
`

func writeFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "desk.toml"), []byte(profile0), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "profiles"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "profiles", "sc.toml"), []byte(gameSC), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// deskRel is the KB7 file of Desktop once the folder of writeFolder is
// rewritten into settings per game profile.
const deskRel = "devices/kb7/profiles/desktop.toml"

// rewrite makes the rewrite that the first save from the window makes: the
// buttons of profile 0 saved as they are.
func rewrite(t *testing.T, dir string) {
	t.Helper()
	_, data, err := store.LayoutFile(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	f, err := layout.DecodeFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveButtons(dir, 0, store.ButtonsVersion(f), f.Buttons); err != nil {
		t.Fatal(err)
	}
}

type fake struct {
	autostart, updates bool
	theme              string
	sets               []string
	checked, installed int
	opened             []string
	tag, url           string
	checkErr           error
	installErr         error

	// What DefaultsInfo answers, and how often each request for the
	// defaults was handed over.
	info    defaults.Info
	infoOK  bool
	infoErr error
	asked   requests
}

// requests counts the requests for the defaults handed to Commander.
type requests struct{ restoreDefaults, putProfilesBack, keepAsIs, saveAgain, factoryReset int }

func (f *fake) deps(dir string) Deps {
	return Deps{
		Version:      "1.2.3",
		Dir:          dir,
		Load:         layout.Load,
		Autostart:    func() (bool, error) { return f.autostart, nil },
		SetAutostart: func(on bool) error { f.autostart = on; f.sets = append(f.sets, "autostart"); return nil },
		CheckUpdates: func() (bool, error) { return f.updates, nil },
		SetCheckUpdates: func(on bool) error {
			f.updates = on
			f.sets = append(f.sets, "updates")
			return nil
		},
		Theme:    func() (string, error) { return f.theme, nil },
		SetTheme: func(s string) error { f.theme = s; f.sets = append(f.sets, "theme"); return nil },
		CheckNow: func(context.Context) error {
			f.checked++
			if f.checkErr != nil {
				return f.checkErr
			}
			f.tag, f.url = "v2.0.0", "https://example.invalid/r"
			return nil
		},
		Offered: func() (string, string, bool) {
			return f.tag, f.url, f.tag != ""
		},
		Install: func(context.Context) error { f.installed++; return f.installErr },
		Open:    func(p string) error { f.opened = append(f.opened, p); return nil },
		LogPath: "/logs/commander.log",

		DefaultsInfo:      func() (defaults.Info, bool, error) { return f.info, f.infoOK, f.infoErr },
		RestoreDefaults:   func() { f.asked.restoreDefaults++ },
		PutProfilesBack:   func() { f.asked.putProfilesBack++ },
		KeepAsIs:          func() { f.asked.keepAsIs++ },
		SaveDefaultsAgain: func() { f.asked.saveAgain++ },
		FactoryReset:      func() { f.asked.factoryReset++ },
	}
}

func call(t *testing.T, s *Service, name, args string) map[string]any {
	t.Helper()
	var raw json.RawMessage
	if args != "" {
		raw = json.RawMessage(args)
	}
	v, err := s.Handle(context.Background(), name, raw)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: %s: %v", name, b, err)
	}
	return m
}

var running = supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "SC"}}

func TestStateCall(t *testing.T) {
	dir := writeFolder(t)
	s := newService(t, (&fake{}).deps(dir))
	s.SetState(running)
	m := call(t, s, "state", "")
	if m["version"] != "1.2.3" || m["phase"] != "running" || m["status"] != "SC" || m["failed"] != false || m["error"] != "" {
		t.Errorf("head: %v", m)
	}
	if m["folder"] != dir || m["loadError"] != "" {
		t.Errorf("folder: %v", m)
	}
	kb := m["keyboard"].(map[string]any)
	if kb["connected"] != true || kb["waiting"] != "" || kb["profile"] != float64(1) || kb["name"] != "SC" {
		t.Errorf("keyboard: %v", kb)
	}
	ps := m["profiles"].([]any)
	if len(ps) != 1 {
		t.Fatalf("profiles: %v", ps)
	}
	p := ps[0].(map[string]any)
	// Named after its game profile, Desktop.
	if p["number"] != float64(0) || p["buttons"] != float64(2) || p["lit"] != true || p["file"] == "" || p["name"] != "Desktop" {
		t.Errorf("profile: %v", p)
	}
	gs := m["games"].([]any)
	if len(gs) != 1 {
		t.Fatalf("games: %v", gs)
	}
	g := gs[0].(map[string]any)
	if g["name"] != "Star Citizen" || g["program"] != "StarCitizen.exe" || g["kb7"] != float64(2) || g["file"] == "" {
		t.Errorf("game: %v", g)
	}
	d := m["desktop"].(map[string]any)
	if d["name"] != "Desktop" || d["kb7"] != float64(0) {
		t.Errorf("desktop: %v", d)
	}
	devs := m["devices"].([]any)
	if len(devs) != 1 || !reflect.DeepEqual(devs[0], map[string]any{"id": "kb7", "name": "KB7", "known": true, "connected": true}) {
		t.Errorf("devices: %v", devs)
	}
}

// mouseEntry is the G703's entry of the devices in state m, or nil.
func mouseEntry(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	for _, d := range m["devices"].([]any) {
		if e := d.(map[string]any); e["id"] == "g703" {
			return e
		}
	}
	return nil
}

func TestStateListsTheDevices(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}})
	devs := call(t, s, "state", "")["devices"].([]any)
	if len(devs) != 1 || !reflect.DeepEqual(devs[0], map[string]any{"id": "kb7", "name": "KB7", "known": true, "connected": false}) {
		t.Errorf("devices without a mouse: %v", devs)
	}

	s, fm, _ := mouseService(t)
	if err := os.RemoveAll(filepath.Join(s.d.Dir, "devices", "g703")); err != nil {
		t.Fatal(err)
	}
	got := s.state(running).Devices
	want := []deviceInfo{
		{ID: "kb7", Name: "KB7", Known: true, Connected: true},
		{ID: "g703", Name: "G703", Known: false, Connected: false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("devices with a mouse before any call: %+v", got)
	}
	if n := len(fm.Requests()); n != 0 {
		t.Errorf("the state sent %d requests to the mouse", n)
	}
}

func TestStateKnowsTheMouseFromItsFolder(t *testing.T) {
	s, _, _ := mouseService(t)
	if err := os.MkdirAll(filepath.Join(s.d.Dir, "devices", "g703"), 0o700); err != nil {
		t.Fatal(err)
	}
	e := asJSON(t, s.state(running)).(map[string]any)
	if got := mouseEntry(t, e); got["known"] != true || got["connected"] != false {
		t.Errorf("mouse entry %v, want known and not connected", got)
	}
}

func TestStateCallChecksTheMouse(t *testing.T) {
	s, fm, _ := mouseService(t)
	call(t, s, "state", "")
	waitState(t, s, `{"id":"g703","name":"G703","known":true,"connected":true}`)
	for _, r := range fm.Requests() {
		if !slices.Contains([]uint16{0x0000, hidpp.FeatureName, hidpp.FeatureOnboardProfiles}, r.Feature) || r.Feature == hidpp.FeatureOnboardProfiles && r.Function != 0 {
			t.Errorf("the check sent %+v, want the ping, the name and the description alone", r)
		}
	}
}

func TestStateEventsDoNotOpenTheMouse(t *testing.T) {
	s, fm, _ := mouseService(t)
	for i := 0; i < 3; i++ {
		s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: i, Name: "n" + strconv.Itoa(i)}})
	}
	waitState(t, s, `"name":"n2"`)
	if n := len(fm.Requests()); n != 0 {
		t.Errorf("state events sent %d requests to the mouse", n)
	}
}

func TestMouseCallUpdatesTheDevices(t *testing.T) {
	s, fm, _ := mouseService(t)
	call(t, s, "mouse", "")
	if e := mouseEntry(t, asJSON(t, s.state(running)).(map[string]any)); e["connected"] != true || e["known"] != true {
		t.Errorf("after a mouse call that found it: %v", e)
	}
	fm.Off = true
	call(t, s, "mouse", "")
	waitState(t, s, `{"id":"g703","name":"G703","known":true,"connected":false}`)
	if e := mouseEntry(t, call(t, s, "state", "")); e["connected"] != false || e["known"] != true {
		t.Errorf("after a mouse call that did not find it: %v", e)
	}
}

func TestStateNotConnectedWhileWaiting(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}})
	kb := call(t, s, "state", "")["keyboard"].(map[string]any)
	if kb["connected"] != false || kb["waiting"] != "keyboard" {
		t.Errorf("keyboard: %v", kb)
	}
}

func TestStateWithLoadError(t *testing.T) {
	// A folder with a KB7 layout: the KB7 is known, so its error shows.
	d := (&fake{}).deps(writeFolder(t))
	d.Load = func(string) (*layout.Config, error) { return nil, os.ErrNotExist }
	s := newService(t, d)
	s.SetState(supervisor.State{Phase: supervisor.Failed, Run: run.Status{Profile: -1}, Err: "boom"})
	m := call(t, s, "state", "")
	if m["loadError"] == "" || m["failed"] != true || m["error"] != "boom" {
		t.Errorf("m: %v", m)
	}
	if ps, ok := m["profiles"].([]any); !ok || len(ps) != 0 {
		t.Errorf("profiles: %v", m["profiles"])
	}
	if gs, ok := m["games"].([]any); !ok || len(gs) != 0 {
		t.Errorf("games: %v", m["games"])
	}
}

func TestStateEventOnSetState(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	s.SetState(running)
	select {
	case msg := <-s.Events():
		if msg.Event != "state" {
			t.Fatalf("event %q", msg.Event)
		}
		var ev map[string]any
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			t.Fatal(err)
		}
		a, _ := json.Marshal(ev)
		b, _ := json.Marshal(call(t, s, "state", ""))
		if string(a) != string(b) {
			t.Errorf("event %s != call %s", a, b)
		}
	case <-time.After(time.Second):
		t.Fatal("no event")
	}
}

func newService(t *testing.T, d Deps) *Service {
	t.Helper()
	s := New(d)
	t.Cleanup(s.Close)
	return s
}

// waitState reads events until a state event whose data contains want arrives.
func waitState(t *testing.T, s *Service, want string) bridge.Message {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case m := <-s.Events():
			if m.Event == "state" && strings.Contains(string(m.Data), want) {
				return m
			}
		case <-timeout:
			t.Fatalf("no state event containing %s", want)
		}
	}
}

func TestSetStateNeverBlocks(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	done := make(chan struct{})
	go func() {
		for i := 0; i < 100; i++ {
			s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: i % 5, Name: "last"}})
			s.Show()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("blocked")
	}
	// Nobody read: the queue holds at most its capacity, and the newest
	// state still arrives.
	if n := len(s.Events()); n > eventBuffer {
		t.Errorf("%d queued", n)
	}
	waitState(t, s, `"name":"last"`)
}

func TestLatestStateKept(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	for i := 0; i < 50; i++ {
		s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "n" + string(rune('A'+i%26))}})
	}
	waitState(t, s, `"name":"nX"`) // i = 49 -> 'A'+23
}

func TestSetStateReturnsWhileLoadBlocks(t *testing.T) {
	release := make(chan struct{})
	d := (&fake{}).deps(writeFolder(t))
	d.Load = func(dir string) (*layout.Config, error) {
		<-release
		return layout.Load(dir)
	}
	s := newService(t, d)
	start := time.Now()
	for i := 0; i < 5; i++ {
		s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "s" + string(rune('0'+i))}})
	}
	if el := time.Since(start); el > 200*time.Millisecond {
		t.Errorf("SetState took %v", el)
	}
	close(release)
	m := waitState(t, s, `"name":"s4"`)
	if m.Event != "state" {
		t.Fatal("not a state event")
	}
	// No older state arrives after the latest one.
	time.Sleep(50 * time.Millisecond)
	for len(s.Events()) > 0 {
		if m := <-s.Events(); m.Event == "state" && !strings.Contains(string(m.Data), `"name":"s4"`) {
			t.Errorf("older state after the latest: %s", m.Data)
		}
	}
}

func TestCloseStopsWorker(t *testing.T) {
	s := New((&fake{}).deps(writeFolder(t)))
	s.Close()
	s.Close() // idempotent
	select {
	case <-s.stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("worker still running")
	}
	s.SetState(running)
	s.Show()
	time.Sleep(20 * time.Millisecond)
	if n := len(s.Events()); n != 0 {
		t.Errorf("%d events after Close", n)
	}
}

func TestSaveSettingsAppliesOnlyGivenFields(t *testing.T) {
	f := &fake{theme: "light"}
	s := newService(t, f.deps(writeFolder(t)))
	m := call(t, s, "saveSettings", `{"checkUpdates":true}`)
	if len(f.sets) != 1 || f.sets[0] != "updates" {
		t.Errorf("sets: %v", f.sets)
	}
	if m["checkUpdates"] != true || m["startWithWindows"] != false || m["theme"] != "light" {
		t.Errorf("m: %v", m)
	}
	if m["folder"] == "" || m["logPath"] != "/logs/commander.log" || m["portable"] != false {
		t.Errorf("m: %v", m)
	}
	m = call(t, s, "saveSettings", `{"startWithWindows":true,"theme":"dark"}`)
	if !f.autostart || f.theme != "dark" || m["theme"] != "dark" {
		t.Errorf("f: %+v m: %v", f, m)
	}
}

// A portable Commander says so in its settings, for the line in Settings.
func TestSettingsSayPortable(t *testing.T) {
	f := &fake{theme: "light"}
	d := f.deps(writeFolder(t))
	d.Portable = true
	s := newService(t, d)
	if m := call(t, s, "settings", ""); m["portable"] != true {
		t.Errorf("settings: %v, want portable", m)
	}
}

func TestSettingsMapsUnknownTheme(t *testing.T) {
	f := &fake{theme: "purple"}
	s := newService(t, f.deps(writeFolder(t)))
	if m := call(t, s, "settings", ""); m["theme"] != "system" {
		t.Errorf("theme %v", m["theme"])
	}
}

func TestSaveSettingsRefusesBadTheme(t *testing.T) {
	f := &fake{theme: "light"}
	s := newService(t, f.deps(writeFolder(t)))
	_, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"checkUpdates":true,"theme":"purple"}`))
	if err == nil || !strings.Contains(err.Error(), "saveSettings") {
		t.Errorf("err %v", err)
	}
	if f.theme != "light" || len(f.sets) != 0 {
		t.Errorf("something changed: %+v", f)
	}
	_, err = s.Handle(context.Background(), "saveSettings", json.RawMessage(`{bad`))
	if err == nil || !strings.Contains(err.Error(), "saveSettings") {
		t.Errorf("err %v", err)
	}
}

// TestFollowSettingRoundTrip: "Follow the profile of" is None without the
// call to read it, goes to Commander as chosen and comes back, and an
// unknown device is refused before anything is saved.
func TestFollowSettingRoundTrip(t *testing.T) {
	f := &fake{theme: "light"}
	s := newService(t, f.deps(writeFolder(t)))
	if m := call(t, s, "settings", ""); m["follow"] != "none" {
		t.Fatalf("without a setting: %v", m["follow"])
	}
	if _, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"follow":"kb7"}`)); err == nil {
		t.Fatal("saved a device to follow without a way to save it")
	}

	f = &fake{theme: "light"}
	follow := "none"
	d := f.deps(writeFolder(t))
	d.Follow = func() (string, error) { return follow, nil }
	d.SetFollow = func(v string) error { follow = v; f.sets = append(f.sets, "follow"); return nil }
	s = newService(t, d)
	if m := call(t, s, "settings", ""); m["follow"] != "none" {
		t.Fatalf("follow %v", m["follow"])
	}
	m := call(t, s, "saveSettings", `{"follow":"kb7"}`)
	if follow != "kb7" || m["follow"] != "kb7" || len(f.sets) != 1 || f.sets[0] != "follow" {
		t.Fatalf("saved %q, answered %v, sets %v", follow, m["follow"], f.sets)
	}
	if m := call(t, s, "settings", ""); m["follow"] != "kb7" || m["theme"] != "light" {
		t.Fatalf("read back: %v", m)
	}
	_, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"theme":"dark","follow":"g703"}`))
	if err == nil || !strings.Contains(err.Error(), "g703") {
		t.Fatalf("an unknown device: %v", err)
	}
	if follow != "kb7" || f.theme != "light" || len(f.sets) != 1 {
		t.Fatalf("something changed: follow %q, theme %q, sets %v", follow, f.theme, f.sets)
	}
	m = call(t, s, "saveSettings", `{"follow":"none"}`)
	if follow != "none" || m["follow"] != "none" {
		t.Fatalf("back to None: %q, %v", follow, m["follow"])
	}
	// A value Commander does not know reads as None.
	follow = "g703"
	if m := call(t, s, "settings", ""); m["follow"] != "none" {
		t.Fatalf("an unknown value: %v", m["follow"])
	}
}

func TestUpdateCalls(t *testing.T) {
	f := &fake{}
	s := newService(t, f.deps(writeFolder(t)))
	m := call(t, s, "update", "")
	if m["current"] != "1.2.3" || m["available"] != "" || m["url"] != "" {
		t.Errorf("update: %v", m)
	}
	m = call(t, s, "checkUpdate", "")
	if f.checked != 1 || m["available"] != "v2.0.0" || m["url"] != "https://example.invalid/r" {
		t.Errorf("checkUpdate: %v", m)
	}
	m = call(t, s, "installUpdate", "")
	if f.installed != 1 || m["available"] != "v2.0.0" {
		t.Errorf("installUpdate: %v", m)
	}
}

func TestCheckUpdateReportsFailure(t *testing.T) {
	f := &fake{checkErr: errors.New("server answered 403 Forbidden")}
	s := newService(t, f.deps(writeFolder(t)))
	_, err := s.Handle(context.Background(), "checkUpdate", nil)
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("checkUpdate after a failed check: %v, want the error", err)
	}
	if f.checked != 1 {
		t.Errorf("checked %d times", f.checked)
	}
}

func TestInstallUpdateReportsFailure(t *testing.T) {
	text := "Commander cannot update itself in this folder. Move Commander to a folder of your own."
	f := &fake{installErr: errors.New(text)}
	s := newService(t, f.deps(writeFolder(t)))
	_, err := s.Handle(context.Background(), "installUpdate", nil)
	if err == nil || err.Error() != "installUpdate: "+text {
		t.Errorf("installUpdate after a failed install: %v, want the text", err)
	}
	if f.installed != 1 {
		t.Errorf("installed %d times", f.installed)
	}
}

func TestOpenCalls(t *testing.T) {
	f := &fake{}
	dir := writeFolder(t)
	s := newService(t, f.deps(dir))
	for _, c := range []string{"openFolder", "openLog"} {
		v, err := s.Handle(context.Background(), c, nil)
		if err != nil || v != nil {
			t.Errorf("%s: %v %v", c, v, err)
		}
	}
	if len(f.opened) != 2 || f.opened[0] != dir || f.opened[1] != "/logs/commander.log" {
		t.Errorf("opened %v", f.opened)
	}
}

// TestOpenHelp keeps the window's Help row: the openHelp call opens
// HelpURL through Deps.Open, as openFolder and openLog open theirs, and an
// address in the arguments changes nothing.
func TestOpenHelp(t *testing.T) {
	if HelpURL != "https://github.com/Bananenbaas/commander/issues/new/choose" {
		t.Fatalf("HelpURL is %q", HelpURL)
	}
	f := &fake{}
	s := newService(t, f.deps(writeFolder(t)))
	for _, args := range []string{``, `{"url":"https://example.com"}`} {
		v, err := s.Handle(context.Background(), "openHelp", json.RawMessage(args))
		if err != nil || v != nil {
			t.Errorf("openHelp %s: %v %v", args, v, err)
		}
	}
	if len(f.opened) != 2 || f.opened[0] != HelpURL || f.opened[1] != HelpURL {
		t.Errorf("opened %v, want HelpURL twice", f.opened)
	}
}

// TestOpenProject keeps the GitHub mark in the foot of the window's
// sidebar: the openProject call opens ProjectURL through Deps.Open, and an
// address in the arguments changes nothing.
func TestOpenProject(t *testing.T) {
	if ProjectURL != "https://github.com/Bananenbaas/commander" {
		t.Fatalf("ProjectURL is %q", ProjectURL)
	}
	f := &fake{}
	s := newService(t, f.deps(writeFolder(t)))
	for _, args := range []string{``, `{"url":"https://example.com"}`} {
		v, err := s.Handle(context.Background(), "openProject", json.RawMessage(args))
		if err != nil || v != nil {
			t.Errorf("openProject %s: %v %v", args, v, err)
		}
	}
	if len(f.opened) != 2 || f.opened[0] != ProjectURL || f.opened[1] != ProjectURL {
		t.Errorf("opened %v, want ProjectURL twice", f.opened)
	}
}

// TestHelpURLOnce keeps the address of Help in one place in Go: HelpURL,
// which the window's row and the tray's item both open.
func TestHelpURLOnce(t *testing.T) {
	n := 0
	err := filepath.WalkDir(filepath.Join("..", ".."), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		n += strings.Count(string(b), "issues/new/choose")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("the Go files name the issue chooser %d times, want 1 (HelpURL)", n)
	}
}

func TestUnknownCall(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	_, err := s.Handle(context.Background(), "nope", nil)
	if err == nil || err.Error() != `unknown call "nope"` {
		t.Errorf("err %v", err)
	}
}

func TestShowEvent(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	s.Show()
	select {
	case msg := <-s.Events():
		if msg.Event != "show" {
			t.Errorf("event %q", msg.Event)
		}
	case <-time.After(time.Second):
		t.Fatal("no event")
	}
}

// TestUpdateFoundEvent checks that an update found in the background
// reaches the window as an "update" event with what the update call answers.
func TestUpdateFoundEvent(t *testing.T) {
	f := &fake{tag: "v2.0.0", url: "https://example.invalid/r"}
	s := newService(t, f.deps(writeFolder(t)))
	s.UpdateFound()
	select {
	case msg := <-s.Events():
		if msg.Event != "update" {
			t.Fatalf("event %q", msg.Event)
		}
		var u updateInfo
		if err := json.Unmarshal(msg.Data, &u); err != nil {
			t.Fatal(err)
		}
		if want := s.update(); u != want || u.Available != "v2.0.0" {
			t.Errorf("update event %+v, want %+v", u, want)
		}
	case <-time.After(time.Second):
		t.Fatal("no event")
	}
}

// TestDropEventsEmptiesTheQueue checks that events built while no window was
// connected (a stale "show" among them) never reach the next window.
func TestDropEventsEmptiesTheQueue(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	for i := 0; i < eventBuffer+4; i++ {
		s.Show()
	}
	s.SetState(running)
	waitState(t, s, `"SC"`)
	s.Show()
	if len(s.Events()) == 0 {
		t.Fatal("nothing queued before DropEvents")
	}
	s.DropEvents()
	select {
	case m := <-s.Events():
		t.Fatalf("event %q left after DropEvents", m.Event)
	default:
	}
	s.Show()
	select {
	case m := <-s.Events():
		if m.Event != "show" {
			t.Errorf("event %q after DropEvents", m.Event)
		}
	case <-time.After(time.Second):
		t.Fatal("no event after DropEvents")
	}
}

func TestStateListsProfilesBySlot(t *testing.T) {
	dir := writeFolder(t)
	// File names in another order than the slots.
	for name, body := range map[string]string{"a.toml": "profile = 3\n", "z.toml": "profile = 1\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := newService(t, (&fake{}).deps(dir))
	s.SetState(running)
	var got []float64
	for _, p := range call(t, s, "state", "")["profiles"].([]any) {
		got = append(got, p.(map[string]any)["number"].(float64))
	}
	if len(got) != 3 || got[0] != 0 || got[1] != 1 || got[2] != 3 {
		t.Errorf("profiles in order %v, want 0 1 3", got)
	}
}

func TestSaveBatchActsOnce(t *testing.T) {
	var reload, apply int
	d := (&fake{}).deps(writeFolder(t))
	d.Reload = func() { reload++ }
	d.Apply = func() { apply++ }
	s := newService(t, d)

	// Outside a batch every change acts at once.
	s.changed(store.Reload)
	if reload != 1 || apply != 0 {
		t.Fatalf("reload %d, apply %d", reload, apply)
	}

	// In a batch the strongest change acts once, at the end.
	call(t, s, "saveBegin", "")
	s.changed(store.Reload)
	s.changed(store.Apply)
	s.changed(store.Reload)
	if reload != 1 || apply != 0 {
		t.Fatalf("acted inside the batch: reload %d, apply %d", reload, apply)
	}
	call(t, s, "saveEnd", "")
	if reload != 1 || apply != 1 {
		t.Fatalf("after the batch: reload %d, apply %d", reload, apply)
	}

	// A batch without a change does nothing, and a second end neither.
	call(t, s, "saveBegin", "")
	call(t, s, "saveEnd", "")
	call(t, s, "saveEnd", "")
	if reload != 1 || apply != 1 {
		t.Fatalf("empty batch acted: reload %d, apply %d", reload, apply)
	}

	// A new batch ends one left open.
	call(t, s, "saveBegin", "")
	s.changed(store.Reload)
	call(t, s, "saveBegin", "")
	if reload != 2 {
		t.Fatalf("the open batch was dropped: reload %d", reload)
	}
	call(t, s, "saveEnd", "")
}

func TestFolderChangeQueuesAState(t *testing.T) {
	old := watchEvery
	watchEvery = 20 * time.Millisecond
	t.Cleanup(func() { watchEvery = old })
	dir := writeFolder(t)
	s := newService(t, (&fake{}).deps(dir))
	s.SetState(running)
	waitState(t, s, `"profiles"`)
	// A layout added by hand shows up without anyone asking.
	if err := os.WriteFile(filepath.Join(dir, "byhand.toml"), []byte("profile = 4\nname = \"ByHand\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, "ByHand")
}

// The watcher has taken its first look at the folder when New returns, so a
// file added right after is a change, however late the watcher gets to run.
func TestFolderChangeRightAfterStart(t *testing.T) {
	old := watchEvery
	watchEvery = 20 * time.Millisecond
	t.Cleanup(func() { watchEvery = old })
	dir := writeFolder(t)
	s := newService(t, (&fake{}).deps(dir))
	if err := os.WriteFile(filepath.Join(dir, "byhand.toml"), []byte("profile = 4\nname = \"ByHand\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, "ByHand")
}

// The state carries the saved screen timeout and what the loop knows of the
// KB7's, the latter only while the KB7 is connected.
func TestStateCarriesTheScreenTimeout(t *testing.T) {
	dir := writeFolder(t)
	s := newService(t, (&fake{}).deps(dir))
	m := call(t, s, "state", "")
	if kb7 := m["kb7"].(map[string]any); kb7["screenOffAfter"] != 0.0 {
		t.Errorf("nothing saved: kb7 %v", kb7)
	}
	if _, err := store.SaveScreenOffAfter(dir, 12); err != nil {
		t.Fatal(err)
	}
	st := running
	st.Run.ScreenOff, st.Run.ScreenFailed = 15, run.ScreenWriteFailed
	s.SetState(st)
	m = call(t, s, "state", "")
	kb := m["keyboard"].(map[string]any)
	if kb["screenOff"] != 15.0 || kb["screenFailed"] != "write" {
		t.Errorf("connected: keyboard %v", kb)
	}
	if kb7 := m["kb7"].(map[string]any); kb7["screenOffAfter"] != 12.0 {
		t.Errorf("saved 12: kb7 %v", kb7)
	}
	st.Run.Waiting = "keyboard"
	s.SetState(st)
	kb = call(t, s, "state", "")["keyboard"].(map[string]any)
	if kb["screenOff"] != 0.0 || kb["screenFailed"] != "" {
		t.Errorf("not connected: keyboard %v", kb)
	}
}

// A hand edit of devices/kb7/settings.toml is seen too.
func TestFolderChangeInKB7(t *testing.T) {
	old := watchEvery
	watchEvery = 20 * time.Millisecond
	t.Cleanup(func() { watchEvery = old })
	dir := writeFolder(t)
	if err := os.MkdirAll(filepath.Join(dir, "devices", "kb7"), 0o700); err != nil {
		t.Fatal(err)
	}
	s := newService(t, (&fake{}).deps(dir))
	s.SetState(running)
	waitState(t, s, `"profiles"`)
	if err := os.WriteFile(filepath.Join(dir, "devices", "kb7", "settings.toml"), []byte("[screen]\noff_after = 99\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, "devices/kb7/settings.toml")
}

func TestStateCarriesRestAndChanged(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	none := run.Status{Profile: -1}

	s.SetState(running)
	kb := call(t, s, "state", "")["keyboard"].(map[string]any)
	if kb["rest"] != false || kb["changed"] != false || kb["changedBy"] != "" {
		t.Errorf("running: keyboard %v, want rest and changed false and no reason", kb)
	}

	s.SetState(supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true})
	m := call(t, s, "state", "")
	kb = m["keyboard"].(map[string]any)
	if m["phase"] != "resting" || m["status"] != "KB7 on default settings" || m["failed"] != false {
		t.Errorf("at rest: head %v", m)
	}
	if kb["rest"] != true || kb["restKind"] != "" || kb["changed"] != false || kb["connected"] != false {
		t.Errorf("at rest: keyboard %v, want rest true without a kind, changed and connected false", kb)
	}
	for _, kind := range []string{defaults.RestDefaults, defaults.RestAsIs, defaults.RestFactory} {
		s.SetState(supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, RestKind: kind})
		kb = call(t, s, "state", "")["keyboard"].(map[string]any)
		if kb["rest"] != true || kb["restKind"] != kind {
			t.Errorf("at rest: keyboard %v, want rest true and restKind %q", kb, kind)
		}
	}

	for _, by := range []string{defaults.ChangedFound, defaults.ChangedUnfinished} {
		s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Changed: true, ChangedBy: by})
		kb = call(t, s, "state", "")["keyboard"].(map[string]any)
		if kb["rest"] != false || kb["changed"] != true || kb["connected"] != true || kb["changedBy"] != by {
			t.Errorf("changed: keyboard %v, want changed and connected true, rest false, changedBy %q", kb, by)
		}
	}
}

// The state says whose error it carries: that of work for the defaults, or
// of anything else.
func TestStateSaysWhereItsErrorIsFrom(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	none := run.Status{Profile: -1}
	for _, c := range []struct {
		st   supervisor.State
		want string
	}{
		{running, ""},
		{supervisor.State{Phase: supervisor.Running, Run: none, Err: "Could not save to the KB7: x"}, ""},
		{supervisor.State{Phase: supervisor.Running, Run: none, Err: "Could not restore the default settings: x", Defaults: true}, "defaults"},
		{supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, Err: "Could not save the default settings: x", Defaults: true}, "defaults"},
		// Work for the defaults that went well carries no error to place.
		{supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, Note: "The KB7 has been restored to its default settings.", Defaults: true}, ""},
		{supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true}, ""},
	} {
		s.SetState(c.st)
		if got := call(t, s, "state", "")["errorFrom"]; got != c.want {
			t.Errorf("%+v: errorFrom %v, want %q", c.st, got, c.want)
		}
	}
}

func TestStatusTextAtRest(t *testing.T) {
	st := supervisor.State{Phase: supervisor.Resting, Run: run.Status{Profile: -1}, Rest: true, RestKind: defaults.RestDefaults}
	if got, want := StatusText(st), "KB7 on default settings"; got != want {
		t.Errorf("StatusText = %q, want %q", got, want)
	}
	// The text is that of the phase, also with an error or a note beside it.
	st.Err, st.Note = "Commander is still not using the KB7: x", supervisor.RestNote
	if got, want := StatusText(st), "KB7 on default settings"; got != want {
		t.Errorf("StatusText with an error = %q, want %q", got, want)
	}
	// A keyboard that was kept as it is is not on its defaults.
	st = supervisor.State{Phase: supervisor.Resting, Run: run.Status{Profile: -1}, Rest: true, RestKind: defaults.RestFactory}
	if got, want := StatusText(st), "KB7 on factory settings"; got != want {
		t.Errorf("StatusText after a factory reset = %q, want %q", got, want)
	}
	st = supervisor.State{Phase: supervisor.Resting, Run: run.Status{Profile: -1}, Rest: true, RestKind: defaults.RestAsIs}
	if got, want := StatusText(st), "KB7 not in use by Commander"; got != want {
		t.Errorf("StatusText = %q, want %q", got, want)
	}
	// A rest whose beginning is not known reads as one on the defaults, as
	// every rest was before the kind was recorded.
	st.RestKind = ""
	if got, want := StatusText(st), "KB7 on default settings"; got != want {
		t.Errorf("StatusText without a kind = %q, want %q", got, want)
	}
}

// TestStatusTextNotResponding keeps the status while the KB7 does not
// respond, which the title bar and the tray tooltip show, and the fields the
// window's sidebar decides its mark from: a triangle for the waiting
// "replug" while running, not for a status text.
func TestStatusTextNotResponding(t *testing.T) {
	st := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: run.WaitReplug}}
	if got, want := StatusText(st), "KB7 not responding"; got != want {
		t.Errorf("StatusText = %q, want %q", got, want)
	}
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	s.SetState(st)
	m := call(t, s, "state", "")
	kb, _ := m["keyboard"].(map[string]any)
	if m["phase"] != "running" || m["failed"] != false || kb["waiting"] != "replug" || kb["connected"] != false {
		t.Errorf("state while not responding: phase %v, failed %v, keyboard %v", m["phase"], m["failed"], kb)
	}
}

// Work for the defaults puts nothing on the keyboard: the status, which the
// sidebar, the title bar and the tray show, says so.
func TestStatusTextWhileWorking(t *testing.T) {
	st := supervisor.State{Phase: supervisor.Applying, Run: run.Status{Profile: -1}}
	if got := StatusText(st); !strings.HasPrefix(got, "Saving to the KB7") {
		t.Errorf("StatusText of an Apply = %q, want Saving to the KB7", got)
	}
	st.Defaults = true
	if got, want := StatusText(st), "Working on the KB7"; got != want {
		t.Errorf("StatusText of work for the defaults = %q, want %q", got, want)
	}
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	s.SetState(st)
	if m := call(t, s, "state", ""); m["status"] != "Working on the KB7" || m["phase"] != "applying" {
		t.Errorf("state of work for the defaults: status %v, phase %v", m["status"], m["phase"])
	}
}

func TestStateStatusFollowsTheKindOfRest(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	s.SetState(supervisor.State{Phase: supervisor.Resting, Run: run.Status{Profile: -1}, Rest: true, RestKind: defaults.RestAsIs})
	if m := call(t, s, "state", ""); m["status"] != "KB7 not in use by Commander" {
		t.Errorf("status %v, want the keyboard not in use", m["status"])
	}
}

// The one state that marks an error as the defaults' can be overtaken by
// the loop's next status report, which carries the same error without the
// mark. The error stays the defaults' for as long as its text stays.
func TestErrorFromSticksWhileTheErrorStays(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	none := run.Status{Profile: -1}
	const failure = "Could not restore the default settings: profile 2: no redraw"
	from := func() any { return call(t, s, "state", "")["errorFrom"] }

	s.SetState(supervisor.State{Phase: supervisor.Running, Run: none, Err: failure, Defaults: true})
	// The loop reports its status: the same error, no mark.
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Err: failure})
	if got := from(); got != "defaults" {
		t.Errorf("after the loop's status: errorFrom %v, want it kept as the defaults'", got)
	}
	// The event the window gets says so too, whichever states it missed.
	waitState(t, s, `"errorFrom":"defaults"`)
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 2}, Err: failure})
	if got := from(); got != "defaults" {
		t.Errorf("after a second status: errorFrom %v, want it kept", got)
	}

	// Another error is not the defaults', and the first one coming back
	// without the mark is not either.
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 2}, Err: "Could not reload the configuration. The previous one stays: x"})
	if got := from(); got != "" {
		t.Errorf("after another error: errorFrom %v, want none", got)
	}
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 2}, Err: failure})
	if got := from(); got != "" {
		t.Errorf("the same text again without the mark: errorFrom %v, want none", got)
	}

	// An error that goes ends it as well.
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: none, Err: failure, Defaults: true})
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}})
	if got := from(); got != "" {
		t.Errorf("without an error: errorFrom %v, want none", got)
	}
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Err: failure})
	if got := from(); got != "" {
		t.Errorf("the text again after it went: errorFrom %v, want none", got)
	}
}

// TestUpdatedText: the sentence is the one the tray's balloon has always said,
// and the update call carries it only for a Commander that started after an
// update.
func TestUpdatedText(t *testing.T) {
	if got, want := UpdatedText("v0.3.0"), "Commander updated to v0.3.0"; got != want {
		t.Errorf("UpdatedText = %q, want %q", got, want)
	}
	f := &fake{}
	s := newService(t, f.deps(writeFolder(t)))
	if m := call(t, s, "update", ""); m["updated"] != nil {
		t.Errorf("update without an update: %v", m)
	}
	d := f.deps(writeFolder(t))
	d.Updated = true
	s2 := newService(t, d)
	if m := call(t, s2, "update", ""); m["updated"] != "Commander updated to 1.2.3" {
		t.Errorf("update after an update: %v", m)
	}
}

// TestLogFailedText: the sentence is the one the tray's balloon has always
// said, reason included, and the settings call carries it only for a Commander
// whose log could not be opened.
func TestLogFailedText(t *testing.T) {
	err := errors.New(`open C:\Users\x\AppData\Roaming\Commander\commander.log: Access is denied.`)
	if got, want := LogFailedText(err), `The log can't be written: open C:\Users\x\AppData\Roaming\Commander\commander.log: Access is denied.`; got != want {
		t.Errorf("LogFailedText = %q, want %q", got, want)
	}
	f := &fake{}
	s := newService(t, f.deps(writeFolder(t)))
	if m := call(t, s, "settings", ""); m["logError"] != nil {
		t.Errorf("settings with a log that works: %v", m["logError"])
	}
	d := f.deps(writeFolder(t))
	d.LogErr = err
	s2 := newService(t, d)
	if m := call(t, s2, "settings", ""); m["logError"] != LogFailedText(err) {
		t.Errorf("settings with a log that fails: %v", m["logError"])
	}
}
