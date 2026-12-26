// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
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
	w.rename = func(from, to string) error {
		tries++
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: windows.ERROR_ACCESS_DENIED}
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
	err := w.put("settings.toml", []byte("new"))
	if want := "rename " + w.abs("settings.toml") + ": " + windows.ERROR_ACCESS_DENIED.Error(); err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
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

func TestRewriteWhenItsNewFilesAreFreeAgain(t *testing.T) {
	dir := legacyFolder(t, nil)
	held, waits := []error{windows.ERROR_SHARING_VIOLATION, windows.ERROR_ACCESS_DENIED}, 0
	newSaveWriter = func(d string) *writer {
		w := newWriter(d)
		w.rename = func(from, to string) error {
			if from == w.abs(stagedProfiles) && len(held) > 0 {
				err := held[0]
				held = held[1:]
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
			}
			return os.Rename(from, to)
		}
		w.wait = func(time.Duration) { waits++ }
		return w
	}
	t.Cleanup(func() { newSaveWriter = newWriter })
	rewriteNow(t, dir, 0)
	if waits != 2 || len(held) != 0 {
		t.Errorf("%d waits, %d errors left", waits, len(held))
	}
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

func TestReplaceNamesTheFileAnotherProgramKeepsOpen(t *testing.T) {
	for name, share := range map[string]uint32{
		"for itself":                   0,
		"others may read it":           windows.FILE_SHARE_READ,
		"others may read and write":    windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE,
		"others may do as they please": windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			mustPut(t, dir, "settings.toml", "old")
			w := newWriter(dir)
			w.wait = func(time.Duration) {}
			openWith(t, w.abs("settings.toml"), share)
			err := w.put("settings.toml", []byte("new"))
			if err == nil && share&windows.FILE_SHARE_DELETE != 0 {
				return
			}
			var pe *fs.PathError
			if !errors.As(err, &pe) || pe.Path != w.abs("settings.toml") || !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
				t.Errorf("error %v", err)
			}
		})
	}
}

func TestReplaceNamesTheFolderWindowsProtects(t *testing.T) {
	dir := t.TempDir()
	mustPut(t, dir, "settings.toml", "old")
	deny := func(args ...string) {
		if out, err := exec.Command("icacls", append([]string{dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("icacls %v: %v\n%s", args, err, out)
		}
	}
	deny("/deny", "*S-1-1-0:(WD)")
	t.Cleanup(func() { deny("/remove:d", "*S-1-1-0") })
	err := newWriter(dir).put("settings.toml", []byte("new"))
	var pe *fs.PathError
	if !errors.As(err, &pe) || pe.Path != dir || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("error %v, want one that names %s", err, dir)
	}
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
