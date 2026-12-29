// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func dirArgs(t *testing.T, dir string) string {
	t.Helper()
	b, err := json.Marshal(map[string]string{"dir": dir})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestChangeLogFolderCall(t *testing.T) {
	f := &fake{}
	d := f.deps(writeFolder(t))
	to := t.TempDir()
	var asked []string
	fail := errors.New("open the folder: Access is denied.")
	var setErr error
	d.SetLogFolder = func(dir string) (string, error) {
		asked = append(asked, dir)
		if setErr != nil {
			return "", setErr
		}
		return filepath.Join(dir, "commander.log"), nil
	}
	s := newService(t, d)
	m := call(t, s, "changeLogFolder", dirArgs(t, to))
	want := filepath.Join(to, "commander.log")
	if m["logPath"] != want || len(asked) != 1 || asked[0] != to {
		t.Fatalf("logPath %v, asked %v", m["logPath"], asked)
	}
	if m := call(t, s, "settings", ""); m["logPath"] != want {
		t.Errorf("settings say %v after the change", m["logPath"])
	}
	if _, err := s.Handle(context.Background(), "openLog", nil); err != nil || f.opened[len(f.opened)-1] != want {
		t.Errorf("openLog opened %v, %v", f.opened, err)
	}

	setErr = fail
	_, err := s.Handle(context.Background(), "changeLogFolder", json.RawMessage(dirArgs(t, t.TempDir())))
	if !errors.Is(err, fail) || !strings.HasPrefix(err.Error(), "changeLogFolder: ") {
		t.Fatalf("a failed change gave %v", err)
	}
	if m := call(t, s, "settings", ""); m["logPath"] != want {
		t.Errorf("a failed change moved the log to %v", m["logPath"])
	}
	for _, bad := range []string{`{}`, `{"dir":"relative"}`, `[1]`} {
		if _, err := s.Handle(context.Background(), "changeLogFolder", json.RawMessage(bad)); err == nil {
			t.Errorf("changeLogFolder took %s", bad)
		}
	}
}

func TestChangeFolderCalls(t *testing.T) {
	f := &fake{}
	d := f.deps(writeFolder(t))
	to := t.TempDir()
	has := true
	var changed []string
	fail := errors.New("sc.toml is already in this folder")
	var changeErr error
	d.FolderHasSettings = func(dir string) (bool, error) { return has, nil }
	d.ChangeFolder = func(dir string) error {
		if changeErr != nil {
			return changeErr
		}
		changed = append(changed, dir)
		return nil
	}
	s := newService(t, d)
	if m := call(t, s, "folderInfo", dirArgs(t, to)); m["hasSettings"] != true || m["dir"] != to {
		t.Errorf("folderInfo = %v", m)
	}
	has = false
	if m := call(t, s, "folderInfo", dirArgs(t, to)); m["hasSettings"] != false {
		t.Errorf("folderInfo = %v", m)
	}
	if m := call(t, s, "changeFolder", dirArgs(t, to)); m["ok"] != true || len(changed) != 1 || changed[0] != to {
		t.Errorf("changeFolder = %v, changed %v", m, changed)
	}
	changeErr = fail
	if _, err := s.Handle(context.Background(), "changeFolder", json.RawMessage(dirArgs(t, to))); !errors.Is(err, fail) {
		t.Errorf("a failed change gave %v", err)
	}
	if len(changed) != 1 {
		t.Errorf("changed %v", changed)
	}
}

func TestFolderCallsWithoutDeps(t *testing.T) {
	f := &fake{}
	d := f.deps(writeFolder(t))
	var lines []string
	d.Logf = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	s := newService(t, d)
	for _, c := range []string{"folderInfo", "changeFolder", "changeLogFolder"} {
		_, err := s.Handle(context.Background(), c, json.RawMessage(dirArgs(t, t.TempDir())))
		if err == nil || err.Error() != c+": "+ReasonUnexpected {
			t.Errorf("%s without its function gave %v", c, err)
		}
	}
	d.FolderHasSettings = func(string) (bool, error) { return false, nil }
	d.ChangeFolder = func(string) error { return nil }
	d.SetLogFolder = func(string) (string, error) { return "", nil }
	s = newService(t, d)
	for _, c := range []string{"folderInfo", "changeFolder", "changeLogFolder"} {
		_, err := s.Handle(context.Background(), c, json.RawMessage(`{"dir":"relative"}`))
		if err == nil || err.Error() != c+": "+ReasonUnexpected {
			t.Errorf("%s with a bad argument gave %v", c, err)
		}
	}
	log := strings.Join(lines, "\n")
	for _, want := range []string{"changeFolder: changing the folder is not available", "changeFolder: no full path of a folder"} {
		if !strings.Contains(log, want) {
			t.Errorf("logged %q, without %q", lines, want)
		}
	}
}

func TestFolderReasons(t *testing.T) {
	path := func(err error) error { return &fs.PathError{Op: "open", Path: `D:\x\games`, Err: err} }
	cases := []struct {
		err  error
		want string
	}{
		{path(fs.ErrPermission), ReasonDenied},
		{path(fs.ErrNotExist), ReasonGone},
		{path(fs.ErrExist), ReasonExists},
		{fmt.Errorf("profiles/sc.toml is already in this folder: %w", fs.ErrExist), ReasonExists},
		{ErrInsideFolder, ReasonInside},
		{ErrSameFolder, ReasonSame},
		{fmt.Errorf("%w: %w", ErrRestart, path(fs.ErrNotExist)), ReasonRestart},
		{fmt.Errorf("%w: %w", ErrRestart, ErrNotStopped), ReasonNotStopped},
		{fmt.Errorf("%w: %v", ErrRollback, path(fs.ErrPermission)), ReasonUnexpected},
		{errors.New("something else"), ReasonUnexpected},
		{nil, ReasonUnexpected},
	}
	for _, e := range diskFull {
		cases = append(cases, struct {
			err  error
			want string
		}{path(e), ReasonFull})
	}
	for _, e := range inUse {
		cases = append(cases, struct {
			err  error
			want string
		}{path(e), ReasonInUse})
	}
	for _, c := range cases {
		if got := FolderReason(c.err); got != c.want {
			t.Errorf("FolderReason(%v) = %q, want %q", c.err, got, c.want)
		}
	}
}

func TestFolderFailuresNameTheReason(t *testing.T) {
	f := &fake{}
	d := f.deps(writeFolder(t))
	var lines []string
	d.Logf = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	denied := &fs.PathError{Op: "open", Path: `D:\x`, Err: fs.ErrPermission}
	odd := errors.New("the odd thing")
	d.FolderHasSettings = func(string) (bool, error) { return false, denied }
	d.ChangeFolder = func(string) error { return odd }
	d.SetLogFolder = func(string) (string, error) { return "", ErrInsideFolder }
	s := newService(t, d)
	for c, want := range map[string]string{
		"folderInfo":      "folderInfo: " + ReasonDenied,
		"changeFolder":    "changeFolder: " + ReasonUnexpected,
		"changeLogFolder": "changeLogFolder: " + ReasonInside,
	} {
		_, err := s.Handle(context.Background(), c, json.RawMessage(dirArgs(t, t.TempDir())))
		if err == nil || err.Error() != want {
			t.Errorf("%s gave %v, want %q", c, err, want)
		}
	}
	if !strings.Contains(strings.Join(lines, "\n"), "changeFolder: the odd thing") {
		t.Errorf("logged %q, without the unexpected error", lines)
	}
}

func TestChangeLogFolderKeepsTheSwitchWhenTheSettingsFail(t *testing.T) {
	f := &fake{}
	d := f.deps(writeFolder(t))
	start := filepath.Join(t.TempDir(), "commander.log")
	d.LogPath = start
	to := t.TempDir()
	var asked []string
	d.SetLogFolder = func(dir string) (string, error) {
		asked = append(asked, dir)
		return filepath.Join(dir, "commander.log"), nil
	}
	broken := errors.New("settings unreadable")
	var lines []string
	d.Logf = func(format string, a ...any) { lines = append(lines, fmt.Sprintf(format, a...)) }
	s := newService(t, d)
	s.d.Theme = func() (string, error) { return "", broken }
	m := call(t, s, "changeLogFolder", dirArgs(t, to))
	want := filepath.Join(to, "commander.log")
	if m["logPath"] != want {
		t.Errorf("changeLogFolder answered %v, want the new log path", m)
	}
	if len(asked) != 1 || asked[0] != to {
		t.Errorf("asked %v, want only the new folder", asked)
	}
	if got := s.currentLogPath(); got != want {
		t.Errorf("the log path is %q, want %q", got, want)
	}
	if !strings.Contains(strings.Join(lines, "\n"), "settings unreadable") {
		t.Errorf("logged %q, without the failed read", lines)
	}
}
