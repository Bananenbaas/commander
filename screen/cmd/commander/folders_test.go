// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
)

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			if rel != "." {
				out[filepath.ToSlash(rel)+"/"] = ""
			}
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var oldFolder = map[string]string{
	"kb7-sc.toml":              "a",
	"games/sc.toml":            "b",
	"displaypad/settings.toml": "c",
	"pictures/one.png":         "d",
	runlock.FileName:           "",
}

type changeFake struct {
	saved []string
	err   error
	lines []string
}

func (f *changeFake) change(cur string, portable bool) folderChange {
	return folderChange{cur: cur, portable: portable, save: func(dir string) error {
		if f.err != nil {
			return f.err
		}
		f.saved = append(f.saved, dir)
		return nil
	}, logf: func(format string, args ...any) { f.lines = append(f.lines, format) }}
}

func TestChangeFolderCopiesIntoAFolderWithoutSettings(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	writeTree(t, to, map[string]string{"notes.txt": "mine"})
	before := readTree(t, cur)
	f := &changeFake{}
	if _, err := f.change(cur, false).prepare(to); err != nil {
		t.Fatal(err)
	}
	got := readTree(t, to)
	want := map[string]string{
		"kb7-sc.toml": "a", "games/": "", "games/sc.toml": "b",
		"displaypad/": "", "displaypad/settings.toml": "c",
		"pictures/": "", "pictures/one.png": "d", "notes.txt": "mine",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the new folder holds %v, want %v", got, want)
	}
	if !reflect.DeepEqual(readTree(t, cur), before) {
		t.Error("the old folder changed")
	}
	if !reflect.DeepEqual(f.saved, []string{to}) {
		t.Errorf("saved %v", f.saved)
	}
}

func TestChangeFolderUsesExistingSettings(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	writeTree(t, to, map[string]string{"games/desktop.toml": "x"})
	before := readTree(t, to)
	f := &changeFake{}
	if _, err := f.change(cur, false).prepare(to); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(readTree(t, to), before) {
		t.Errorf("the new folder changed: %v", readTree(t, to))
	}
	if !reflect.DeepEqual(f.saved, []string{to}) {
		t.Errorf("saved %v", f.saved)
	}
	if has, err := hasSettings(to); err != nil || !has {
		t.Errorf("hasSettings with games/desktop.toml = %v, %v", has, err)
	}
	for _, other := range []map[string]string{
		{"notes.txt": "", "pictures/a.png": ""},
		{"other.toml": "x"},
		{"games/x.toml": "x"},
		{"displaypad/settings.toml": "x"},
	} {
		dir := t.TempDir()
		writeTree(t, dir, other)
		if has, err := hasSettings(dir); err != nil || has {
			t.Errorf("hasSettings(%v) = %v, %v", other, has, err)
		}
	}
	asDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(asDir, mainSettingsFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if has, err := hasSettings(asDir); err != nil || has {
		t.Errorf("hasSettings with a folder named desktop.toml = %v, %v", has, err)
	}
	if _, err := hasSettings(filepath.Join(cur, "gone")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("hasSettings of a missing folder gave %v", err)
	}
}

func TestChangeFolderClashFailsAndLeavesBoth(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	writeTree(t, to, map[string]string{"pictures/one.png": "theirs", "notes.txt": "mine"})
	beforeCur, beforeTo := readTree(t, cur), readTree(t, to)
	f := &changeFake{}
	_, err := f.change(cur, false).prepare(to)
	if !errors.Is(err, fs.ErrExist) || control.FolderReason(err) != control.ReasonExists {
		t.Fatalf("a clash gave %v", err)
	}
	if !reflect.DeepEqual(readTree(t, cur), beforeCur) || !reflect.DeepEqual(readTree(t, to), beforeTo) {
		t.Errorf("a clash changed a folder: %v", readTree(t, to))
	}
	if len(f.saved) != 0 {
		t.Errorf("a clash saved %v", f.saved)
	}
}

func TestChangeFolderSaveFailureUndoesTheCopy(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	writeTree(t, to, map[string]string{"notes.txt": "mine"})
	beforeTo := readTree(t, to)
	full := errors.New("the disk is full")
	f := &changeFake{err: full}
	if _, err := f.change(cur, false).prepare(to); !errors.Is(err, full) {
		t.Fatalf("a failed save gave %v", err)
	}
	if !reflect.DeepEqual(readTree(t, to), beforeTo) {
		t.Errorf("a failed save left %v", readTree(t, to))
	}
}

func TestChangeFolderRefuses(t *testing.T) {
	cur := t.TempDir()
	writeTree(t, cur, oldFolder)
	sub := filepath.Join(cur, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	withSettings := filepath.Join(cur, "games")
	writeTree(t, withSettings, map[string]string{"games/desktop.toml": "x"})
	f := &changeFake{}
	for to, want := range map[string]error{
		cur:                               control.ErrSameFolder,
		cur + string(filepath.Separator):  control.ErrSameFolder,
		sub:                               control.ErrInsideFolder,
		withSettings:                      control.ErrInsideFolder,
		filepath.Join(cur, "gone"):        control.ErrInsideFolder,
		filepath.Join(cur, "kb7-sc.toml"): control.ErrInsideFolder,
		filepath.Join(t.TempDir(), "gone"): fs.ErrNotExist,
		"relative":                        nil,
	} {
		_, err := f.change(cur, false).prepare(to)
		if err == nil || (want != nil && !errors.Is(err, want)) {
			t.Errorf("prepare(%q) = %v, want %v", to, err, want)
		}
	}
	if len(f.saved) != 0 {
		t.Errorf("saved %v", f.saved)
	}
	if _, err := os.Stat(filepath.Join(sub, "kb7-sc.toml")); !os.IsNotExist(err) {
		t.Errorf("copied into a folder inside the old one: %v", err)
	}
}

func TestChangeFolderPortable(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	writeTree(t, cur, map[string]string{"commander/settings.toml": "own", "commander/commander.log": "log"})
	f := &changeFake{}
	if _, err := f.change(cur, true).prepare(to); err != nil {
		t.Fatal(err)
	}
	var names []string
	for k := range readTree(t, to) {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, n := range names {
		if strings.HasPrefix(n, "commander/") {
			t.Errorf("copied Commander's own file %s", n)
		}
	}
	if len(f.saved) != 0 {
		t.Errorf("a portable Commander saved %v", f.saved)
	}
}

func TestChangeFolderUndoRemembersTheOldFolder(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	beforeTo := readTree(t, to)
	f := &changeFake{}
	undo, err := f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatal(err)
	}
	undo()
	if !reflect.DeepEqual(readTree(t, to), beforeTo) {
		t.Errorf("the undo left %v", readTree(t, to))
	}
	if !reflect.DeepEqual(f.saved, []string{to, cur}) {
		t.Errorf("saved %v", f.saved)
	}
}

func TestRestartIn(t *testing.T) {
	var started [][]string
	stopped, undone := 0, 0
	var startErr error
	u := &updater{exe: `C:\c\commander.exe`, logf: func(string, ...any) {}, stop: func() { stopped++ },
		start: func(exe string, args []string) error { started = append(started, args); return startErr }}
	prepared := func(string) (func(), error) { return func() { undone++ }, nil }
	fail := errors.New("no")
	if err := u.restartIn(`D:\new`, func(string) (func(), error) { return nil, fail }); !errors.Is(err, fail) {
		t.Fatalf("restartIn = %v", err)
	}
	if stopped != 0 || len(started) != 0 {
		t.Fatal("a failed change stopped or started Commander")
	}
	startErr = errors.New("Access is denied.")
	err := u.restartIn(`D:\new`, prepared)
	if !errors.Is(err, startErr) || control.FolderReason(err) != control.ReasonRestart {
		t.Fatalf("a failed start gave %v", err)
	}
	if stopped != 0 || undone != 1 {
		t.Fatalf("a failed start: stopped %d, undone %d", stopped, undone)
	}
	startErr = nil
	started = nil
	if err := u.restartIn(`D:\new`, prepared); err != nil {
		t.Fatal(err)
	}
	if stopped != 1 || undone != 1 {
		t.Fatalf("stopped %d times, undone %d", stopped, undone)
	}
	if !reflect.DeepEqual(started, [][]string{{`D:\new`, restartedFlag}}) {
		t.Errorf("started %v", started)
	}
	if err := u.restartIn(`D:\other`, prepared); !errors.Is(err, errUpdateBusy) {
		t.Errorf("a second change while restarting gave %v", err)
	}
}

func TestParseRestarted(t *testing.T) {
	never := func() (string, error) { return "", errors.New("not read") }
	st, err := parseStart([]string{`D:\new`, restartedFlag}, "", never)
	if err != nil || !st.restarted || st.dir != `D:\new` || !st.fromArg {
		t.Errorf("parseStart = %+v, %v", st, err)
	}
	for _, bad := range [][]string{{`D:\new`, restartedFlag, restartedFlag}, {restartedFlag, "--window"}} {
		if _, err := parseStart(bad, "", never); !errors.Is(err, errBadArgs) {
			t.Errorf("parseStart(%v) = %v", bad, err)
		}
	}
}