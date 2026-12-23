// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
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
	"profiles/sc.toml":         "b",
	"displaypad/settings.toml": "c",
	"pictures/one.png":         "d",
	runlock.FileName:           "",
}

type changeFake struct {
	saved []string
	left  map[string]map[string]string
	err   error
	lines []string
	stuck func(path string, waited time.Duration) error
	slept time.Duration
}

func (f *changeFake) remover() remover {
	start := time.Now()
	return remover{
		remove: func(path string) error {
			if f.stuck != nil {
				if err := f.stuck(path, f.slept); err != nil {
					return &fs.PathError{Op: "remove", Path: path, Err: err}
				}
			}
			return os.Remove(path)
		},
		now:   func() time.Time { return start.Add(f.slept) },
		sleep: func(d time.Duration) { f.slept += d },
	}
}

func (f *changeFake) change(cur string, portable bool) folderChange {
	return folderChange{cur: cur, portable: portable, left: f.leftovers(), rm: f.remover(), save: func(dir string) error {
		if f.err != nil {
			return f.err
		}
		f.saved = append(f.saved, dir)
		return nil
	}, logf: func(format string, args ...any) { f.lines = append(f.lines, fmt.Sprintf(format, args...)) }}
}

func (f *changeFake) leftovers() leftovers {
	return leftovers{
		load: func(dir string) (map[string]string, error) { return f.left[dir], nil },
		save: func(dir string, sums map[string]string) error {
			if f.left == nil {
				f.left = map[string]map[string]string{}
			}
			f.left[dir] = sums
			return nil
		},
	}
}

func (f *changeFake) logged(part string) bool {
	return strings.Contains(strings.Join(f.lines, "\n"), part)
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
		"kb7-sc.toml": "a", "profiles/": "", "profiles/sc.toml": "b",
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
	writeTree(t, to, map[string]string{"profiles/desktop.toml": "x"})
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
		t.Errorf("hasSettings with profiles/desktop.toml = %v, %v", has, err)
	}
	for _, other := range []map[string]string{
		{"notes.txt": "", "pictures/a.png": ""},
		{"other.toml": "x"},
		{"profiles/x.toml": "x"},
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
	withSettings := filepath.Join(cur, "profiles")
	writeTree(t, withSettings, map[string]string{"profiles/desktop.toml": "x"})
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

type recordFake struct {
	wrote   []string
	enabled bool
}

func (f *recordFake) record(restarted bool) startRecord {
	note := func(what string) func(string) error {
		return func(dir string) error { f.wrote = append(f.wrote, what+" "+dir); return nil }
	}
	return startRecord{
		exe: "commander.exe", dir: "new", fromArg: true, restarted: restarted,
		forget: note("forget"), saveFolder: note("folder"),
		enabled: func(string) (bool, error) { return f.enabled, nil },
		enable:  func(exe, dir string) error { return note("autostart " + exe)(dir) },
		logf:    func(string, ...any) {},
	}
}

func TestStartRecord(t *testing.T) {
	all := []string{"forget new", "folder new", "autostart commander.exe new"}
	never := func() bool { t.Error("a start nobody waits for reported"); return true }

	f := &recordFake{enabled: true}
	r := f.record(false)
	r.atStart()
	if !reflect.DeepEqual(f.wrote, all) {
		t.Errorf("a normal start wrote %q at the start, want %q", f.wrote, all)
	}
	r.atReady(never)
	if !reflect.DeepEqual(f.wrote, all) {
		t.Errorf("a normal start wrote %q, want %q", f.wrote, all)
	}

	f = &recordFake{enabled: true}
	r = f.record(true)
	r.atStart()
	if len(f.wrote) != 0 {
		t.Errorf("a restarted Commander wrote %q before it reported", f.wrote)
	}
	r.atReady(func() bool {
		if len(f.wrote) != 0 {
			t.Errorf("a restarted Commander wrote %q before it reported", f.wrote)
		}
		return true
	})
	if !reflect.DeepEqual(f.wrote, all) {
		t.Errorf("a restarted Commander wrote %q, want %q", f.wrote, all)
	}

	f = &recordFake{enabled: true}
	r = f.record(true)
	r.atStart()
	r.atReady(func() bool { return false })
	if len(f.wrote) != 0 {
		t.Errorf("a restarted Commander that could not report wrote %q", f.wrote)
	}

	for _, tc := range []struct {
		name string
		set  func(f *recordFake, r *startRecord)
		want []string
	}{
		{"without Start with Windows", func(f *recordFake, r *startRecord) { f.enabled = false }, all[:2]},
		{"without a program file", func(f *recordFake, r *startRecord) { r.exe = "" }, all[:2]},
		{"without a folder argument", func(f *recordFake, r *startRecord) { r.fromArg = false }, all[:1]},
		{"portable", func(f *recordFake, r *startRecord) { r.portable = true }, []string{all[0], all[2]}},
	} {
		f := &recordFake{enabled: true}
		r := f.record(false)
		tc.set(f, &r)
		r.atStart()
		if !reflect.DeepEqual(f.wrote, tc.want) {
			t.Errorf("%s: wrote %q, want %q", tc.name, f.wrote, tc.want)
		}
	}
}

func TestChangeFolderUndoWaitsForFilesInUse(t *testing.T) {
	inUse := []error{fs.ErrPermission}
	if runtime.GOOS == "windows" {
		inUse = append(inUse, errSharingViolation)
	}
	for _, stuck := range inUse {
		cur, to := t.TempDir(), t.TempDir()
		writeTree(t, cur, oldFolder)
		f := &changeFake{stuck: func(path string, waited time.Duration) error {
			if filepath.Base(path) == "sc.toml" && waited < plugin.Grace {
				return stuck
			}
			return nil
		}}
		undo, err := f.change(cur, false).prepare(to)
		if err != nil {
			t.Fatal(err)
		}
		if err := undo(); err != nil {
			t.Errorf("%v for %v made the undo fail: %v", stuck, plugin.Grace, err)
		}
		if got := readTree(t, to); len(got) != 0 {
			t.Errorf("%v: the undo left %v", stuck, got)
		}
	}
}

func TestChangeFolderUndoSharesOneLimit(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	f := &changeFake{stuck: func(path string, _ time.Duration) error {
		if filepath.Base(path) == "kb7-sc.toml" {
			return nil
		}
		return fs.ErrPermission
	}}
	undo, err := f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatal(err)
	}
	if err := undo(); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("files that stay in use gave %v", err)
	}
	if f.slept <= plugin.Grace || f.slept > plugin.Grace+2*time.Second {
		t.Errorf("waited %v in total, want a little longer than %v", f.slept, plugin.Grace)
	}
	if _, err := os.Stat(filepath.Join(to, "kb7-sc.toml")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a free file after the ones in use was not removed: %v", err)
	}

	f.stuck = nil
	if _, err := f.change(cur, false).prepare(to); err != nil {
		t.Errorf("the same folder again: %v", err)
	}
}

func TestChangeFolderUndoFailsAtOnceOnOtherErrors(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	broken := errors.New("the drive is gone")
	f := &changeFake{stuck: func(string, time.Duration) error { return broken }}
	undo, err := f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatal(err)
	}
	if err := undo(); !errors.Is(err, broken) || f.slept != 0 {
		t.Errorf("another error gave %v after %v", err, f.slept)
	}
}

func TestChangeFolderAgainMovesOnlyWhatIsInTheWay(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	f := &changeFake{}
	undo, err := f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatal(err)
	}
	writeTree(t, to, map[string]string{
		"letter.docx": "of another program", "work/plan.txt": "of another program",
		"profiles/desktop.toml": "new", "devices/kb7/ledger.toml": "new",
	})
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	afterFirst := readTree(t, to)
	undo, err = f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatalf("the same folder again: %v", err)
	}
	want := map[string]string{
		"kb7-sc.toml": "a", "profiles/": "", "profiles/sc.toml": "b",
		"displaypad/": "", "displaypad/settings.toml": "c",
		"pictures/": "", "pictures/one.png": "d",
		"letter.docx": "of another program", "work/": "", "work/plan.txt": "of another program",
		"devices/": "", "devices/kb7/": "", "devices/kb7/ledger.toml": "new",
		"leftovers-1/": "", "leftovers-1/profiles/": "", "leftovers-1/profiles/desktop.toml": "new",
	}
	if got := readTree(t, to); !reflect.DeepEqual(got, want) {
		t.Errorf("the folder holds %v, want %v", got, want)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, to); !reflect.DeepEqual(got, afterFirst) {
		t.Errorf("the second undo left %v, want %v", got, afterFirst)
	}
	writeTree(t, cur, map[string]string{"devices/kb7/ledger.toml": "old"})
	if _, err := f.change(cur, false).prepare(to); err != nil {
		t.Errorf("a leftover in the way of the third try: %v", err)
	}
	if got := readTree(t, to)["leftovers-1/devices/kb7/ledger.toml"]; got != "new" {
		t.Errorf("the leftover in the way was not moved aside: %v", readTree(t, to))
	}
}

func TestChangeFolderWithoutLeftoversInTheWayMakesNoFolder(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	f := &changeFake{}
	undo, err := f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatal(err)
	}
	writeTree(t, to, map[string]string{"letter.docx": "of another program"})
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.change(cur, false).prepare(to); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, to); got["letter.docx"] != "of another program" || slices.Contains(slices.Collect(maps.Keys(got)), "leftovers-1/") {
		t.Errorf("the folder holds %v", got)
	}
}

func TestChangeFolderToTheParentLeavesTheCurrentFolderAlone(t *testing.T) {
	to := t.TempDir()
	cur := filepath.Join(to, "Config")
	writeTree(t, cur, oldFolder)
	f := &changeFake{}
	undo, err := f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatal(err)
	}
	writeTree(t, cur, map[string]string{"devices/kb7/ledger.toml": "written during the change", "state.toml": "same"})
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if len(f.left[to]) != 0 {
		t.Errorf("files of the current folder are listed as left: %v", f.left[to])
	}
	before := readTree(t, cur)
	if _, err := f.change(cur, false).prepare(to); err != nil {
		t.Fatalf("the same folder again: %v", err)
	}
	if got := readTree(t, cur); !reflect.DeepEqual(got, before) {
		t.Errorf("the current folder holds %v, want %v", got, before)
	}
	if got := readTree(t, to); got["state.toml"] != "same" || got["devices/kb7/ledger.toml"] != "written during the change" {
		t.Errorf("the copy is not whole: %v", got)
	}
}

type restartFake struct {
	mu                  sync.Mutex
	events              []string
	launchErr, readyErr error
	undoErr, resumeErr  error
	markErr, pauseErr   error
	endErrs             []error
	waited              time.Duration
	lines               []string
}

func (f *restartFake) logf(format string, args ...any) {
	f.mu.Lock()
	f.lines = append(f.lines, fmt.Sprintf(format, args...))
	f.mu.Unlock()
}

func (f *restartFake) event(s string) {
	f.mu.Lock()
	f.events = append(f.events, s)
	f.mu.Unlock()
}

func (f *restartFake) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.events)
}

func (f *restartFake) updater() *updater {
	return &updater{exe: `C:\c\commander.exe`, logf: f.logf,
		stop: func() { f.event("stop") },
		launch: func(exe string, args []string) (*newCommander, error) {
			f.event("launch " + strings.Join(args, " "))
			if f.launchErr != nil {
				return nil, f.launchErr
			}
			return &newCommander{
				ready: func(wait time.Duration) error {
					f.waited = wait
					f.event("wait")
					return f.readyErr
				},
				end: func(time.Duration) error {
					f.event("end")
					f.mu.Lock()
					defer f.mu.Unlock()
					if len(f.endErrs) == 0 {
						return nil
					}
					err := f.endErrs[0]
					f.endErrs = f.endErrs[1:]
					return err
				},
				close: func() { f.event("close") },
			}, nil
		}}
}

func (f *restartFake) prepare(string) (func() error, error) {
	f.event("prepare")
	return func() error { f.event("undo"); return f.undoErr }, nil
}

func (f *restartFake) handover() handover {
	return handover{
		mark: func() (func() error, error) {
			f.event("mark")
			if f.markErr != nil {
				return nil, f.markErr
			}
			return func() error { f.event("unmark"); return nil }, nil
		},
		pause:  func() error { f.event("pause"); return f.pauseErr },
		resume: func() error { f.event("resume"); return f.resumeErr },
	}
}
func TestRestartInHandsOverOnceTheNewOneRuns(t *testing.T) {
	f := &restartFake{}
	u := f.updater()
	if err := u.restartIn(`D:\new`, f.prepare, f.handover()); err != nil {
		t.Fatal(err)
	}
	want := []string{"prepare", "mark", "pause", "launch D:\\new " + restartedFlag, "wait", "close", "unmark", "stop"}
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
	want := []string{"prepare", "mark", "pause", "launch D:\\new " + restartedFlag, "undo", "resume", "unmark"}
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
	want := []string{"prepare", "mark", "pause", "launch D:\\new " + restartedFlag, "wait", "end", "close", "undo", "resume", "unmark"}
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
	has := targetHasSettings(cur, leftovers{})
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

func TestChangeFolderUndoKeepsWhatItDidNotCopy(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	writeTree(t, to, map[string]string{"notes.txt": "mine", "pictures/own.png": "own"})
	f := &changeFake{}
	undo, err := f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatal(err)
	}
	writeTree(t, to, map[string]string{
		"profiles/sc.toml":        "rewritten",
		"profiles/desktop.toml":   "new",
		"devices/kb7/ledger.toml": "new",
		"pictures/cached.png":     "new",
	})
	if err := undo(); err != nil {
		t.Fatalf("files the new Commander wrote made the undo fail: %v", err)
	}
	for _, rel := range []string{"profiles/desktop.toml", "devices/kb7/ledger.toml", "pictures/cached.png"} {
		if !f.logged(filepath.FromSlash(rel) + " stays in") {
			t.Errorf("the log does not name %s: %q", rel, f.lines)
		}
	}
	want := map[string]string{
		"notes.txt": "mine", "pictures/": "", "pictures/own.png": "own", "pictures/cached.png": "new",
		"profiles/": "", "profiles/desktop.toml": "new", "devices/": "", "devices/kb7/": "", "devices/kb7/ledger.toml": "new",
	}
	if got := readTree(t, to); !reflect.DeepEqual(got, want) {
		t.Errorf("the undo left %v, want %v", got, want)
	}
	if !reflect.DeepEqual(f.saved, []string{to, cur}) {
		t.Errorf("saved %v", f.saved)
	}
}

func TestChangeFolderSameFolderAgainAfterLeftovers(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	writeTree(t, to, map[string]string{"notes.txt": "mine"})
	f := &changeFake{}
	undo, err := f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatal(err)
	}
	writeTree(t, to, map[string]string{"profiles/desktop.toml": "new", "devices/kb7/ledger.toml": "new"})
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if has, err := targetHasSettings(cur, f.leftovers())(to); err != nil || has {
		t.Fatalf("what the new Commander left counts as settings: %v, %v", has, err)
	}
	afterFirst := readTree(t, to)

	writeTree(t, cur, map[string]string{"devices/kb7/ledger.toml": "old"})
	undo, err = f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatalf("the same folder again: %v", err)
	}
	want := map[string]string{
		"kb7-sc.toml": "a", "profiles/": "", "profiles/sc.toml": "b",
		"displaypad/": "", "displaypad/settings.toml": "c",
		"pictures/": "", "pictures/one.png": "d", "notes.txt": "mine",
		"devices/": "", "devices/kb7/": "", "devices/kb7/ledger.toml": "old",
		"leftovers-1/": "", "leftovers-1/profiles/": "", "leftovers-1/profiles/desktop.toml": "new",
		"leftovers-1/devices/": "", "leftovers-1/devices/kb7/": "", "leftovers-1/devices/kb7/ledger.toml": "new",
	}
	if got := readTree(t, to); !reflect.DeepEqual(got, want) {
		t.Errorf("the folder holds %v, want %v", got, want)
	}
	if len(f.left[to]) != 0 {
		t.Errorf("still listed as left: %v", f.left[to])
	}

	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, to); !reflect.DeepEqual(got, afterFirst) {
		t.Errorf("the second undo left %v, want %v", got, afterFirst)
	}
	if _, err := f.change(cur, false).prepare(to); err != nil {
		t.Errorf("a third time: %v", err)
	}
}

func TestChangeFolderSecondUndoKeepsNewerLeftovers(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	f := &changeFake{}
	for _, body := range []string{"first", "second", "third"} {
		undo, err := f.change(cur, false).prepare(to)
		if err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		writeTree(t, to, map[string]string{"profiles/desktop.toml": body})
		if err := undo(); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
	}
	want := map[string]string{
		"profiles/": "", "profiles/desktop.toml": "third",
		"leftovers-1/": "", "leftovers-1/profiles/": "", "leftovers-1/profiles/desktop.toml": "first",
		"leftovers-2/": "", "leftovers-2/profiles/": "", "leftovers-2/profiles/desktop.toml": "second",
	}
	if got := readTree(t, to); !reflect.DeepEqual(got, want) {
		t.Errorf("the folder holds %v, want %v", got, want)
	}
}

func TestChangeFolderLeftoverChangedByTheUserCounts(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	f := &changeFake{}
	undo, err := f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatal(err)
	}
	writeTree(t, to, map[string]string{"profiles/desktop.toml": "new"})
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	writeTree(t, to, map[string]string{"profiles/desktop.toml": "from the user"})
	before := readTree(t, to)
	if has, err := targetHasSettings(cur, f.leftovers())(to); err != nil || !has {
		t.Fatalf("settings of the user do not count: %v, %v", has, err)
	}
	if _, err := f.change(cur, false).prepare(to); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, to); !reflect.DeepEqual(got, before) {
		t.Errorf("the folder of the user changed: %v", got)
	}
}

func TestChangeFolderClashListsNothingAsLeft(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	writeTree(t, to, map[string]string{"pictures/one.png": "theirs", "notes.txt": "mine"})
	f := &changeFake{}
	for range 2 {
		if _, err := f.change(cur, false).prepare(to); !errors.Is(err, fs.ErrExist) {
			t.Fatalf("a clash gave %v", err)
		}
	}
	if len(f.left[to]) != 0 {
		t.Errorf("files of the user are listed as left: %v", f.left[to])
	}
}

func TestChangeFolderUndoFailures(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, oldFolder)
	f := &changeFake{}
	undo, err := f.change(cur, false).prepare(to)
	if err != nil {
		t.Fatal(err)
	}
	f.err = errors.New("the settings are read only")
	if err := undo(); !errors.Is(err, f.err) {
		t.Errorf("a folder that is not remembered again gave %v", err)
	}

	f.err = nil
	if undo, err = f.change(cur, false).prepare(to); err != nil {
		t.Fatal(err)
	}
	stuck := filepath.Join(to, "pictures", "one.png")
	if err := os.Remove(stuck); err != nil {
		t.Fatal(err)
	}
	writeTree(t, to, map[string]string{"pictures/one.png/inside.txt": "x"})
	if err := undo(); err == nil {
		t.Error("a copied file that cannot be removed gave no error")
	}
	if got := readTree(t, to); got["pictures/one.png/inside.txt"] != "x" {
		t.Errorf("the undo removed a file it did not copy: %v", got)
	}
}

func TestRestartInKeepsTheDevicesOffWhileTheNewOneRuns(t *testing.T) {
	retry := endRetry
	endRetry = 100 * time.Millisecond
	t.Cleanup(func() { endRetry = retry })
	stuck := errors.New("Access is denied.")
	f := &restartFake{readyErr: errors.New("the wait failed"), endErrs: []error{stuck, stuck}}
	u := f.updater()
	err := u.restartIn(`D:\new`, f.prepare, f.handover())
	if !errors.Is(err, control.ErrRollback) || control.FolderReason(err) != control.ReasonUnexpected {
		t.Fatalf("a new Commander that cannot be ended gave %v", err)
	}
	for _, e := range f.seen() {
		if e == "undo" || e == "resume" || e == "unmark" {
			t.Fatalf("%s while the new Commander still runs: %q", e, f.seen())
		}
	}
	f.mu.Lock()
	log := strings.Join(f.lines, "\n")
	f.mu.Unlock()
	if !strings.Contains(log, "Access is denied.") {
		t.Error("the log does not say that the new Commander could not be ended")
	}
	if err := u.restartIn(`D:\other`, f.prepare, f.handover()); !errors.Is(err, errUpdateBusy) {
		t.Errorf("another change meanwhile gave %v", err)
	}
	want := []string{"prepare", "mark", "pause", "launch D:\\new " + restartedFlag, "wait",
		"end", "end", "end", "close", "undo", "resume", "unmark"}
	for deadline := time.Now().Add(10 * time.Second); len(f.seen()) < len(want) && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if got := f.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("events %q, want %q", got, want)
	}
	for deadline := time.Now().Add(10 * time.Second); !u.begin(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the updater stayed busy after the new Commander was gone")
		}
	}
}

func TestRestartInWithoutTheMarkPausesNothing(t *testing.T) {
	f := &restartFake{markErr: errors.New("no mark")}
	err := f.updater().restartIn(`D:\new`, f.prepare, f.handover())
	if !errors.Is(err, f.markErr) || control.FolderReason(err) != control.ReasonRestart {
		t.Fatalf("restartIn = %v", err)
	}
	if want := []string{"prepare", "mark", "undo"}; !reflect.DeepEqual(f.events, want) {
		t.Errorf("events %q, want %q", f.events, want)
	}
}

func TestRestartInPauseFails(t *testing.T) {
	f := &restartFake{pauseErr: errors.New("a lock stays held")}
	err := f.updater().restartIn(`D:\new`, f.prepare, f.handover())
	if !errors.Is(err, f.pauseErr) || control.FolderReason(err) != control.ReasonRestart {
		t.Fatalf("restartIn = %v", err)
	}
	if want := []string{"prepare", "mark", "pause", "undo", "resume", "unmark"}; !reflect.DeepEqual(f.events, want) {
		t.Errorf("events %q, want %q", f.events, want)
	}
}

type fakeSup struct{ closed *int }

func (f fakeSup) Close() error { *f.closed++; return nil }

func TestStartUnlessSwitching(t *testing.T) {
	held := fmt.Errorf("held: %w", runlock.ErrUserHeld)
	for _, tc := range []struct {
		name                string
		restarted, switched bool
		startErr, want      error
		closed              int
	}{
		{name: "no switch"},
		{name: "no switch, held", startErr: held, want: held},
		{name: "a switch, the locks were free", switched: true, want: errSwitching, closed: 1},
		{name: "a switch, held", switched: true, startErr: held, want: errSwitching},
		{name: "the new Commander", restarted: true, switched: true},
		{name: "the new Commander, held", restarted: true, switched: true, startErr: held, want: held},
	} {
		closed := 0
		_, err := startUnlessSwitching(tc.restarted, func() bool { return tc.switched },
			func() (fakeSup, error) { return fakeSup{&closed}, tc.startErr })
		if !errors.Is(err, tc.want) || closed != tc.closed {
			t.Errorf("%s: %v, closed %d times; want %v, %d", tc.name, err, closed, tc.want, tc.closed)
		}
	}
}

func TestTakeLocksWithin(t *testing.T) {
	calls := 0
	err := takeLocksWithin(func() error {
		if calls++; calls < 3 {
			return runlock.ErrUserHeld
		}
		return nil
	}, 10*time.Second)
	if err != nil || calls != 3 {
		t.Errorf("held then free: %v after %d calls", err, calls)
	}
	calls = 0
	broken := errors.New("broken")
	if err := takeLocksWithin(func() error { calls++; return broken }, 10*time.Second); !errors.Is(err, broken) || calls != 1 {
		t.Errorf("another error: %v after %d calls", err, calls)
	}
	if err := takeLocksWithin(func() error { return runlock.ErrUserHeld }, 0); !errors.Is(err, runlock.ErrUserHeld) {
		t.Errorf("always held: %v", err)
	}
}
