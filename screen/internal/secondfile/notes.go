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
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

const (
	newSuffix = ownfiles.NewSuffix
	oldSuffix = ownfiles.OldSuffix
	maxNotes  = 32
)

func (f *File) note(path, sum string) error {
	return appdata.ChangeDevicesFiles(func(now []appdata.DevicesFile) []appdata.DevicesFile {
		if i := slices.IndexFunc(now, func(n appdata.DevicesFile) bool { return strings.EqualFold(n.Path, path) }); i >= 0 {
			now[i].Sum = sum
			return now
		}
		now = append(now, appdata.DevicesFile{Path: path, Sum: sum})
		for len(now) > maxNotes {
			oldest := max(0, slices.IndexFunc(now, func(n appdata.DevicesFile) bool { return !f.isHere(n.Path) }))
			now = slices.Delete(now, oldest, oldest+1)
		}
		return now
	})
}

func (f *File) forget(paths ...string) error {
	return appdata.ChangeDevicesFiles(func(now []appdata.DevicesFile) []appdata.DevicesFile {
		return slices.DeleteFunc(now, func(n appdata.DevicesFile) bool { return f.isAmong(paths, n.Path) })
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

func isDownload(name string) bool {
	end := strings.LastIndex(name, ".exe") + len(".exe")
	return end < len(name) && update.IsSecondName(name[:end]) && update.IsSpareName(name[end:], newSuffix)
}

func (f *File) Tidy() {
	if !f.usable() {
		return
	}
	unlock, err := f.o.Lock()
	if err != nil {
		f.o.Logf("old files stay until the next start: %v", err)
		return
	}
	defer unlock()
	notes, err := appdata.LoadDevicesFiles()
	if err != nil {
		f.o.Logf("old files stay: %v", err)
		return
	}
	var gone []string
	for _, n := range notes {
		name := filepath.Base(n.Path)
		if !isDownload(name) && !update.IsSecondName(name) || !f.isHere(n.Path) || name == f.own.Name && isThere(f.path(name)) {
			continue
		}
		if err := f.remove(name, n.Sum); err != nil {
			f.o.Logf("%s stays until the next start: %v", name, err)
			continue
		}
		gone = append(gone, n.Path)
	}
	if err := f.forget(gone...); err != nil {
		f.o.Logf("files that are gone stay noted: %v", err)
	}
}

func (f *File) remove(name, sum string) error {
	path := f.path(name)
	if isDownload(name) {
		return remove(path)
	}
	held, err := ownfiles.Hold(path, sum)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case ownfiles.IsOther(err):
		f.o.Logf("Commander didn't make this %s, so it stays", name)
		return nil
	case err != nil:
		return err
	}
	defer held.Close()
	return held.Delete()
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
