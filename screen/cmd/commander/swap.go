// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// swapIn puts newFile in the place of exe and keeps the old file as oldFile.
// Windows lets a running executable be renamed, so plain renames do. If the
// second rename fails, the first is undone. undo reverses both renames, for
// when the new file cannot be started.
func swapIn(exe, newFile, oldFile string) (undo func() error, err error) {
	if err := os.Rename(exe, oldFile); err != nil {
		return nil, fmt.Errorf("move the running program aside: %w", err)
	}
	if err := os.Rename(newFile, exe); err != nil {
		if back := os.Rename(oldFile, exe); back != nil {
			err = errors.Join(err, fmt.Errorf("put the old program back: %w", back))
		}
		return nil, fmt.Errorf("put the new program in place: %w", err)
	}
	undo = func() error {
		if err := os.Rename(exe, newFile); err != nil {
			return fmt.Errorf("move the new program aside: %w", err)
		}
		if err := os.Rename(oldFile, exe); err != nil {
			return fmt.Errorf("put the old program back: %w", err)
		}
		return nil
	}
	return undo, nil
}

const (
	newSuffix     = ".new"
	oldSuffix     = ".old"
	maxSpareNames = 1000
)

type updateFiles struct {
	load func() (newFile, oldFile string, err error)
	save func(newFile, oldFile string) error
}

func madeByUpdate(exe, path, suffix string) bool {
	if path == "" || !samePath(filepath.Dir(path), filepath.Dir(exe)) {
		return false
	}
	rest, ok := strings.CutPrefix(strings.ToLower(filepath.Base(path)), strings.ToLower(filepath.Base(exe)+suffix))
	if !ok || rest == "" {
		return ok
	}
	number, ok := strings.CutPrefix(rest, "-")
	_, err := strconv.ParseUint(number, 10, 16)
	return ok && err == nil
}

func spareName(base string) (string, error) {
	for n := 1; n <= maxSpareNames; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s-%d", base, n)
		}
		_, err := os.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return name, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("every name like %s is taken", base)
}

func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (f updateFiles) reserve(exe string) (newFile, oldFile string, failed *installError) {
	inTheWay := func(err error) *installError {
		return &installError{text: "A file from an earlier update is in the way: " + err.Error(), err: err}
	}
	wasNew, wasOld, err := f.load()
	if err != nil {
		return "", "", &installError{text: "Commander can't read its settings.", err: err}
	}
	for path, suffix := range map[string]string{wasNew: newSuffix, wasOld: oldSuffix} {
		if !madeByUpdate(exe, path, suffix) {
			continue
		}
		if err := removeFile(path); err != nil {
			return "", "", inTheWay(err)
		}
	}
	if newFile, err = spareName(exe + newSuffix); err != nil {
		return "", "", inTheWay(err)
	}
	if oldFile, err = spareName(exe + oldSuffix); err != nil {
		return "", "", inTheWay(err)
	}
	if err := f.save(newFile, oldFile); err != nil {
		return "", "", &installError{text: "Commander can't save its settings.", err: err}
	}
	return newFile, oldFile, nil
}

func (f updateFiles) dropNew(newFile string, ours bool, logf func(string, ...any)) {
	left := ""
	if ours {
		if err := removeFile(newFile); err != nil {
			logf("the download of an update that failed is not removed: %v", err)
			left = newFile
		}
	}
	if err := f.save(left, ""); err != nil {
		logf("the leftovers of an update are not noted: %v", err)
	}
}

func (f updateFiles) clean(exe string, updated bool, logf func(string, ...any)) (ending string) {
	newFile, oldFile, err := f.load()
	if err != nil {
		logf("leftovers of an update stay: %v", err)
		return ""
	}
	isNew, isOld := madeByUpdate(exe, newFile, newSuffix), madeByUpdate(exe, oldFile, oldSuffix)
	if !isNew && !isOld {
		if updated {
			return exe + oldSuffix
		}
		return ""
	}
	remove := func(path string) string {
		if err := removeFile(path); err != nil {
			logf("leftover of an update not removed: %v", err)
			return path
		}
		return ""
	}
	if isNew {
		newFile = remove(newFile)
	}
	if isOld && updated {
		ending = oldFile
	} else if isOld {
		oldFile = remove(oldFile)
	}
	if err := f.save(newFile, oldFile); err != nil {
		logf("the leftovers of an update are not noted: %v", err)
	}
	return ending
}

func (f updateFiles) removeEnding(ctx context.Context, path string, logf func(string, ...any)) {
	left := path
	if removeOld(ctx, path, logf) {
		left = ""
	}
	newFile, _, err := f.load()
	if err == nil {
		err = f.save(newFile, left)
	}
	if err != nil {
		logf("the leftovers of an update are not noted: %v", err)
	}
}

// removeOld removes path, trying every half second for about 5 s while the
// old Commander is still ending. If it stays, it is left for the next start.
func removeOld(ctx context.Context, path string, logf func(string, ...any)) bool {
	var err error
	for i := 0; i < 10; i++ {
		if err = removeFile(path); err == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(500 * time.Millisecond):
		}
	}
	logf("the old program is left for the next start: %v", err)
	return false
}

// checkWritable creates and removes a temporary file in dir. The error wraps
// the cause: an update cannot be installed next to a program in a folder the
// user cannot write to.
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
