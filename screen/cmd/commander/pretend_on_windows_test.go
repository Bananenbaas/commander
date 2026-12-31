// SPDX-License-Identifier: GPL-2.0-or-later

//go:build pretend

package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/pipe"
)

const realUserLock = `Local\Commander-KB7`

func TestAPretendCommanderReachesNothingReal(t *testing.T) {
	if !inItsOwnProcess(t) {
		return
	}
	if got := loadedLibraries(); len(got) != 0 {
		t.Errorf("before the start: %q", got)
	}
	dir, exe := portableFolderIn(t)
	pretendSum = "aa"
	program := os.Getenv("COMMANDER_PRETEND_EXE")
	if program != "" {
		if !strings.HasPrefix(filepath.Base(program), "pretend") {
			t.Fatalf("%s isn't the pretend program", program)
		}
		content := read(t, program)
		pretendSum = sumOf(content)
		write(t, beside(exe, "commander-devices-pretend.exe"), content)
	}
	before, err := switchMarked(realUserLock)
	if err != nil {
		t.Fatal(err)
	}
	w := beginWholeStart(t, dir, exe)
	during, err := switchMarked(realUserLock)
	if err != nil || during != before {
		t.Errorf("the lock of every Commander: %v before and %v now, %v", before, during, err)
	}

	var state struct {
		Version string
		Devices []struct {
			ID        string
			Connected bool
		}
		Modules []struct{ ID string }
	}
	devices := func() (ids []string) {
		state.Devices = nil
		if err := json.Unmarshal([]byte(w.asks("state", "null")), &state); err != nil {
			t.Fatal(err)
		}
		for _, d := range state.Devices {
			if d.Connected {
				ids = append(ids, d.ID)
			}
		}
		slices.Sort(ids)
		return ids
	}
	if program == "" {
		waitFor(t, "the file is missing", func() bool { return w.c.guests.Missing() == "commander-devices-pretend.exe" })
		if got := devices(); len(state.Devices)+len(state.Modules) != 0 {
			t.Errorf("without the program: %q, %+v", got, state)
		}
	} else {
		want := []string{"nzxt-toy-large-controller", "razer-toy-keyboard", "razer-toy-mouse", "razer-toy-read-only-mouse"}
		waitFor(t, "the pretend devices are there", func() bool { return slices.Equal(devices(), want) })
		if len(state.Devices) != len(want) {
			t.Errorf("more than the pretend devices: %+v", state.Devices)
		}
	}
	tip, said := w.icon.shown()
	t.Logf("the icon says %q and %q, and its menu %q", tip, said, w.icon.labels())
	t.Logf("the state: %s", w.asks("state", "null"))

	answers := w.usesEverything()
	for call, want := range map[string]string{
		"saveSettings {\"startWithWindows\":true}":  "error: saveSettings: " + logReason,
		"saveSettings {\"startWithWindows\":false}": "error: saveSettings: " + logReason,
		"fetchFile null":                                   "error: fetchFile: " + logReason,
		"checkPluginUpdates null":                          "error: Could not check for plugin updates. Try again later.",
		"checkUpdate null":                                 "error: checkUpdate: " + errDevBuild.Error(),
		"service {\"device\":\"g703\"}":                    `{"error":"Not available.","ok":false}`,
		"switchService {\"device\":\"g703\",\"on\":false}": `{"error":"Not available.","ok":false}`,
	} {
		if answers[call] != want {
			t.Errorf("%s: %s, want %s", call, answers[call], want)
		}
	}
	_, said = w.icon.shown()
	if !slices.Contains(said, "Commander update: This is a development build of Commander ("+version+"), so it doesn't check for updates.") {
		t.Errorf("Check now in the menu said %q", said)
	}
	if got := w.boxes.with(""); !slices.Equal(got, []string{"Could not change Start with Windows. " + logReason}) {
		t.Errorf("the boxes: %q", got)
	}
	if !strings.Contains(w.log(), "Start with Windows not changed: "+errPretend.Error()) {
		t.Error("the log doesn't say why Start with Windows stays")
	}
	w.quits()

	if all := w.r.all(); len(all) != 0 {
		t.Errorf("reached: %q", all)
	}
	if got := loadedLibraries(); len(got) != 0 {
		t.Errorf("the libraries of USB or sound are loaded: %q", got)
	}
	if h, err := windows.LoadLibraryEx("hid.dll", 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32); err != nil || !isLoaded("hid.dll") {
		t.Errorf("a loaded library isn't seen: %v, %v", h, err)
	}
	w.wroteOnlyBesideItself()
	if t.Failed() {
		t.Logf("the log:\n%s", w.log())
	}
}

func filesIn(t *testing.T, dirs ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				out[path] = "a folder"
				return err
			}
			out[path] = read(t, path)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestATestVersionNeverGetsWhatIsReal(t *testing.T) {
	_, exe := portableFolderIn(t)
	real := standIns(&reached{}, &standInTray{}, "real-")
	defer func() { pretendSum = "" }()
	for _, c := range []struct {
		exe, sum string
		portable bool
	}{{exe, "", true}, {exe, "aa", false}, {"", "aa", true}} {
		pretendSum = c.sum
		got, mayStart := outsideFor(c.exe, c.portable, real)
		if other := partsThatAre(false, outside{}, got); mayStart || len(other) != 0 {
			t.Errorf("%+v: it may start: %v, and has %q", c, mayStart, other)
		}
	}
	pretendSum = "aa"
	got, mayStart := outsideFor(exe, true, real)
	if same := partsThatAre(true, real, got); !mayStart || !slices.Equal(same, []string{"tray"}) {
		t.Errorf("on its own: it may start: %v, and has the real %q", mayStart, same)
	}
}

func TestATestVersionOpensItsWindow(t *testing.T) {
	if !inItsOwnProcess(t) {
		return
	}
	dir, exe := portableFolderIn(t)
	w := newWholeStart(t, dir, exe)
	pipeName, err := pipe.NewName()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(windowPipeEnv, pipeName)
	pretendSum = "aa"
	commander(w.c, []string{"--window"})
	if said := read(t, filepath.Join(dir, portableFolder, portableOwn, "window.log")); !strings.Contains(said, "Commander "+version+" window starts") {
		t.Errorf("the log of the window: %s", said)
	}
	if got := w.r.all(); len(got) != 0 {
		t.Errorf("reached: %q", got)
	}
	w.wroteOnlyBesideItself()
}

func TestATestVersionKnowsNoSavedFolder(t *testing.T) {
	useSettings(t)
	if err := appdata.SaveFolder(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if got, err := savedFolder(); got != "" || err != errNoFolder {
		t.Errorf("%q, %v", got, err)
	}
}

func TestATestVersionStartsOnlyOnItsOwn(t *testing.T) {
	if !inItsOwnProcess(t) {
		return
	}
	defer func() { pretendSum = "" }()
	for _, c := range []struct {
		name     string
		args     []string
		noFolder bool
		noSum    bool
		noExe    bool
		isThere  bool
	}{
		{name: "without its folder", noFolder: true},
		{name: "with another folder", args: []string{"another"}},
		{name: "with two folders", args: []string{"another", "one more"}},
		{name: "with an unknown argument", args: []string{"--unknown"}},
		{name: "without its sum", noSum: true},
		{name: "without its own path", noExe: true},
		{name: "in the folder of the installed one", isThere: true},
		{name: "as a setup", args: []string{setupFlag, "another"}},
		{name: "as a setup without a folder", args: []string{setupFlag}},
		{name: "as a switch of a service", args: []string{serviceFlag}},
		{name: "as a window without its folder", args: []string{"--window"}, noFolder: true},
		{name: "as a window without its sum", args: []string{"--window"}, noSum: true},
		{name: "after an update without its folder", args: []string{updatedFlag, "v0.1.0"}, noFolder: true},
		{name: "after a change of folder without its folder", args: []string{restartedFlag}, noFolder: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, exe := portableFolderIn(t)
			w := newWholeStart(t, dir, exe)
			saved, another := t.TempDir(), t.TempDir()
			if err := appdata.SaveFolder(saved); err != nil {
				t.Fatal(err)
			}
			pipeName, err := pipe.NewName()
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv(windowPipeEnv, pipeName)
			pretendSum = "aa"
			if c.noSum {
				pretendSum = ""
			}
			if c.noFolder {
				if err := os.Remove(filepath.Join(dir, portableFolder)); err != nil {
					t.Fatal(err)
				}
			}
			if c.noExe {
				w.c.self = func() (string, error) { return "", errStandIn }
			}
			if c.isThere {
				putInstallLocation(t, uninstallKey, dir)
			}
			args := slices.Clone(c.args)
			for i, a := range args {
				if a == "another" {
					args[i] = another
				}
			}
			all := []string{dir, saved, another, os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")}
			before := filesIn(t, all...)

			go func() { w.code <- commander(w.c, args) }()
			select {
			case code := <-w.code:
				if code != 1 {
					t.Errorf("it ended with %d", code)
				}
			case <-w.icon.begins:
				t.Error("it started")
				w.usesEverything()
				w.quits()
			case <-time.After(30 * time.Second):
				t.Fatal("no end within 30 s")
			}
			if got := w.r.all(); len(got) != 0 {
				t.Errorf("reached: %q", got)
			}
			if got := w.boxes.with(""); len(got) != 0 {
				t.Errorf("the boxes: %q", got)
			}
			after := filesIn(t, all...)
			for path, content := range after {
				if was, isOld := before[path]; !isOld || was != content {
					t.Errorf("wrote %s", path)
				}
			}
			for path := range before {
				if _, stays := after[path]; !stays {
					t.Errorf("removed %s", path)
				}
			}
		})
	}
}
