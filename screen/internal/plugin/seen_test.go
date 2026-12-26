// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func changedPlugin(t *testing.T) (dir string, store *memStore) {
	t.Helper()
	dir = fakeDir(t, "normal", true)
	store = &memStore{recs: map[string]string{"fake": fingerprintOf(t, dir)}}
	addFile(t, dir, "update.dll")
	return dir, store
}

func startOff(t *testing.T, dir string, store *memStore, off string) (*Manager, *logs) {
	t.Helper()
	m, lg := start(t, dir, Options{Consent: store})
	waitFor(t, "the plugin to be off", lg, func() bool { return info(m, "fake").Off == off })
	return m, lg
}

func unseen(t *testing.T, m *Manager, when, want string) {
	t.Helper()
	if got := info(m, "fake").Unseen; got != want {
		t.Errorf("not seen yet %s: %q, want %q", when, got, want)
	}
}

func seeIt(t *testing.T, m *Manager) {
	t.Helper()
	if err := m.Seen("fake", info(m, "fake").Unseen); err != nil {
		t.Fatal(err)
	}
}

func TestWhyAPluginIsOff(t *testing.T) {
	changedDir, changedStore := changedPlugin(t)
	allowed := fakeDir(t, "normal", true)
	for name, c := range map[string]struct {
		dir    string
		store  *memStore
		status string
		off    string
	}{
		"its files changed":  {changedDir, changedStore, StatusChanged, OffChanged},
		"it needs a new yes": {fakeDir(t, "normal", true), &memStore{}, StatusAsks, OffAsks},
		"never turned on":    {fakeDir(t, "normal", false), &memStore{}, StatusOff, ""},
		"it runs":            {allowed, &memStore{recs: map[string]string{"fake": fingerprintOf(t, allowed)}}, StatusRunning, ""},
	} {
		t.Run(name, func(t *testing.T) {
			m, lg := start(t, c.dir, Options{Consent: c.store})
			waitFor(t, "the status", lg, func() bool { return info(m, "fake").Status == c.status })
			want := ""
			if c.off != "" {
				want = fingerprintOf(t, c.dir)
			}
			if in := info(m, "fake"); in.Off != c.off || in.Unseen != want {
				t.Errorf("off %q, not seen yet %q, want %q and %q", in.Off, in.Unseen, c.off, want)
			}
		})
	}
}

func TestSeenLastsUntilTheFilesChangeAgain(t *testing.T) {
	for off, prepared := range map[string]func(*testing.T) (string, *memStore){
		OffChanged: changedPlugin,
		OffAsks:    func(t *testing.T) (string, *memStore) { return fakeDir(t, "normal", true), &memStore{} },
	} {
		t.Run(off, func(t *testing.T) {
			dir, store := prepared(t)
			m, _ := startOff(t, dir, store, off)
			unseen(t, m, "at first", fingerprintOf(t, dir))
			seeIt(t, m)
			unseen(t, m, "after it was seen", "")
			if in := info(m, "fake"); in.On || in.Off != off {
				t.Errorf("after it was seen: %+v", in)
			}
			m.Refresh()
			unseen(t, m, "after another look at the same files", "")
			m.Close()

			m, _ = startOff(t, dir, store, off)
			unseen(t, m, "after a restart", "")
			addFile(t, dir, "again.dll")
			m.Refresh()
			unseen(t, m, "after another change", fingerprintOf(t, dir))
			seeIt(t, m)
			m.Close()

			addFile(t, dir, "third.dll")
			m, _ = startOff(t, dir, store, off)
			unseen(t, m, "after a change while Commander was closed", fingerprintOf(t, dir))
		})
	}
}

func TestSeenCountsOnlyForTheFilesThatWereShown(t *testing.T) {
	dir, store := changedPlugin(t)
	m, _ := startOff(t, dir, store, OffChanged)
	shown := info(m, "fake").Unseen
	addFile(t, dir, "again.dll")
	m.Refresh()
	before := settingsText(t, dir)
	for _, files := range []string{shown, ""} {
		if err := m.Seen("fake", files); err != nil {
			t.Fatal(err)
		}
	}
	unseen(t, m, "after an answer about older files", fingerprintOf(t, dir))
	if after := settingsText(t, dir); after != before {
		t.Errorf("the file became:\n%s", after)
	}
	if err := m.Seen("other", shown); !errors.Is(err, ErrUnknown) {
		t.Errorf("a plugin that isn't there: %v", err)
	}
}

func TestTurningOnOrOffForgetsWhatWasSeen(t *testing.T) {
	for _, on := range []bool{true, false} {
		dir, store := changedPlugin(t)
		m, _ := startOff(t, dir, store, OffChanged)
		seeIt(t, m)
		if s := settingsText(t, dir); !strings.Contains(s, "seen = ") {
			t.Fatalf("not kept:\n%s", s)
		}
		if err := setOn(m, on, true); err != nil {
			t.Fatal(err)
		}
		if in := info(m, "fake"); in.On != on || in.Off != "" || in.Unseen != "" {
			t.Errorf("turned on %v: %+v", on, in)
		}
		if s := settingsText(t, dir); strings.Contains(s, "seen") {
			t.Errorf("turned on %v, but the file still has it:\n%s", on, s)
		}
	}
}

func TestSeenIsKeptWhenAnOldYesIsTakenOut(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	files := fingerprintOf(t, dir)
	if err := SaveSettings(dir, map[string]Entry{"fake": {On: true, Asked: true, Seen: files}}); err != nil {
		t.Fatal(err)
	}
	m, _ := startOff(t, dir, &memStore{}, OffAsks)
	unseen(t, m, "after the old yes was taken out", "")
	if e, err := LoadSettings(dir); err != nil || e["fake"] != (Entry{On: true, Seen: files}) {
		t.Errorf("settings %+v, %v", e, err)
	}
}

func TestSeenOfFilesThatCannotBeRead(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	files := fingerprintOf(t, dir)
	limit := limitFiles
	limitFiles = 1
	t.Cleanup(func() { limitFiles = limit })
	m, lg := startOff(t, dir, &memStore{}, OffAsks)
	m.Refresh()
	unseen(t, m, "with files that can't be read", noFiles)
	if n := lg.count("its files cannot be fingerprinted"); n != 1 {
		t.Errorf("%d lines in the log, want 1:\n%s", n, lg)
	}
	seeIt(t, m)
	unseen(t, m, "after it was seen", "")
	limitFiles = limit
	m.Refresh()
	unseen(t, m, "once they can be read", files)
	seeIt(t, m)
	m.Close()
	limitFiles = 1
	m, _ = startOff(t, dir, &memStore{}, OffAsks)
	unseen(t, m, "with files that were seen and can't be read now", "")
}

func TestSeenThatCannotBeSaved(t *testing.T) {
	dir, store := changedPlugin(t)
	m, _ := startOff(t, dir, store, OffChanged)
	file := filepath.Join(dir, Folder, SettingsFile)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(file, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := m.Seen("fake", info(m, "fake").Unseen); err == nil {
		t.Error("no error")
	}
	unseen(t, m, "after a save that failed", fingerprintOf(t, dir))
}

func TestTheWindowHearsThatItWasSeen(t *testing.T) {
	dir, store := changedPlugin(t)
	told := make(chan struct{}, 100)
	m, lg := start(t, dir, Options{Consent: store, OnChange: func() { told <- struct{}{} }})
	waitFor(t, "the refusal", lg, func() bool { return info(m, "fake").Off == OffChanged })
	m.mu.Lock()
	r := m.plugins["fake"].latest
	m.mu.Unlock()
	<-r.done
	for len(told) > 0 {
		<-told
	}
	seeIt(t, m)
	if len(told) != 1 {
		t.Errorf("told %d times, want once", len(told))
	}
}
