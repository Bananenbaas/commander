// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

var mainSettingsFile = filepath.FromSlash(folder.DesktopFile)

var fixedSettingsFiles = []string{
	mainSettingsFile,
	filepath.FromSlash(layout.KB7SettingsFile),
	filepath.FromSlash(layout.PadSettingsFile),
	filepath.FromSlash(layout.EverestSettingsFile),
	filepath.FromSlash(layout.MotherboardSettingsFile),
}

func hasSettings(dir string) (bool, error) { return ownSettings(dir, fileSet{}) }

func ownSettings(dir string, old fileSet) (bool, error) {
	if _, err := os.Stat(dir); err != nil {
		return false, err
	}
	for _, rel := range settingsFiles(dir) {
		if old.has(rel) {
			continue
		}
		fi, err := os.Lstat(filepath.Join(dir, rel))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
		if err == nil && fi.Mode().IsRegular() {
			return true, nil
		}
	}
	if !old.has(folder.SettingsFile) {
		if named, err := namesDefault(dir); err != nil || named {
			return named, err
		}
	}
	if was, err := store.WasConverted(dir, old.has); err != nil || was {
		return was, err
	}
	return store.IsOldFolder(dir, old.has)
}

func namesDefault(dir string) (bool, error) {
	path := filepath.Join(dir, folder.SettingsFile)
	fi, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || !fi.Mode().IsRegular() {
		return false, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	f, err := layout.DecodeProfilesFile(data)
	return err == nil && f.Default != "", nil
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

func targetHasSettings(cur string, left leftovers) func(dir string) (bool, error) {
	return func(dir string) (bool, error) {
		if err := checkTarget(dir, cur); err != nil {
			return false, err
		}
		has, err := hasSettings(dir)
		if err != nil || !has {
			return false, err
		}
		old, err := left.unchanged(dir)
		if err != nil {
			return false, err
		}
		return ownSettings(dir, old)
	}
}

type fileSet map[string]string

func fileKey(rel string) string { return strings.ToLower(filepath.ToSlash(rel)) }

func (s fileSet) add(rel string) { s[fileKey(rel)] = rel }

func (s fileSet) has(rel string) bool { _, ok := s[fileKey(rel)]; return ok }

type leftovers struct {
	load func(dir string) (map[string]string, error)
	save func(dir string, sums map[string]string) error
}

var folderLeftovers = leftovers{load: appdata.LoadFolderLeftovers, save: appdata.SaveFolderLeftovers}

func (l leftovers) forget(dir string) error {
	if l.load == nil {
		return nil
	}
	if sums, err := l.load(dir); err != nil || len(sums) == 0 {
		return err
	}
	return l.save(dir, nil)
}

func (l leftovers) unchanged(dir string) (fileSet, error) {
	old := fileSet{}
	if l.load == nil {
		return old, nil
	}
	sums, err := l.load(dir)
	if err != nil {
		return nil, err
	}
	for rel, want := range sums {
		if !filepath.IsLocal(filepath.FromSlash(rel)) {
			continue
		}
		if sum, err := fileSum(filepath.Join(dir, filepath.FromSlash(rel))); err == nil && sum == want {
			old.add(filepath.FromSlash(rel))
		}
	}
	return old, nil
}

func (l leftovers) remember(dir string, left fileSet) error {
	if l.save == nil {
		return nil
	}
	var errs []error
	sums := map[string]string{}
	for _, rel := range left {
		sum, err := fileSum(filepath.Join(dir, rel))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		sums[filepath.ToSlash(rel)] = sum
	}
	return errors.Join(append(errs, l.save(dir, sums))...)
}

func fileSum(path string) (string, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type folderItem struct {
	rel string
	dir bool
}

func settingsItems(from string, skip map[string]bool) ([]folderItem, error) {
	var items []folderItem
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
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
		if skip[fileKey(rel)] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case d.IsDir():
			items = append(items, folderItem{rel, true})
		case d.Type().IsRegular():
			items = append(items, folderItem{rel, false})
		default:
			return fmt.Errorf("%s is not a regular file", rel)
		}
		return nil
	})
	return items, err
}

type folderCopy struct {
	from, to string
	skip     map[string]bool
	rm       remover
	logf     func(string, ...any)

	old    fileSet
	near   map[string]bool
	before map[string]bool
	shut   map[string]bool
	aside  string
	moved  []string
	files  []string
	dirs   []string
}

func (c *folderCopy) run() error {
	items, err := settingsItems(c.from, c.skip)
	if err != nil {
		return err
	}
	c.near, c.shut = map[string]bool{}, map[string]bool{}
	for _, it := range items {
		if it.dir {
			c.near[fileKey(it.rel)] = true
		}
		fi, err := os.Lstat(filepath.Join(c.to, it.rel))
		if errors.Is(err, fs.ErrNotExist) || (err == nil && c.old.has(it.rel)) {
			continue
		}
		if err != nil {
			return err
		}
		if !it.dir || !fi.IsDir() {
			return fmt.Errorf("%s is already in this folder: %w", it.rel, fs.ErrExist)
		}
	}
	before := map[string]bool{}
	if err := c.walkTarget(func(rel string, d fs.DirEntry) { before[fileKey(rel)] = true }); err != nil {
		return err
	}
	c.before = before
	if err := c.moveAside(items); err != nil {
		return err
	}
	for _, it := range items {
		dst := filepath.Join(c.to, it.rel)
		if it.dir {
			if err := c.mkdir(it.rel); err != nil {
				return err
			}
			continue
		}
		made, err := copyFile(filepath.Join(c.from, it.rel), dst)
		if made {
			c.files = append(c.files, it.rel)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *folderCopy) mkdir(rel string) error {
	err := os.Mkdir(filepath.Join(c.to, rel), 0o755)
	if err == nil {
		c.dirs = append(c.dirs, rel)
	}
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	return err
}

func (c *folderCopy) moveAside(items []folderItem) error {
	var inTheWay []string
	add := func(rel string) {
		if left, ok := c.old[fileKey(rel)]; ok && !slices.Contains(inTheWay, left) {
			inTheWay = append(inTheWay, left)
		}
	}
	for _, it := range items {
		add(it.rel)
	}
	for _, rel := range settingsFiles(c.to) {
		add(rel)
	}
	add(folder.SettingsFile)
	for _, rel := range slices.Sorted(maps.Values(c.old)) {
		if folder.IsOldPath(rel) {
			add(rel)
		}
	}
	for _, rel := range slices.Sorted(maps.Values(c.old)) {
		if game, ok := folder.LightingProfile(filepath.ToSlash(rel)); ok && !c.stays(game, inTheWay) {
			add(rel)
		}
	}
	if len(inTheWay) == 0 {
		return nil
	}
	for n := 1; c.aside == ""; n++ {
		name := fmt.Sprintf("leftovers-%d", n)
		err := os.Mkdir(filepath.Join(c.to, name), 0o755)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		c.aside, c.dirs = name, append(c.dirs, name)
	}
	for _, rel := range inTheWay {
		dir := c.aside
		for _, part := range strings.Split(filepath.Dir(rel), string(filepath.Separator)) {
			if part == "." {
				continue
			}
			dir = filepath.Join(dir, part)
			if err := c.mkdir(dir); err != nil {
				return err
			}
		}
		if err := os.Rename(filepath.Join(c.to, rel), filepath.Join(c.to, c.aside, rel)); err != nil {
			return err
		}
		c.moved = append(c.moved, rel)
		c.logf("%s, left in %s by an earlier change, is now in %s", rel, c.to, c.aside)
	}
	return nil
}

func (c *folderCopy) stays(rel string, inTheWay []string) bool {
	if slices.ContainsFunc(inTheWay, func(moved string) bool { return fileKey(moved) == fileKey(rel) }) {
		return false
	}
	_, err := os.Lstat(filepath.Join(c.to, rel))
	return err == nil
}

func (c *folderCopy) walkTarget(found func(rel string, d fs.DirEntry)) error {
	cur, err := filepath.Rel(c.to, c.from)
	if err != nil {
		cur = ""
	}
	return filepath.WalkDir(c.to, func(path string, d fs.DirEntry, err error) error {
		rel, rerr := filepath.Rel(c.to, path)
		if rerr != nil || rel == "." {
			return errors.Join(err, rerr)
		}
		key := fileKey(rel)
		if key == fileKey(cur) {
			return filepath.SkipDir
		}
		if err != nil {
			c.logf("%s cannot be looked through: %v", path, err)
			c.shut[key] = true
			return filepath.SkipDir
		}
		found(rel, d)
		known := c.before == nil || c.before[key]
		if d.IsDir() && (c.shut[key] || (known && strings.Contains(key, "/") && !c.near[key])) {
			return filepath.SkipDir
		}
		return nil
	})
}

func (c *folderCopy) undo() (fileSet, error) {
	var copied []string
	for i := len(c.files) - 1; i >= 0; i-- {
		copied = append(copied, filepath.Join(c.to, c.files[i]))
	}
	err := c.rm.removeAll(copied)
	for i := len(c.moved) - 1; i >= 0; i-- {
		rel := c.moved[i]
		if _, err := os.Lstat(filepath.Join(c.to, rel)); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := os.Rename(filepath.Join(c.to, c.aside, rel), filepath.Join(c.to, rel)); err != nil {
			c.logf("%s stays in %s: %v", rel, c.aside, err)
		}
	}
	for i := len(c.dirs) - 1; i >= 0; i-- {
		dir := filepath.Join(c.to, c.dirs[i])
		if err := os.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
			if in, rerr := os.ReadDir(dir); rerr != nil || len(in) == 0 {
				c.logf("the folder %s was not removed: %v", dir, err)
			}
		}
	}
	return c.leftBehind(), err
}

func (c *folderCopy) leftBehind() fileSet {
	left := fileSet{}
	for _, rel := range c.old {
		if _, err := os.Lstat(filepath.Join(c.to, rel)); err == nil {
			left.add(rel)
		}
	}
	if c.before == nil {
		return left
	}
	err := c.walkTarget(func(rel string, d fs.DirEntry) {
		key := fileKey(rel)
		if d.IsDir() || c.before[key] || c.skip[key] {
			return
		}
		if c.aside == "" || !strings.HasPrefix(key, c.aside+"/") {
			left.add(rel)
		}
	})
	if err != nil {
		c.logf("%s cannot be looked through: %v", c.to, err)
	}
	return left
}

type startRecord struct {
	exe, dir                     string
	fromArg, portable, restarted bool

	forget     func(dir string) error
	saveFolder func(dir string) error
	enabled    func(exe string) (bool, error)
	enable     func(exe, dir string) error
	logf       func(string, ...any)
}

func (r startRecord) atStart() {
	if !r.restarted {
		r.write()
	}
}

func (r startRecord) atReady(report func() bool) {
	if r.restarted && report() {
		r.write()
	}
}

func (r startRecord) write() {
	if err := r.forget(r.dir); err != nil {
		r.logf("the files left here by an earlier change of the folder are still listed: %v", err)
	}
	if !r.fromArg {
		return
	}
	if !r.portable {
		if err := r.saveFolder(r.dir); err != nil {
			r.logf("the folder was not remembered: %v", err)
		}
	}
	if r.exe == "" {
		return
	}
	if on, err := r.enabled(r.exe); err == nil && on {
		if err := r.enable(r.exe, r.dir); err != nil {
			r.logf("Start with Windows still uses the previous folder: %v", err)
		}
	}
}

const (
	undoWait  = plugin.Grace + time.Second
	undoRetry = 100 * time.Millisecond
)

type remover struct {
	remove func(path string) error
	now    func() time.Time
	sleep  func(time.Duration)
}

var fileRemover = remover{remove: os.Remove, now: time.Now, sleep: time.Sleep}

func (r remover) removeAll(paths []string) error {
	var errs []error
	var until time.Time
	for _, path := range paths {
		err := r.remove(path)
		for errors.Is(err, fs.ErrPermission) || inUse(err) {
			if until.IsZero() {
				until = r.now().Add(undoWait)
			}
			if !r.now().Before(until) {
				break
			}
			r.sleep(undoRetry)
			err = r.remove(path)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func copyFile(src, dst string) (made bool, err error) {
	in, err := os.Open(src)
	if err != nil {
		return false, err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return false, err
	}
	_, cerr := io.Copy(out, in)
	return true, errors.Join(cerr, out.Close())
}

type folderChange struct {
	cur      string
	portable bool
	save     func(dir string) error
	left     leftovers
	rm       remover
	logf     func(string, ...any)
}

func (c folderChange) copyTo(dir string, old fileSet) (undo func() error, err error) {
	skip := map[string]bool{strings.ToLower(runlock.FileName): true}
	if c.portable {
		skip[portableOwn] = true
	}
	cp := &folderCopy{from: c.cur, to: dir, skip: skip, old: old, rm: c.rm, logf: c.logf}
	undo = func() error {
		left, err := cp.undo()
		if err != nil {
			c.logf("the copy in %s was not removed: %v", dir, err)
		}
		copied := fileSet{}
		for _, rel := range cp.files {
			copied.add(rel)
		}
		for _, rel := range left {
			if !copied.has(rel) {
				c.logf("%s stays in %s: it is not part of the copy", rel, dir)
			}
		}
		if len(left) > 0 || len(old) > 0 {
			if err := c.left.remember(dir, left); err != nil {
				c.logf("what stays in %s was not remembered: %v", dir, err)
			}
		}
		return err
	}
	err = cp.run()
	if err == nil {
		err = c.left.forget(dir)
	}
	if err != nil {
		undo()
		return nil, err
	}
	return undo, nil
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
	old, err := c.left.unchanged(dir)
	if err != nil {
		return nil, err
	}
	has, err := ownSettings(dir, old)
	if err != nil {
		return nil, err
	}
	uncopy := func() error { return nil }
	if !has {
		if uncopy, err = c.copyTo(dir, old); err != nil {
			return nil, err
		}
		c.logf("configuration copied from %s to %s", c.cur, dir)
	}
	if c.portable {
		return uncopy, nil
	}
	if err := c.save(dir); err != nil {
		uncopy()
		return nil, err
	}
	return func() error {
		err := uncopy()
		if serr := c.save(c.cur); serr != nil {
			c.logf("the configuration folder %s was not remembered again: %v", c.cur, serr)
			err = errors.Join(err, serr)
		}
		return err
	}, nil
}
