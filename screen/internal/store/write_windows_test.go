// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestReplaceWhenAFileIsFreeAgain(t *testing.T) {
	dir := t.TempDir()
	mustPut(t, dir, "settings.toml", "old")
	w := newWriter(dir)
	held := []error{windows.ERROR_SHARING_VIOLATION, windows.ERROR_LOCK_VIOLATION, windows.ERROR_ACCESS_DENIED}
	tries, waits := 0, 0
	w.rename = func(from, to string) error {
		tries++
		if tries <= len(held) {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: held[tries-1]}
		}
		return os.Rename(from, to)
	}
	w.wait = func(time.Duration) { waits++ }
	if err := w.put("settings.toml", []byte("new")); err != nil {
		t.Fatal(err)
	}
	if waits != len(held) || tries != waits+1 {
		t.Errorf("%d tries and %d waits", tries, waits)
	}
	sameTree(t, "after the save", snapshot(t, dir), map[string]string{"settings.toml": "new"})
}

func TestReplaceWhenAFileStaysInUse(t *testing.T) {
	dir := t.TempDir()
	mustPut(t, dir, "settings.toml", "old")
	w := newWriter(dir)
	tries, waits := 0, 0
	var last *os.LinkError
	w.rename = func(from, to string) error {
		tries++
		last = &os.LinkError{Op: "rename", Old: from, New: to, Err: windows.ERROR_ACCESS_DENIED}
		return last
	}
	var total, previous time.Duration
	w.wait = func(pause time.Duration) {
		waits++
		total += pause
		if pause <= 0 || pause < previous || total > time.Second {
			t.Fatalf("waited %v after %v, %v in all", pause, previous, total)
		}
		previous = pause
	}
	if err := w.put("settings.toml", []byte("new")); err != last {
		t.Errorf("err = %v, want the last rename error", err)
	}
	if waits < 2 || tries != waits+1 || total < 500*time.Millisecond {
		t.Errorf("%d tries and %d waits totaling %v", tries, waits, total)
	}
	sameTree(t, "after the failed save", snapshot(t, dir), map[string]string{"settings.toml": "old"})
}

func TestReplaceWhenAFileChangesWhileWaiting(t *testing.T) {
	dir := t.TempDir()
	mustPut(t, dir, "settings.toml", "old")
	w := newWriter(dir)
	tries := 0
	w.rename = func(from, to string) error {
		tries++
		if tries == 1 {
			return windows.ERROR_SHARING_VIOLATION
		}
		return os.Rename(from, to)
	}
	w.wait = func(time.Duration) { mustPut(t, dir, "settings.toml", "newer") }
	err := w.replace("settings.toml", []byte("new"), time.Time{}, had([]byte("old")))
	if !errors.Is(err, ErrChanged) || tries != 1 {
		t.Errorf("err = %v after %d tries, want ErrChanged after one try", err, tries)
	}
	sameTree(t, "after the change", snapshot(t, dir), map[string]string{"settings.toml": "newer"})
}

func TestReplaceWithAFileOpenOnWindows(t *testing.T) {
	dir := t.TempDir()
	mustPut(t, dir, "settings.toml", "old")
	w := newWriter(dir)
	closeFile := openWith(t, w.abs("settings.toml"), 0)
	waits := 0
	w.wait = func(time.Duration) {
		waits++
		closeFile()
	}
	err := w.replace("settings.toml", []byte("new"), time.Time{}, had([]byte("old")))
	if err != nil || waits != 1 {
		t.Fatalf("error %v after %d waits", err, waits)
	}
	sameTree(t, "after closing the file", snapshot(t, dir), map[string]string{"settings.toml": "new"})
}

func TestReplaceWhenAFileStaysUnreadable(t *testing.T) {
	dir := t.TempDir()
	mustPut(t, dir, "settings.toml", "old")
	w := newWriter(dir)
	closeFile := openWith(t, w.abs("settings.toml"), 0)
	var total time.Duration
	w.wait = func(pause time.Duration) {
		total += pause
		if pause <= 0 || total > time.Second {
			t.Fatalf("waited %v, %v in all", pause, total)
		}
	}
	err := w.replace("settings.toml", []byte("new"), time.Time{}, had([]byte("old")))
	closeFile()
	if !fileInUse(err) || total < 500*time.Millisecond {
		t.Errorf("error %v after waiting %v, want a file in use error after retries", err, total)
	}
	sameTree(t, "after the failed save", snapshot(t, dir), map[string]string{"settings.toml": "old"})
}
