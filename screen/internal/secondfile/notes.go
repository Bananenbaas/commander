// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

const (
	newSuffix = ".new"
	oldSuffix = ".old"
	maxNotes  = 32
)

func (f *File) note(path string) error {
	return appdata.ChangeDevicesFiles(func(now []string) []string {
		if slices.ContainsFunc(now, func(p string) bool { return strings.EqualFold(p, path) }) {
			return now
		}
		now = append(now, path)
		for len(now) > maxNotes {
			oldest := max(0, slices.IndexFunc(now, func(p string) bool { return !f.isHere(p) }))
			now = slices.Delete(now, oldest, oldest+1)
		}
		return now
	})
}

func (f *File) forget(paths ...string) error {
	return appdata.ChangeDevicesFiles(func(now []string) []string {
		return slices.DeleteFunc(now, func(p string) bool { return f.isAmong(paths, p) })
	})
}

func (f *File) isAmong(paths []string, path string) bool {
	return slices.ContainsFunc(paths, func(p string) bool {
		return p == path || filepath.Base(p) == filepath.Base(path) && f.isHere(p) && f.isHere(path)
	})
}

func (f *File) isHere(path string) bool {
	there, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return false
	}
	here, err := os.Stat(filepath.Dir(f.o.Exe))
	return err == nil && os.SameFile(there, here)
}

func isOurName(name string) bool {
	end := strings.LastIndex(name, ".exe") + len(".exe")
	return end <= len(name) && update.IsSecondName(name[:end]) && (end == len(name) || update.IsSpareName(name[end:], newSuffix))
}

func (f *File) Tidy() {
	if !f.usable() {
		return
	}
	if !f.o.Lock() {
		f.o.Logf("old files stay until the next start: an update or a download is busy")
		return
	}
	defer f.o.Unlock()
	notes, err := appdata.LoadDevicesFiles()
	if err != nil {
		f.o.Logf("old files stay: %v", err)
		return
	}
	var gone []string
	for _, path := range notes {
		name := filepath.Base(path)
		if !isOurName(name) || !f.isHere(path) || name == f.own.Name && isThere(path) {
			continue
		}
		if err := remove(path); err != nil {
			f.o.Logf("%s stays until the next start: %v", name, err)
			continue
		}
		gone = append(gone, path)
	}
	if err := f.forget(gone...); err != nil {
		f.o.Logf("files that are gone stay noted: %v", err)
	}
}

func remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func isThere(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}
