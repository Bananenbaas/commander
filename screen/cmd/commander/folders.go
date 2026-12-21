// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
)

var mainSettingsFile = filepath.FromSlash(layout.DefaultRel("desktop.toml"))

func hasSettings(dir string) (bool, error) {
	if _, err := os.Stat(dir); err != nil {
		return false, err
	}
	fi, err := os.Lstat(filepath.Join(dir, mainSettingsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return fi.Mode().IsRegular(), nil
}

func inside(dir, parent string) bool {
	d, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	p, err := filepath.Abs(parent)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(p, d)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func checkTarget(dir, cur string) error {
	if samePath(dir, cur) {
		return control.ErrSameFolder
	}
	if inside(dir, cur) {
		return control.ErrInsideFolder
	}
	return nil
}

func targetHasSettings(cur string) func(dir string) (bool, error) {
	return func(dir string) (bool, error) {
		if err := checkTarget(dir, cur); err != nil {
			return false, err
		}
		return hasSettings(dir)
	}
}

func copySettings(from, to string, skip map[string]bool) (undo func() error, err error) {
	type item struct {
		rel string
		dir bool
	}
	var items []item
	err = filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if skip[strings.ToLower(filepath.ToSlash(rel))] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case d.IsDir():
			items = append(items, item{rel, true})
		case d.Type().IsRegular():
			items = append(items, item{rel, false})
		default:
			return fmt.Errorf("%s is not a regular file", rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		fi, err := os.Lstat(filepath.Join(to, it.rel))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !it.dir || !fi.IsDir() {
			return nil, fmt.Errorf("%s is already in this folder: %w", it.rel, fs.ErrExist)
		}
	}
	var made []string
	undo = func() error {
		var errs []error
		for i := len(made) - 1; i >= 0; i-- {
			if err := os.Remove(made[i]); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}
	for _, it := range items {
		dst := filepath.Join(to, it.rel)
		if it.dir {
			if err := os.Mkdir(dst, 0o755); err != nil {
				if errors.Is(err, fs.ErrExist) {
					continue
				}
				undo()
				return nil, err
			}
			made = append(made, dst)
			continue
		}
		if err := copyFile(filepath.Join(from, it.rel), dst); err != nil {
			if !errors.Is(err, fs.ErrExist) {
				made = append(made, dst)
			}
			undo()
			return nil, err
		}
		made = append(made, dst)
	}
	return undo, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, cerr := io.Copy(out, in)
	return errors.Join(cerr, out.Close())
}

type folderChange struct {
	cur      string
	portable bool
	save     func(dir string) error
	logf     func(string, ...any)
}

func (c folderChange) prepare(dir string) (undo func() error, err error) {
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("%q is not a full path", dir)
	}
	if err := checkTarget(dir, c.cur); err != nil {
		return nil, err
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}
	has, err := hasSettings(dir)
	if err != nil {
		return nil, err
	}
	uncopy := func() error { return nil }
	if !has {
		skip := map[string]bool{strings.ToLower(runlock.FileName): true}
		if c.portable {
			skip[portableOwn] = true
		}
		if uncopy, err = copySettings(c.cur, dir, skip); err != nil {
			return nil, err
		}
		c.logf("configuration copied from %s to %s", c.cur, dir)
	}
	if c.portable {
		return uncopy, nil
	}
	if err := c.save(dir); err != nil {
		if uerr := uncopy(); uerr != nil {
			c.logf("the copy in %s was not removed: %v", dir, uerr)
		}
		return nil, err
	}
	return func() error {
		err := uncopy()
		if err != nil {
			c.logf("the copy in %s was not removed: %v", dir, err)
		}
		if serr := c.save(c.cur); serr != nil {
			c.logf("the configuration folder %s was not remembered again: %v", c.cur, serr)
			err = errors.Join(err, serr)
		}
		return err
	}, nil
}
