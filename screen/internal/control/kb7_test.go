// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/access"
	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/module"
	padmodule "github.com/Bananenbaas/commander/screen/internal/modules/displaypad"
	kb7module "github.com/Bananenbaas/commander/screen/internal/modules/kb7"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// waiting is the supervisor's state while its loop looks for a keyboard
// that is not there.
var waiting = supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}}

// kb7Asked counts what a kb7Service was asked by its saves and what was
// handed to the supervisor.
type kb7Asked struct {
	reload, apply, pad atomic.Int32
	f                  *fake
}

// kb7Service is a Service whose KB7 and DisplayPad are device modules, in a
// registry that is never started, so nothing opens; off are the modules
// switched off.
func kb7Service(t *testing.T, dir string, off ...string) (*Service, *module.Registry, *kb7Asked) {
	t.Helper()
	reg, err := module.NewRegistry([]module.Module{kb7module.Module{}, padmodule.Module{}}, module.Settings{Off: off}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := &kb7Asked{f: &fake{}}
	d := a.f.deps(dir)
	d.Modules = reg
	d.Reload = func() { a.reload.Add(1) }
	d.Apply = func() { a.apply.Add(1) }
	d.PadReload = func() { a.pad.Add(1) }
	d.Follow = func() (string, error) { return gameswitch.LeadKB7, nil }
	d.SetFollow = func(string) error { return nil }
	return newService(t, d), reg, a
}

// gamesOnly is a folder as a user without a KB7 has it: the game profiles
// of writeFolder, and no file of the KB7.
func gamesOnly(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "profiles"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "profiles", "sc.toml"), []byte(gameSC), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func kb7EntryOf(m map[string]any) map[string]any {
	for _, d := range m["devices"].([]any) {
		if e := d.(map[string]any); e["id"] == "kb7" {
			return e
		}
	}
	return nil
}

// TestNewFolderHasNoKB7Files: what a new configuration folder holds before
// any KB7 was seen (nothing: Commander makes it empty), and each file that
// makes the KB7 known.
func TestNewFolderHasNoKB7Files(t *testing.T) {
	if kb7Files(t.TempDir()) {
		t.Fatal("an empty folder counts as a KB7's")
	}
	if kb7Files(filepath.Join(t.TempDir(), "missing")) {
		t.Fatal("a missing folder counts as a KB7's")
	}
	// The game profiles and the DisplayPad's folder are not the KB7's.
	dir := gamesOnly(t)
	if err := os.MkdirAll(filepath.Join(dir, "devices", "displaypad", "profiles"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "devices", "displaypad", "profiles", "desktop.toml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if kb7Files(dir) {
		t.Fatal("game profiles and DisplayPad buttons count as a KB7's")
	}
	for name, make := range map[string]func(dir string) error{
		"a layout": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "kb7-1.toml"), []byte("profile = 0\n"), 0o600)
		},
		"devices/kb7/": func(dir string) error { return os.MkdirAll(filepath.Join(dir, "devices", "kb7"), 0o700) },
		"the record of writes": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, access.LedgerName), []byte("{}"), 0o600)
		},
		"the rest marker":    func(dir string) error { return defaults.SetRest(dir, defaults.RestDefaults) },
		"the changed marker": func(dir string) error { return defaults.SetChanged(dir, defaults.ChangedFound) },
	} {
		dir := gamesOnly(t)
		if err := make(dir); err != nil {
			t.Fatal(err)
		}
		if !kb7Files(dir) {
			t.Errorf("%s does not make the KB7 known", name)
		}
	}
}

// TestKB7ListedOnceKnown: a user who never had a KB7 starts with none
// listed while Commander looks for it; once it was reached it stays listed,
// also unplugged. A folder with its files lists it from the start.
func TestKB7ListedOnceKnown(t *testing.T) {
	s, _, _ := kb7Service(t, gamesOnly(t))
	s.SetState(waiting)
	m := call(t, s, "state", "")
	if kb7EntryOf(m) != nil || m["status"] != "" || m["phase"] != "" {
		t.Fatalf("a KB7 never seen is in the window: %v", m)
	}
	// The loop's first state, before it reported, is not a keyboard.
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1}})
	if kb7EntryOf(call(t, s, "state", "")) != nil {
		t.Fatal("a loop that has not reported yet lists the KB7")
	}
	s.SetState(running)
	m = call(t, s, "state", "")
	if e := kb7EntryOf(m); e == nil || e["connected"] != true || e["known"] != true || e["name"] != "KB7" {
		t.Fatalf("a KB7 that is reached: %v", m["devices"])
	}
	if m["status"] != "SC" || m["phase"] != "running" {
		t.Fatalf("its status: %v", m)
	}
	s.SetState(waiting)
	m = call(t, s, "state", "")
	if e := kb7EntryOf(m); e == nil || e["connected"] != false || m["status"] != "KB7 not connected" {
		t.Fatalf("unplugged after it was seen: %v", m)
	}

	// Seen while nobody asked for the state: still remembered.
	s, _, _ = kb7Service(t, gamesOnly(t))
	s.SetState(running)
	s.SetState(waiting)
	if kb7EntryOf(call(t, s, "state", "")) == nil {
		t.Fatal("a KB7 seen between two states was forgotten")
	}

	// Known from the folder: listed as not connected without being seen.
	s, _, _ = kb7Service(t, writeFolder(t))
	s.SetState(waiting)
	m = call(t, s, "state", "")
	if e := kb7EntryOf(m); e == nil || e["connected"] != false || m["status"] != "KB7 not connected" {
		t.Fatalf("a folder with KB7 layouts, keyboard unplugged: %v", m)
	}
	if len(m["devices"].([]any)) == 0 || m["devices"].([]any)[0].(map[string]any)["id"] != "kb7" {
		t.Fatalf("the KB7 is not first: %v", m["devices"])
	}
}

// TestKB7OffWhileTheSupervisorIsOff: the supervisor's Off closes the gate
// too, so the moment between the switch and the supervisor's answer shows
// no KB7 with a status of "off".
func TestKB7OffWhileTheSupervisorIsOff(t *testing.T) {
	s, _, _ := kb7Service(t, writeFolder(t))
	s.SetState(running)
	if kb7EntryOf(call(t, s, "state", "")) == nil {
		t.Fatal("the KB7 is not listed while on")
	}
	s.SetState(supervisor.State{Phase: supervisor.Off, Run: run.Status{Profile: -1}})
	m := call(t, s, "state", "")
	if kb7EntryOf(m) != nil || m["status"] != "" {
		t.Fatalf("listed while the supervisor is off: %v", m)
	}
	if s.KB7Listed(running) != true || s.KB7Listed(supervisor.State{Phase: supervisor.Off}) != false {
		t.Fatal("KB7Listed does not follow the state it is asked for")
	}
}

// backupName is the name of a backup a save made, which holds the time.
var backupName = regexp.MustCompile(`backup/changed/[^"]*-\d{8}-\d{6}[^"]*\.toml`)

// plain is v as plain JSON values, with dir written as $DIR, a backup's
// name without its time, and the list of modules left out: it says which
// are on, and nothing else differs between a KB7 switched off and one that
// was never there.
func plain(t *testing.T, dir string, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{dir, filepath.ToSlash(dir)} {
		esc, _ := json.Marshal(d)
		b = []byte(strings.ReplaceAll(string(b), string(esc[1:len(esc)-1]), "$DIR"))
	}
	b = backupName.ReplaceAll(b, []byte("backup/changed/a-backup.toml"))
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if m, ok := out.(map[string]any); ok {
		delete(m, "modules")
	}
	return out
}

// kb7Steps are the calls of the KB7 and those that could reach it, with
// their answers or errors.
func kb7Steps(t *testing.T, s *Service, dir string) []goldenStep {
	t.Helper()
	var steps []goldenStep
	do := func(name, args string) {
		var raw json.RawMessage
		if args != "" {
			raw = json.RawMessage(args)
		}
		v, err := s.Handle(context.Background(), name, raw)
		step := goldenStep{Name: name, Args: args}
		if err != nil {
			step.Error = strings.ReplaceAll(err.Error(), dir, "$DIR")
		} else {
			step.Answer = plain(t, dir, v)
		}
		steps = append(steps, step)
	}
	button := `{"page":1,"position":0,"title":"A","steps":[]}`
	do("settings", "")
	do("deviceProfile", `{"device":"kb7","profile":0}`)
	do("saveDeviceProfile", `{"device":"kb7","profile":0,"version":"","buttons":[]}`)
	do("deviceLight", `{"device":"kb7","profile":0}`)
	do("saveDeviceLight", `{"device":"kb7","profile":0,"version":"","light":null}`)
	do("lightFrames", `{"device":"kb7","profile":0}`)
	do("mixer", "")
	do("profileInfo", `{"profile":0}`)
	do("duplicateProfile", `{"profile":0}`)
	do("newProfile", "")
	do("deleteProfile", `{"profile":0}`)
	do("saveScreen", `{"screenOffAfter":5}`)
	do("defaults", "")
	do("restoreDefaults", "")
	do("putProfilesBack", "")
	do("keepAsIs", "")
	do("saveDefaultsAgain", "")
	do("factoryReset", `{"confirmed":true}`)
	do("placeButton", `{"mode":"copy","device":"kb7","profile":0,"page":1,"position":0,"source":[`+button+`],"to":{"device":"displaypad","profile":"desktop"}}`)
	do("placeButton", `{"mode":"copy","device":"displaypad","profile":"desktop","page":1,"position":0,"source":[`+button+`],"to":{"device":"kb7","profile":0}}`)
	do("saveDeviceProfiles", `{"sides":[{"device":"kb7","profile":0,"version":"","buttons":[]}]}`)
	do("saveDeviceProfiles", `{"sides":[{"device":"displaypad","profile":"desktop","version":"","buttons":[]},{"device":"kb7","profile":0,"version":"","buttons":[]}]}`)
	// What stays: the game profiles, the previews, the DisplayPad.
	do("gameProfile", `{"id":"desktop"}`)
	do("gameProfile", `{"id":"profiles/sc.toml"}`)
	do("gameProfile", `{"id":""}`)
	do("renderButton", `{"device":"kb7","button":{"page":1,"position":0,"title":"Gear","label":"","color":"#FF0000","symbol":"","picture":"","steps":[{"keys":["N"]}],"hold":false,"confirmMs":0,"state":""}}`)
	do("lightingInfo", "")
	do("deviceProfile", `{"device":"displaypad","profile":"desktop"}`)
	do("saveGameProfile", argsOf(t, map[string]any{
		"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml"),
		"name": "Star Citizen", "program": "StarCitizen.exe", "kb7": 3,
	}))
	do("saveGameProfile", argsOf(t, map[string]any{"id": "", "version": "", "name": "Elite", "program": "Elite.exe"}))
	do("gameProfile", `{"id":"profiles/sc.toml"}`)
	do("deleteGameProfile", argsOf(t, map[string]any{"id": "profiles/elite.toml", "version": versionOf(t, dir, "profiles/elite.toml")}))
	return steps
}

// folderFiles are the files of dir with their contents, by path.
func folderFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestKB7ModuleOffIsNoKB7: with its module off, the window gets what it
// gets from a Commander that never had a KB7, whatever the supervisor and
// the folder still hold of it: the same state, the same answers of every
// call, no upload asked, nothing handed to the supervisor, and the KB7's
// files as they were.
func TestKB7ModuleOffIsNoKB7(t *testing.T) {
	// Never had a KB7: its module is on, Commander looks for it, the folder
	// has the game profiles alone.
	bare := gamesOnly(t)
	never, _, neverAsked := kb7Service(t, bare)
	never.SetState(waiting)
	never.SetPad(displaypad.Status{Connected: true, Game: "Star Citizen"})
	wantState := plain(t, bare, never.state(waiting))
	wantSteps := kb7Steps(t, never, bare)

	// What the supervisor may still say of a KB7 that is switched off. It
	// reports Off itself; the others are states it could have been in when
	// the switch was saved, and none of them may show.
	states := map[string]supervisor.State{
		"off":      {Phase: supervisor.Off, Run: run.Status{Profile: -1}, Rest: true, RestKind: defaults.RestDefaults, Changed: true, ChangedBy: defaults.ChangedFound},
		"running":  {Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "SC", Game: "Other", ScreenOff: 5, ScreenFailed: run.ScreenReadFailed}},
		"failed":   {Phase: supervisor.Failed, Run: run.Status{Profile: -1}, Err: "boom"},
		"applying": {Phase: supervisor.Applying, Run: run.Status{Profile: -1}, Progress: apply.Progress{Stage: apply.StagePictures, Done: 1, Total: 4}},
		"defaults": {Phase: supervisor.Applying, Run: run.Status{Profile: -1}, Defaults: true, Err: "no", Progress: apply.Progress{Stage: apply.StageDefaults, Done: 1, Total: 5}},
		"resting":  {Phase: supervisor.Resting, Run: run.Status{Profile: -1}, Rest: true, RestKind: defaults.RestAsIs},
		"replug":   {Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: run.WaitReplug}},
	}
	for name, st := range states {
		t.Run(name, func(t *testing.T) {
			dir := writeFolder(t)
			if err := os.MkdirAll(filepath.Join(dir, "devices", "kb7"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "devices", "kb7", "settings.toml"), []byte("[screen]\noff_after = 7\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, access.LedgerName), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			// On, this folder and this state show the KB7 in full.
			on, _, _ := kb7Service(t, dir)
			on.SetState(running)
			if m := call(t, on, "state", ""); kb7EntryOf(m) == nil || len(m["profiles"].([]any)) != 1 {
				t.Fatalf("with the module on the KB7 is not listed: %v", m)
			}

			kb7Before := folderFiles(t, dir)
			off, _, asked := kb7Service(t, dir, "kb7")
			off.SetState(running) // seen in this process, before it was switched off
			off.SetState(st)
			off.SetPad(displaypad.Status{Connected: true, Game: "Star Citizen"})
			if got := plain(t, dir, off.state(st)); !reflect.DeepEqual(got, wantState) {
				t.Errorf("the state\noff:   %v\nnever: %v", got, wantState)
			}
			if got := kb7Steps(t, off, dir); !reflect.DeepEqual(got, wantSteps) {
				for i := range got {
					if i < len(wantSteps) && !reflect.DeepEqual(got[i], wantSteps[i]) {
						t.Errorf("%s %s\noff:   %+v\nnever: %+v", got[i].Name, got[i].Args, got[i], wantSteps[i])
					}
				}
				t.Fatalf("%d answers off, %d never", len(got), len(wantSteps))
			}
			if n := asked.apply.Load(); n != 0 {
				t.Errorf("%d uploads asked with the KB7 off", n)
			}
			if got := asked.f.asked; got != (requests{}) {
				t.Errorf("requests for the default settings handed over with the KB7 off: %+v", got)
			}
			// The KB7's own files are as they were; the game profile saved
			// is the one file that changed.
			after := folderFiles(t, dir)
			for rel, body := range kb7Before {
				if rel == "profiles/sc.toml" {
					continue
				}
				if after[rel] != body {
					t.Errorf("%s changed while the KB7 is off", rel)
				}
			}
			for rel := range after {
				// A game profile deleted with its files kept: its game
				// file alone goes to backup/deleted/, its KB7 file stays.
				keptGame := strings.HasPrefix(rel, "backup/deleted/") && strings.Contains(rel, "/profiles/") && !strings.Contains(rel, "/devices/")
				if _, ok := kb7Before[rel]; !ok && !strings.HasPrefix(rel, "profiles/") && !strings.HasPrefix(rel, "backup/changed/profiles-") && !keptGame {
					t.Errorf("%s was written while the KB7 is off", rel)
				}
			}
		})
	}
	if n := neverAsked.apply.Load(); n != 0 {
		t.Errorf("%d uploads asked for a KB7 that was never there", n)
	}
	if got := neverAsked.f.asked; got != (requests{}) {
		t.Errorf("requests for the default settings handed over for a KB7 that was never there: %+v", got)
	}

	// What that state is: nothing of the KB7, the game profiles in full.
	m := wantState.(map[string]any)
	kb := m["keyboard"].(map[string]any)
	if m["phase"] != "" || m["status"] != "" || m["error"] != "" || m["errorFrom"] != "" || m["failed"] != false || m["progress"] != nil {
		t.Errorf("the head: %v", m)
	}
	if kb["profile"] != float64(-1) || kb["connected"] != false || kb["rest"] != false || kb["changed"] != false || kb["waiting"] != "" {
		t.Errorf("the keyboard: %v", kb)
	}
	if ps, ok := m["profiles"].([]any); !ok || len(ps) != 0 {
		t.Errorf("profiles: %v", m["profiles"])
	}
	if kb7EntryOf(m) != nil || padEntryOf(m) == nil {
		t.Errorf("devices: %v", m["devices"])
	}
	if gs := m["games"].([]any); len(gs) != 1 || gs[0].(map[string]any)["kb7"] != float64(2) {
		t.Errorf("the game profiles lost the KB7 profile they name: %v", m["games"])
	}
	if m["kb7"].(map[string]any)["screenOffAfter"] != float64(0) {
		t.Errorf("kb7: %v", m["kb7"])
	}
	// The saves that stay kept the KB7 profile the window sent back.
	for _, st := range wantSteps {
		if st.Name == "gameProfile" && st.Args == `{"id":"profiles/sc.toml"}` && st.Error == "" {
			a := st.Answer.(map[string]any)
			if ps, ok := a["profiles"].([]any); !ok || len(ps) != 0 {
				t.Errorf("gameProfile offers KB7 profiles: %v", a)
			}
		}
		if kb7Calls[st.Name] && !strings.Contains(st.Args, `"displaypad"`) {
			if st.Error != st.Name+": the KB7 is not available" {
				t.Errorf("%s %s answered %+v, want not available", st.Name, st.Args, st)
			}
		}
	}
}

// TestKB7CallsReachTheKB7WhenListed: the same calls work with the KB7 on
// and known, so the comparison above is of refusals that the gate makes.
func TestKB7CallsReachTheKB7WhenListed(t *testing.T) {
	dir := writeFolder(t)
	s, _, asked := kb7Service(t, dir)
	s.SetState(running)
	for _, st := range kb7Steps(t, s, dir) {
		if strings.Contains(st.Error, "not available") {
			t.Errorf("%s %s refused with the KB7 listed: %s", st.Name, st.Args, st.Error)
		}
	}
	if got := asked.f.asked; got != (requests{1, 1, 1, 1, 1}) {
		t.Errorf("requests for the default settings: %+v", got)
	}
	if asked.apply.Load() == 0 {
		t.Error("no upload asked by the saves of a KB7 that is listed")
	}
}

// TestNoUploadWhileTheKB7IsNotListed: a save of a game profile that would
// ask for an upload asks for a reload instead, so the other devices and a
// loop that looks for the keyboard read the game profiles again.
func TestNoUploadWhileTheKB7IsNotListed(t *testing.T) {
	save := func(s *Service, dir string) {
		t.Helper()
		m := call(t, s, "saveGameProfile", argsOf(t, map[string]any{
			"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml"),
			"name": "Star Citizen", "program": "StarCitizen.exe", "kb7": 3,
		}))
		if m["ok"] != true {
			t.Fatalf("save: %v", m)
		}
	}
	// A game profile that names a KB7 profile without a KB7 file: listed,
	// the file is made and uploaded; not listed, no file of the KB7 is made.
	layouts := func(dir string) int {
		t.Helper()
		got, err := filepath.Glob(filepath.Join(dir, "*.toml"))
		if err != nil {
			t.Fatal(err)
		}
		files, err := filepath.Glob(filepath.Join(dir, "devices", "kb7", "profiles", "*.toml"))
		if err != nil {
			t.Fatal(err)
		}
		return len(got) + len(files)
	}
	dir := writeFolder(t)
	on, _, asked := kb7Service(t, dir)
	on.SetState(running)
	save(on, dir)
	if asked.apply.Load() != 1 || asked.reload.Load() != 0 || layouts(dir) != 2 {
		t.Fatalf("listed: %d uploads, %d reloads and %d layouts, want 1, 0 and 2", asked.apply.Load(), asked.reload.Load(), layouts(dir))
	}

	dir = writeFolder(t)
	off, _, asked := kb7Service(t, dir, "kb7")
	off.SetState(supervisor.State{Phase: supervisor.Off, Run: run.Status{Profile: -1}})
	save(off, dir)
	if asked.apply.Load() != 0 || asked.reload.Load() != 1 || layouts(dir) != 1 {
		t.Fatalf("off: %d uploads, %d reloads and %d layouts, want 0, 1 and 1", asked.apply.Load(), asked.reload.Load(), layouts(dir))
	}
	if got := call(t, off, "gameProfile", `{"id":"profiles/sc.toml"}`)["kb7"]; got != float64(3) {
		t.Fatalf("the game profile does not keep the KB7 profile it was saved with: %v", got)
	}

	// Never seen: saving game profiles, Desktop among them, makes no KB7.
	dir = gamesOnly(t)
	never, _, asked := kb7Service(t, dir)
	never.SetState(waiting)
	save(never, dir)
	desk := call(t, never, "gameProfile", `{"id":"desktop"}`)
	if m := call(t, never, "saveGameProfile", argsOf(t, map[string]any{
		"id": "desktop", "version": desk["version"], "name": "Desktop", "program": "", "kb7": desk["kb7"],
	})); m["ok"] != true {
		t.Fatalf("saving Desktop: %v", m)
	}
	if asked.apply.Load() != 0 || layouts(dir) != 0 || kb7Files(dir) {
		t.Fatalf("never seen: %d uploads, %d layouts, KB7 files %v", asked.apply.Load(), layouts(dir), kb7Files(dir))
	}
	if kb7EntryOf(call(t, never, "state", "")) != nil {
		t.Fatal("saving game profiles listed a KB7 that was never there")
	}

	// In a batch of saves too.
	dir = writeFolder(t)
	off, _, asked = kb7Service(t, dir, "kb7")
	call(t, off, "saveBegin", "")
	save(off, dir)
	call(t, off, "saveEnd", "")
	if asked.apply.Load() != 0 || asked.reload.Load() != 1 {
		t.Fatalf("off, in a batch: %d uploads and %d reloads, want 0 and 1", asked.apply.Load(), asked.reload.Load())
	}
}

// TestSwitchingOffTheKB7IsRefusedWhileSaving: while Commander saves to the
// keyboard or works on its default settings, the switch is refused before
// anything is saved, with the approved text.
func TestSwitchingOffTheKB7IsRefusedWhileSaving(t *testing.T) {
	const text = "Could not switch off the KB7. Commander is saving to it. Nothing has been changed."
	if got := kb7BusyText(kb7ProductName); got != text {
		t.Fatalf("the refusal is %q", got)
	}
	saved := 0
	reg, err := module.NewRegistry([]module.Module{kb7module.Module{}, padmodule.Module{}}, module.Settings{},
		func(module.Settings) error { saved++; return nil })
	if err != nil {
		t.Fatal(err)
	}
	d := (&fake{}).deps(writeFolder(t))
	d.Modules = reg
	s := newService(t, d)
	for name, st := range map[string]supervisor.State{
		"a save":           {Phase: supervisor.Applying, Run: run.Status{Profile: -1}},
		"default settings": {Phase: supervisor.Applying, Run: run.Status{Profile: -1}, Defaults: true},
	} {
		s.SetState(st)
		m := call(t, s, "setDevice", `{"id":"kb7","on":false}`)
		if m["ok"] != false || m["error"] != text {
			t.Fatalf("%s: answer %v", name, m)
		}
		if !reg.On("kb7") || saved != 0 {
			t.Fatalf("%s: on %v, %d saves of the settings", name, reg.On("kb7"), saved)
		}
		if mods := m["modules"].([]any); mods[0].(map[string]any)["id"] != "kb7" || mods[0].(map[string]any)["on"] != true {
			t.Fatalf("%s: modules %v", name, mods)
		}
		// Another device is switched as always.
		if m := call(t, s, "setDevice", `{"id":"displaypad","on":false}`); m["ok"] != true {
			t.Fatalf("%s: the DisplayPad's switch: %v", name, m)
		}
		if m := call(t, s, "setDevice", `{"id":"displaypad","on":true}`); m["ok"] != true {
			t.Fatalf("%s: the DisplayPad's switch: %v", name, m)
		}
		saved = 0
	}
	// Not saving: switched off, and on again also while it saves.
	s.SetState(running)
	if m := call(t, s, "setDevice", `{"id":"kb7","on":false}`); m["ok"] != true || reg.On("kb7") {
		t.Fatalf("off while not saving: %v", m)
	}
	s.SetState(supervisor.State{Phase: supervisor.Applying, Run: run.Status{Profile: -1}})
	if m := call(t, s, "setDevice", `{"id":"kb7","on":true}`); m["ok"] != true || !reg.On("kb7") {
		t.Fatalf("on: %v", m)
	}
}

// TestTheKB7IsTheFirstModule: its switch is the first in Settings, with
// the approved label and line.
func TestTheKB7IsTheFirstModule(t *testing.T) {
	s, _, _ := kb7Service(t, writeFolder(t), "kb7")
	mods := asJSON(t, s.state(running)).(map[string]any)["modules"].([]any)
	want := map[string]any{
		"id": "kb7", "name": "KB7", "product": "KB7",
		"lead": "Turtle Beach Command Series · touchscreen, per-key lighting, volume mixer",
		"on":   false, "renamed": false, "buttons": false,
	}
	if !reflect.DeepEqual(mods[0], want) {
		t.Fatalf("modules[0] %v", mods[0])
	}
	if got := switchFailedText(false, kb7ProductName, os.ErrPermission); got != "Could not switch off the KB7. The reason is in the log." {
		t.Errorf("off: %q", got)
	}
	if got := switchFailedText(true, kb7ProductName, &appdata.SettingsError{Err: os.ErrPermission}); got != "Could not switch on the KB7. Commander can't save its settings." {
		t.Errorf("on: %q", got)
	}
}

// TestFollowDevicesFollowTheKB7: "Follow the profile of" offers the KB7
// only while it is listed. Off or never seen it offers nothing, shows None
// and keeps what is saved.
func TestFollowDevicesFollowTheKB7(t *testing.T) {
	saved := ""
	follow := func(s *Service) (string, []any) {
		t.Helper()
		m := call(t, s, "settings", "")
		return m["follow"].(string), m["followDevices"].([]any)
	}
	withFollow := func(dir string, off ...string) *Service {
		t.Helper()
		reg, err := module.NewRegistry([]module.Module{kb7module.Module{}}, module.Settings{Off: off}, nil)
		if err != nil {
			t.Fatal(err)
		}
		d := (&fake{}).deps(dir)
		d.Modules = reg
		d.Follow = func() (string, error) { return gameswitch.LeadKB7, nil }
		d.SetFollow = func(v string) error { saved = v; return nil }
		return newService(t, d)
	}

	s := withFollow(writeFolder(t))
	s.SetState(running)
	if f, list := follow(s); f != "kb7" || !reflect.DeepEqual(list, []any{map[string]any{"id": "kb7", "name": "KB7"}}) {
		t.Fatalf("listed: follow %q, offered %v", f, list)
	}
	for name, s := range map[string]*Service{
		"off":        withFollow(writeFolder(t), "kb7"),
		"never seen": withFollow(gamesOnly(t)),
	} {
		if name == "never seen" {
			s.SetState(waiting)
		}
		f, list := follow(s)
		if f != gameswitch.LeadNone || list == nil || len(list) != 0 {
			t.Fatalf("%s: follow %q, offered %v", name, f, list)
		}
		if saved != "" {
			t.Fatalf("%s: reading the settings saved %q", name, saved)
		}
	}
}

// TestRenamedKB7: the name the user gave the KB7 is its name in the
// sidebar's entry, with renamed, in "Follow the profile of" and in the rows
// of "What each device does"; without a name the product's, and no renamed.
func TestRenamedKB7(t *testing.T) {
	s, reg, _ := kb7Service(t, writeFolder(t))
	s.SetState(running)
	if e := kb7EntryOf(call(t, s, "state", "")); e["name"] != "KB7" || e["renamed"] != nil {
		t.Fatalf("product: %v", e)
	}
	if err := reg.Rename("kb7", "My board"); err != nil {
		t.Fatal(err)
	}
	if e := kb7EntryOf(call(t, s, "state", "")); e["name"] != "My board" || e["renamed"] != true {
		t.Fatalf("entry: %v", e)
	}
	if list := call(t, s, "settings", "")["followDevices"]; !reflect.DeepEqual(list, []any{map[string]any{"id": "kb7", "name": "My board"}}) {
		t.Fatalf("followDevices: %v", list)
	}
	places := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`)["places"].([]any)
	if len(places) != 1 || places[0].(map[string]any)["name"] != "My board" {
		t.Fatalf("places: %v", places)
	}
}

// TestActiveGameComesFromTheFirstDeviceThatFollows: the KB7 first, then the
// DisplayPad; none while no device follows the game profiles.
func TestActiveGameComesFromTheFirstDeviceThatFollows(t *testing.T) {
	if !reflect.DeepEqual(followOrder, []string{"kb7", "displaypad"}) {
		t.Fatalf("the order is %v", followOrder)
	}
	active := func(s *Service, st supervisor.State) any {
		t.Helper()
		return asJSON(t, s.state(st)).(map[string]any)["activeGame"]
	}
	kb7Game := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 2, Game: "Star Citizen"}}

	// Both follow: the KB7 is asked.
	s, _, _ := kb7Service(t, writeFolder(t))
	s.SetPad(displaypad.Status{Connected: true, Game: "Elite"})
	if got := active(s, kb7Game); !reflect.DeepEqual(got, map[string]any{"device": "kb7", "name": "Star Citizen"}) {
		t.Errorf("both: %v", got)
	}
	// The KB7 on Desktop still answers before the DisplayPad.
	if got := active(s, running); !reflect.DeepEqual(got, map[string]any{"device": "kb7", "name": ""}) {
		t.Errorf("the KB7 on Desktop: %v", got)
	}
	// The KB7 unplugged, at rest or failed: the DisplayPad is asked.
	for name, st := range map[string]supervisor.State{
		"unplugged": waiting,
		"at rest":   {Phase: supervisor.Resting, Run: run.Status{Profile: -1}, Rest: true},
		"failed":    {Phase: supervisor.Failed, Run: run.Status{Profile: -1}, Err: "boom"},
	} {
		if got := active(s, st); !reflect.DeepEqual(got, map[string]any{"device": "displaypad", "name": "Elite"}) {
			t.Errorf("%s: %v", name, got)
		}
	}
	// The DisplayPad on Desktop.
	s.SetPad(displaypad.Status{Connected: true})
	if got := active(s, waiting); !reflect.DeepEqual(got, map[string]any{"device": "displaypad", "name": ""}) {
		t.Errorf("the DisplayPad on Desktop: %v", got)
	}
	// Neither follows.
	s.SetPad(displaypad.Status{BaseCamp: true, Game: "Elite"})
	if got := active(s, waiting); got != nil {
		t.Errorf("no device follows: %v", got)
	}

	// The KB7 off: the DisplayPad, whatever the supervisor still says.
	s, _, _ = kb7Service(t, writeFolder(t), "kb7")
	s.SetPad(displaypad.Status{Connected: true, Game: "Elite"})
	if got := active(s, kb7Game); !reflect.DeepEqual(got, map[string]any{"device": "displaypad", "name": "Elite"}) {
		t.Errorf("the KB7 off: %v", got)
	}
	// The DisplayPad off too: none, also with what its loop reported last.
	s, _, _ = kb7Service(t, writeFolder(t), "kb7", "displaypad")
	s.SetPad(displaypad.Status{Connected: true, Game: "Elite"})
	if got := active(s, kb7Game); got != nil {
		t.Errorf("both off: %v", got)
	}
	// A Commander without modules, as before: the KB7.
	plainService := newService(t, (&fake{}).deps(writeFolder(t)))
	if got := active(plainService, kb7Game); !reflect.DeepEqual(got, map[string]any{"device": "kb7", "name": "Star Citizen"}) {
		t.Errorf("without modules: %v", got)
	}
}
