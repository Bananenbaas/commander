// SPDX-License-Identifier: GPL-2.0-or-later

//go:build pretend

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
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
		want := []string{"razer-toy-keyboard", "razer-toy-mouse", "razer-toy-read-only-mouse"}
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

func TestAPretendBuildWithoutItsSumIsARealCommander(t *testing.T) {
	_, exe := portableFolderIn(t)
	real := standIns(&reached{}, &standInTray{}, "real-")
	for _, c := range []struct {
		sum      string
		portable bool
	}{{"", true}, {"aa", false}} {
		pretendSum = c.sum
		if other := partsThatAre(false, real, outsideFor(exe, c.portable, real)); len(other) != 0 {
			t.Errorf("%+v: other parts %q", c, other)
		}
	}
	pretendSum = ""
}
