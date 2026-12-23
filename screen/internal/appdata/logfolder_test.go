// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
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
	if ps := parts(localPath("commander.log")); len(ps) != 0 {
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

func TestOpenLogFallsBackWhenTheSavedFolderIsGone(t *testing.T) {
	setDirs(t)
	dir := filepath.Join(t.TempDir(), "usb")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeLogFolder(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	setLogDir("")
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if want := localPath("commander.log"); LogPath() != want {
		t.Fatalf("LogPath = %q, want the default %q", LogPath(), want)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the missing folder was made again: %v", err)
	}
	if got := readLines(t, LogPath()); len(got) != 1 || !strings.Contains(got[0], "cannot be used") {
		t.Errorf("the default log holds %q", got)
	}
	if got, _ := LoadLogFolder(); got != dir {
		t.Errorf("the saved folder became %q", got)
	}
}

func TestWindowLogMovesToTheNewFolder(t *testing.T) {
	setDirs(t)
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	now = func() time.Time { return at }
	t.Cleanup(func() { now = time.Now })
	w, err := OpenWindowLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	old := WindowLogPath()
	if _, err := w.Write([]byte("before\n")); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := ChangeLogFolder(dir); err != nil {
		t.Fatal(err)
	}
	setLogDir("")
	at = at.Add(rotateRetry)
	if _, err := w.Write([]byte("after\n")); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(dir, "window.log")
	if got := readLines(t, moved); len(got) != 1 || !strings.HasSuffix(got[0], "after") {
		t.Errorf("the new window.log holds %q", got)
	}
	if got := readLines(t, old); len(got) != 1 || !strings.HasSuffix(got[0], "before") {
		t.Errorf("the old window.log holds %q", got)
	}
	if WindowLogPath() != moved {
		t.Errorf("WindowLogPath = %q, want %q", WindowLogPath(), moved)
	}
}

func TestOpenWindowLogUsesTheSavedFolder(t *testing.T) {
	setDirs(t)
	dir := t.TempDir()
	if _, err := ChangeLogFolder(dir); err != nil {
		t.Fatal(err)
	}
	setLogDir("")
	w, err := OpenWindowLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if want := filepath.Join(dir, "window.log"); WindowLogPath() != want {
		t.Fatalf("WindowLogPath = %q, want %q", WindowLogPath(), want)
	}
}

func TestChangeLogFolderOneAtATime(t *testing.T) {
	setDirs(t)
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	dirs := []string{t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()}
	var wg sync.WaitGroup
	for _, d := range dirs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ChangeLogFolder(d)
		}()
	}
	wg.Wait()
	saved, err := LoadLogFolder()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(saved, "commander.log"); LogPath() != want || mainLog.Load().path != want {
		t.Errorf("settings say %q, LogPath %q, the open log %q", saved, LogPath(), mainLog.Load().path)
	}
}