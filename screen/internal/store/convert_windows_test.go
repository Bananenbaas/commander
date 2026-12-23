// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func openWith(t *testing.T, path string, share uint32) (close func()) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, share, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	open := true
	close = func() {
		if open {
			open = false
			syscall.CloseHandle(h)
		}
	}
	t.Cleanup(close)
	return close
}

func TestConvertWithAFileInUse(t *testing.T) {
	files := settingsFolder()
	for _, rel := range []string{"games/desktop.toml", "pictures/a.png", "settings.toml"} {
		dir := folder(t, files)
		p := filepath.Join(dir, filepath.FromSlash(rel))
		done := openWith(t, p, 0)
		err := Convert(dir, t.Logf)
		done()
		var pe *fs.PathError
		if !errors.As(err, &pe) || pe.Path != p {
			t.Errorf("%s: error = %#v", rel, err)
		}
		sameTree(t, rel, snapshot(t, dir), files)
	}
}

func TestConvertWithAFileThatCannotBeRemovedYet(t *testing.T) {
	old := removeWait
	t.Cleanup(func() { removeWait = old })
	files := settingsFolder()
	_, want := reference(t, files)
	const share = syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE

	dir := folder(t, files)
	done := openWith(t, filepath.Join(dir, "games", "desktop.toml"), share)
	waits := 0
	removeWait = func(time.Duration) {
		if waits++; waits == 3 {
			done()
		}
	}
	if err := Convert(dir, t.Logf); err != nil || waits != 3 {
		t.Errorf("error %v after %d waits", err, waits)
	}
	sameTree(t, "closed in time", snapshot(t, dir), want)

	dir = folder(t, files)
	p := filepath.Join(dir, "games", "desktop.toml")
	done = openWith(t, p, share)
	removeWait = func(time.Duration) {}
	var pe *fs.PathError
	if err := Convert(dir, t.Logf); !errors.As(err, &pe) || pe.Path != p {
		t.Errorf("error = %#v", err)
	}
	done()
	if err := Convert(dir, t.Logf); err != nil {
		t.Error(err)
	}
	sameTree(t, "the next run", snapshot(t, dir), want)
}

func TestConvertReadOnlyFiles(t *testing.T) {
	withoutWaiting(t)
	files := settingsFolder()
	calls, want := reference(t, files)
	setup := func() string {
		dir := folder(t, files)
		for rel := range files {
			if err := os.Chmod(filepath.Join(dir, filepath.FromSlash(rel)), 0o444); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	dir := setup()
	if err := Convert(dir, t.Logf); err != nil {
		t.Fatal(err)
	}
	sameTree(t, "converted", snapshot(t, dir), want)

	last := 0
	for i, c := range calls {
		if c.op == "rename" {
			last = i + 1
		}
	}
	dir = setup()
	if _, _, err := (&faulty{at: last, kind: "after"}).convert(dir); err == nil {
		t.Error("no error")
	}
	for rel, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		fi, err := os.Stat(p)
		if err != nil {
			t.Error(err)
			continue
		}
		got, err := os.ReadFile(p)
		if err != nil || string(got) != data || fi.Mode().Perm()&0o200 != 0 {
			t.Errorf("%s: %v, mode %v, %q", rel, err, fi.Mode(), got)
		}
	}
}
