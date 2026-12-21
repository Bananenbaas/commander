// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChangeLogFolderSwitchesAtOnce(t *testing.T) {
	setDirs(t)
	smallMB(t, 1<<20)
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	old := LogPath()
	if _, err := w.Write([]byte("before\n")); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path, err := ChangeLogFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "commander.log"); path != want || LogPath() != want {
		t.Fatalf("path %q, LogPath %q, want %q", path, LogPath(), want)
	}
	if _, err := w.Write([]byte("after\n")); err != nil {
		t.Fatal(err)
	}
	if got := readLines(t, old); len(got) != 1 || !strings.HasSuffix(got[0], "before") {
		t.Errorf("the old log holds %q", got)
	}
	if got := readLines(t, path); len(got) != 1 || !strings.HasSuffix(got[0], "after") {
		t.Errorf("the new log holds %q", got)
	}
	if got, err := LoadLogFolder(); err != nil || got != dir {
		t.Errorf("LoadLogFolder = %q, %v; want %q", got, err, dir)
	}
	if got, want := LogsSize(), fileSize(path)+fileSize(WindowLogPath()); got != want {
		t.Errorf("LogsSize = %d, want %d: the new folder only", got, want)
	}
}

func TestOpenLogUsesTheSavedFolder(t *testing.T) {
	setDirs(t)
	dir := t.TempDir()
	if _, err := ChangeLogFolder(dir); err != nil {
		t.Fatal(err)
	}
	setLogDir("")
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if want := filepath.Join(dir, "commander.log"); LogPath() != want {
		t.Fatalf("LogPath = %q, want %q", LogPath(), want)
	}
}

func TestChangeLogFolderRotatesInTheNewFolder(t *testing.T) {
	setDirs(t)
	smallMB(t, 1024)
	SetLogLimit(4, false)
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	dir := t.TempDir()
	path, err := ChangeLogFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 64; i++ {
		if _, err := w.Write([]byte(line(i))); err != nil {
			t.Fatal(err)
		}
	}
	if len(parts(path)) == 0 {
		t.Fatal("the log in the new folder never rotated")
	}
	if ps := parts(filepath.Join(filepath.Dir(WindowLogPath()), "commander.log")); len(ps) != 0 {
		t.Errorf("the old folder got parts %v", ps)
	}
}

func TestChangeLogFolderFails(t *testing.T) {
	roaming, _ := setDirs(t)
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	old := LogPath()
	for _, dir := range []string{filepath.Join(t.TempDir(), "gone"), "relative"} {
		if _, err := ChangeLogFolder(dir); err == nil {
			t.Errorf("ChangeLogFolder(%q) worked", dir)
		}
	}
	if LogPath() != old {
		t.Errorf("LogPath = %q after a failure, want %q", LogPath(), old)
	}
	if got, _ := LoadLogFolder(); got != "" {
		t.Errorf("a failure saved %q", got)
	}

	dir := t.TempDir()
	full := errors.New("the disk is full")
	createTemp = func(string, string) (*os.File, error) { return nil, full }
	t.Cleanup(func() { createTemp = os.CreateTemp })
	if _, err := ChangeLogFolder(dir); !errors.Is(err, full) {
		t.Fatalf("a save that failed gave %v", err)
	}
	if LogPath() != old {
		t.Errorf("LogPath = %q after a failed save, want %q", LogPath(), old)
	}
	if _, err := os.Stat(filepath.Join(dir, "commander.log")); !os.IsNotExist(err) {
		t.Errorf("a failed save left a log in the new folder: %v", err)
	}
	if _, err := w.Write([]byte("still here\n")); err != nil {
		t.Fatal(err)
	}
	if got := readLines(t, old); len(got) == 0 || !strings.HasSuffix(got[len(got)-1], "still here") {
		t.Errorf("the old log holds %q", got)
	}
	if _, err := os.Stat(filepath.Join(roaming, "Commander", "settings.toml")); !os.IsNotExist(err) {
		t.Errorf("a failed save wrote the settings: %v", err)
	}
}
