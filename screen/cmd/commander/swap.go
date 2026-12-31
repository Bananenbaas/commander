// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

const (
	newSuffix = ownfiles.NewSuffix
	oldSuffix = ownfiles.OldSuffix
)

type updateFiles struct {
	load func() (appdata.UpdateFiles, error)
	save func(appdata.UpdateFiles) error
}

func madeByUpdate(exe, path, suffix string) bool {
	if path == "" || !samePath(filepath.Dir(path), filepath.Dir(exe)) {
		return false
	}
	return update.IsSpareName(strings.ToLower(filepath.Base(path)), strings.ToLower(filepath.Base(exe)+suffix))
}

func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func leftoverReason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) && inUse(pe.Err) {
		return "Another program is using " + pe.Path + ", a file left over from an earlier update. " + closeIt
	}
	return "A file from an earlier update is in the way. " + updateReason(err)
}

func (f updateFiles) left(exe string) (left ownfiles.Left, err error) {
	noted, err := f.load()
	if madeByUpdate(exe, noted.New, newSuffix) {
		left.New = filepath.Base(noted.New)
	}
	if madeByUpdate(exe, noted.Old, oldSuffix) {
		left.Old, left.OldSum = filepath.Base(noted.Old), noted.OldSum
	}
	return left, err
}

func (f updateFiles) forget(exe string, isOldUnknown bool) (err error) {
	left, err := f.left(exe)
	if err != nil || left == (ownfiles.Left{}) {
		return err
	}
	var stays appdata.UpdateFiles
	if left.New != "" {
		if err = removeFile(beside(exe, left.New)); err != nil {
			stays.New = beside(exe, left.New)
		}
	}
	if left.Old != "" && isOldUnknown {
		path := beside(exe, left.Old)
		if fi, serr := os.Lstat(path); serr == nil && fi.Mode().IsRegular() {
			sum, serr := ownfiles.SumOf(path)
			if serr != nil || left.OldSum == "" || left.OldSum == sum {
				stays.Old, stays.OldSum = path, left.OldSum
				err = errors.Join(err, serr, errOldStays)
			}
		}
	}
	return errors.Join(err, f.save(stays))
}

var errOldStays = errors.New("the program of before an update stays, because it can't be compared with this one")

func beside(exe, name string) string { return filepath.Join(filepath.Dir(exe), name) }

func (f updateFiles) reserve(disk *ownfiles.Disk) (made appdata.UpdateFiles, failed *installError) {
	inTheWay := func(err error) (appdata.UpdateFiles, *installError) {
		return appdata.UpdateFiles{}, &installError{text: leftoverReason(err), err: err}
	}
	left, err := f.left(disk.Exe)
	if err != nil {
		return appdata.UpdateFiles{}, &installError{text: "Commander can't read its settings.", err: err}
	}
	if err := disk.CheckRoom(); err != nil {
		return inTheWay(err)
	}
	seen, _, err := disk.Run(ownfiles.Setup, left)
	if err == nil {
		err = f.forget(disk.Exe, seen.Journal == nil)
	}
	if err == nil {
		made.New, err = update.SpareName(disk.Exe + newSuffix)
	}
	if err == nil {
		made.Old, err = update.SpareName(disk.Exe + oldSuffix)
	}
	if err != nil {
		return inTheWay(err)
	}
	if made.OldSum, err = ownfiles.SumOf(disk.Exe); err != nil {
		return appdata.UpdateFiles{}, &installError{text: updateReason(err), err: err}
	}
	if err := f.save(made); err != nil {
		return appdata.UpdateFiles{}, &installError{text: "Commander can't save its settings.", err: err}
	}
	return made, nil
}

func (f updateFiles) dropNew(newFile string, ours bool, logf func(string, ...any)) {
	left := ""
	if ours {
		if err := removeFile(newFile); err != nil {
			logf("the download of an update that failed is not removed: %v", err)
			left = newFile
		}
	}
	if err := f.save(appdata.UpdateFiles{New: left}); err != nil {
		logf("the leftovers of an update are not noted: %v", err)
	}
}

func checkWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".commander-write-test-*")
	if err != nil {
		return fmt.Errorf("can't write to %s: %w", filepath.Clean(dir), err)
	}
	name := f.Name()
	f.Close()
	if err := os.Remove(name); err != nil {
		return fmt.Errorf("can't write to %s: %w", filepath.Clean(dir), err)
	}
	return nil
}
