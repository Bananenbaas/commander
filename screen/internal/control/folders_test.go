// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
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
	s := newService(t, f.deps(writeFolder(t)))
	for _, c := range []string{"folderInfo", "changeFolder", "changeLogFolder"} {
		if _, err := s.Handle(context.Background(), c, json.RawMessage(dirArgs(t, t.TempDir()))); err == nil {
			t.Errorf("%s worked without its function", c)
		}
	}
}
