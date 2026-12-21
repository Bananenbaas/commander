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
	"time"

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
		cur:                                control.ErrSameFolder,
		cur + string(filepath.Separator):   control.ErrSameFolder,
		sub:                                control.ErrInsideFolder,
		withSettings:                       control.ErrInsideFolder,
		filepath.Join(cur, "gone"):         control.ErrInsideFolder,
		filepath.Join(cur, "kb7-sc.toml"):  control.ErrInsideFolder,
		filepath.Join(t.TempDir(), "gone"): fs.ErrNotExist,
		"relative":                         nil,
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

type restartFake struct {
	events              []string
	launchErr, readyErr error
	undoErr, resumeErr  error
	waited              time.Duration
}

func (f *restartFake) updater() *updater {
	return &updater{exe: `C:\c\commander.exe`, logf: func(string, ...any) {},
		stop: func() { f.events = append(f.events, "stop") },
		launch: func(exe string, args []string) (func(time.Duration) error, error) {
			f.events = append(f.events, "launch "+strings.Join(args, " "))
			if f.launchErr != nil {
				return nil, f.launchErr
			}
			return func(wait time.Duration) error {
				f.waited = wait
				f.events = append(f.events, "wait")
				return f.readyErr
			}, nil
		}}
}

func (f *restartFake) prepare(string) (func() error, error) {
	f.events = append(f.events, "prepare")
	return func() error { f.events = append(f.events, "undo"); return f.undoErr }, nil
}

func (f *restartFake) handover() handover {
	return handover{
		pause:  func() error { f.events = append(f.events, "pause"); return nil },
		resume: func() error { f.events = append(f.events, "resume"); return f.resumeErr },
	}
}

func TestRestartInHandsOverOnceTheNewOneRuns(t *testing.T) {
	f := &restartFake{}
	u := f.updater()
	if err := u.restartIn(`D:\new`, f.prepare, f.handover()); err != nil {
		t.Fatal(err)
	}
	want := []string{"prepare", "pause", "launch D:\\new " + restartedFlag, "wait", "stop"}
	if !reflect.DeepEqual(f.events, want) {
		t.Errorf("events %q, want %q", f.events, want)
	}
	if f.waited != readyWait {
		t.Errorf("waited %v, want %v", f.waited, readyWait)
	}
	if err := u.restartIn(`D:\other`, f.prepare, f.handover()); !errors.Is(err, errUpdateBusy) {
		t.Errorf("a second change while restarting gave %v", err)
	}
}

func TestRestartInNewOneDoesNotStart(t *testing.T) {
	f := &restartFake{launchErr: errors.New("Access is denied.")}
	u := f.updater()
	err := u.restartIn(`D:\new`, f.prepare, f.handover())
	if !errors.Is(err, f.launchErr) || control.FolderReason(err) != control.ReasonRestart {
		t.Fatalf("a failed start gave %v", err)
	}
	want := []string{"prepare", "pause", "launch D:\\new " + restartedFlag, "undo", "resume"}
	if !reflect.DeepEqual(f.events, want) {
		t.Errorf("events %q, want %q", f.events, want)
	}
	if !u.begin() {
		t.Error("the updater stayed busy after a failed restart")
	}
}

func TestRestartInNewOneNeverReports(t *testing.T) {
	f := &restartFake{readyErr: errors.New("the new Commander did not report that it runs in time")}
	u := f.updater()
	err := u.restartIn(`D:\new`, f.prepare, f.handover())
	if !errors.Is(err, f.readyErr) || control.FolderReason(err) != control.ReasonRestart {
		t.Fatalf("a new Commander that never reported gave %v", err)
	}
	want := []string{"prepare", "pause", "launch D:\\new " + restartedFlag, "wait", "undo", "resume"}
	if !reflect.DeepEqual(f.events, want) {
		t.Errorf("events %q, want %q", f.events, want)
	}
}

func TestRestartInFailedRollbackIsUnexpected(t *testing.T) {
	for _, f := range []*restartFake{
		{launchErr: errors.New("no"), undoErr: errors.New("copy stays")},
		{launchErr: errors.New("no"), resumeErr: errors.New("locks taken")},
	} {
		err := f.updater().restartIn(`D:\new`, f.prepare, f.handover())
		if errors.Is(err, control.ErrRestart) || control.FolderReason(err) != control.ReasonUnexpected {
			t.Errorf("a failed rollback gave %v", err)
		}
	}
}

func TestRestartInRefusesEarly(t *testing.T) {
	f := &restartFake{}
	u := f.updater()
	fail := errors.New("no")
	if err := u.restartIn(`D:\new`, func(string) (func() error, error) { return nil, fail }, f.handover()); !errors.Is(err, fail) {
		t.Fatalf("restartIn = %v", err)
	}
	u.exe = ""
	err := u.restartIn(`D:\new`, f.prepare, f.handover())
	if err == nil || control.FolderReason(err) != control.ReasonUnexpected {
		t.Errorf("no program file gave %v", err)
	}
	if len(f.events) != 0 {
		t.Errorf("events %q, want none", f.events)
	}
}

func TestTargetHasSettingsRefusesTheCurrentFolder(t *testing.T) {
	cur := t.TempDir()
	has := targetHasSettings(cur)
	if _, err := has(cur); !errors.Is(err, control.ErrSameFolder) {
		t.Errorf("the current folder gave %v", err)
	}
	if _, err := has(filepath.Join(cur, "sub")); !errors.Is(err, control.ErrInsideFolder) {
		t.Errorf("a folder inside gave %v", err)
	}
	if ok, err := has(t.TempDir()); ok || err != nil {
		t.Errorf("another folder gave %v, %v", ok, err)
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
