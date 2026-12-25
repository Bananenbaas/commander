// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const startedFile = paths.Changed + "/conversion-started.toml"

type recordFile struct {
	From     string `toml:"from"`
	Old      string `toml:"old"`
	To       string `toml:"to,omitempty"`
	New      string `toml:"new,omitempty"`
	Data     string `toml:"data,omitempty"`
	Before   string `toml:"before,omitempty"`
	ReadOnly bool   `toml:"read_only,omitempty"`
}

func (f recordFile) isLayout() bool { return f.To == "" && layout.IsRootLayout(f.From) }

type record struct {
	Copy    string       `toml:"copy"`
	Check   string       `toml:"check"`
	Remove  []string     `toml:"remove"`
	Stays   []string     `toml:"stays"`
	Folders []string     `toml:"folders"`
	Placed  bool         `toml:"placed,omitempty"`
	Files   []recordFile `toml:"file"`
}

func (r *record) check() (string, error) {
	plain := *r
	plain.Check = ""
	var b bytes.Buffer
	err := toml.NewEncoder(&b).Encode(plain)
	return Version(b.Bytes()), err
}

func (r *record) isInside() bool {
	rels := slices.Concat([]string{r.Copy}, r.Remove, r.Stays, r.Folders)
	for _, f := range r.Files {
		rels = append(rels, f.From, f.To)
	}
	return !slices.ContainsFunc(rels, func(rel string) bool {
		return rel != "" && !filepath.IsLocal(filepath.FromSlash(rel))
	})
}

func notThere(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

func (c *conversion) readRecord() (*record, error) {
	data, err := os.ReadFile(c.w.abs(startedFile))
	if notThere(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r := &record{}
	err = toml.Unmarshal(data, r)
	if err == nil {
		var sum string
		if sum, err = r.check(); err == nil && sum != r.Check {
			err = errors.New("it is damaged")
		}
	}
	if err == nil && !r.isInside() {
		err = errors.New("it names files outside the configuration folder")
	}
	if err != nil {
		c.logf("configuration folder: %s is not used: %v", startedFile, err)
		return nil, nil
	}
	return r, nil
}

func (c *conversion) writeRecord(r *record) error {
	var err error
	if r.Check, err = r.check(); err != nil {
		return err
	}
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(r); err != nil {
		return err
	}
	return pathError(c.w.put(startedFile, b.Bytes()))
}

func (c *conversion) isFinished(r *record) (bool, error) {
	if !r.Placed {
		return false, nil
	}
	files := map[string]bool{}
	for _, f := range r.Files {
		files[f.From] = true
	}
	for _, rel := range r.Remove {
		p := c.w.abs(rel)
		if !files[rel] {
			if _, err := os.Readlink(p); err == nil {
				return false, nil
			}
			continue
		}
		if _, err := os.Lstat(p); !notThere(err) {
			return false, err
		}
	}
	return true, nil
}

func (c *conversion) finish(r *record) {
	c.sweep(r)
	c.removeFolders(r)
	if err := c.forget(); err != nil {
		c.logf("configuration folder: %s was not removed: %v", startedFile, err)
	}
}

func (c *conversion) forget() error {
	p := c.w.abs(startedFile)
	if _, err := os.Lstat(p); err != nil {
		if notThere(err) {
			return nil
		}
		return err
	}
	return c.removeRetrying(p)
}

func (c *conversion) newRecord() (*record, error) {
	r := &record{Copy: c.into, Remove: c.toRemove(), Stays: c.stays}
	for _, m := range c.moves {
		f := recordFile{From: m.from, Old: Version(m.old)}
		if m.put {
			f.To = m.to
			if !m.drop {
				f.New = Version(m.new)
				if f.New != f.Old {
					f.Data = base64.StdEncoding.EncodeToString(m.new)
				}
			}
			p := c.w.abs(m.to)
			now, err := os.ReadFile(p)
			if err == nil {
				fi, err := os.Lstat(p)
				if err != nil {
					return nil, err
				}
				f.Before, f.ReadOnly = Version(now), fi.Mode().IsRegular() && fi.Mode().Perm()&0o200 == 0
			} else if !notThere(err) {
				return nil, err
			}
			for dir := path.Dir(m.to); dir != "."; dir = path.Dir(dir) {
				if _, err := os.Lstat(c.w.abs(dir)); !notThere(err) {
					break
				}
				r.Folders = append(r.Folders, dir)
			}
		}
		r.Files = append(r.Files, f)
	}
	for _, w := range c.layouts {
		r.Files = append(r.Files, recordFile{From: w.Rel, Old: Version(w.Data)})
	}
	slices.Sort(r.Folders)
	r.Folders = slices.Compact(r.Folders)
	return r, nil
}

type foundFile struct {
	data    []byte
	at      time.Time
	there   bool
	missing bool
	lost    bool
}

type found struct {
	files   map[string]foundFile
	copied  map[string][]byte
	changed bool
}

func (c *conversion) examine(r *record) (*found, error) {
	l := &found{files: map[string]foundFile{}, copied: map[string][]byte{}}
	p := newPlacing(newConversion(c.w, func(string, ...any) {}))
	if err := p.read(); err != nil {
		return nil, err
	}
	put := map[string]string{}
	for _, f := range r.Files {
		if f.To != "" {
			put[fold(f.To)] = f.New
		}
	}
	edited := map[string]bool{}
	for _, f := range r.Files {
		old, err := p.onDisk(f.From)
		now := foundFile{data: old.data, at: old.at, missing: notThere(err)}
		if err != nil && !now.missing {
			return nil, err
		}
		copied, at, err := c.fromCopy(r, f.From, f.Old)
		if err != nil {
			return nil, err
		}
		if copied != nil {
			l.copied[f.From] = copied
		}
		sum := Version(now.data)
		want, target := put[fold(f.From)]
		_, known := newPlace(f.From, now.data)
		now.there = !now.missing && (sum == f.Old || !target || sum != want && known)
		now.lost = !now.there && (copied == nil || !now.missing && sum != want)
		if now.there && sum != f.Old {
			l.changed, edited[setOf(f.From)] = true, true
		}
		if !now.there {
			now.data, now.at = copied, at
		}
		l.files[f.From] = now
	}
	for rel, now := range l.files {
		if set := setOf(rel); set != "" && edited[set] && !now.there {
			now.lost = true
			l.files[rel] = now
		}
	}
	added := func(rel string) bool {
		_, known := l.files[rel]
		return !known && !slices.Contains(r.Stays, rel)
	}
	l.changed = l.changed || slices.ContainsFunc(p.files, func(f oldFile) bool { return added(f.rel) }) ||
		slices.ContainsFunc(p.c.layouts, func(w Write) bool { return added(w.Rel) && put[fold(w.Rel)] == "" })
	return l, nil
}
func setOf(from string) string {
	if to, _ := newPlace(from, nil); inSet(to) {
		return path.Dir(from)
	}
	return ""
}

func (c *conversion) sumOf(rel string) (string, error) {
	data, err := os.ReadFile(c.w.abs(rel))
	if notThere(err) {
		return "", nil
	}
	return Version(data), err
}

func (c *conversion) fromCopy(r *record, rel, sum string) ([]byte, time.Time, error) {
	p := c.w.abs(r.Copy + "/" + rel)
	data, err := os.ReadFile(p)
	if notThere(err) || err == nil && Version(data) != sum {
		return nil, time.Time{}, nil
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return nil, time.Time{}, err
	}
	return data, fi.ModTime(), nil
}

func (c *conversion) resume(r *record) error {
	l, err := c.examine(r)
	if err != nil {
		return err
	}
	if !l.changed {
		return c.carryOn(r, l)
	}
	c.logf("configuration folder: it changed after a conversion that stopped half way; the conversion starts over")
	return c.takeBack(r, l)
}

func (c *conversion) carryOn(r *record, l *found) error {
	c.record, c.into, c.copies = r, r.Copy, l.copied
	for _, f := range r.Files {
		if f.isLayout() {
			continue
		}
		now := l.files[f.From]
		m := move{from: f.From, to: f.To, old: now.data, new: now.data, at: now.at, put: f.To != "", gone: !now.there, drop: f.New == ""}
		m.lost = m.gone && now.data == nil && f.Data == ""
		if f.Data != "" {
			data, err := base64.StdEncoding.DecodeString(f.Data)
			if err != nil {
				return err
			}
			m.new = data
		}
		c.moves = append(c.moves, m)
	}
	return nil
}

func (c *conversion) undo(r *record) error {
	l, err := c.examine(r)
	if err != nil {
		return err
	}
	return c.takeBack(r, l)
}

func (c *conversion) takeBack(r *record, l *found) error {
	for _, f := range r.Files {
		if !inSet(f.To) {
			continue
		}
		sum, err := c.sumOf(f.To)
		if err != nil {
			return err
		}
		if l.files[f.From].lost || sum != "" && sum != f.New && sum != f.Before {
			c.held[path.Dir(f.To)] = true
		}
	}
	stays := func(f recordFile) bool {
		return l.files[f.From].lost || inSet(f.To) && c.held[path.Dir(f.To)]
	}
	var back []string
	for _, f := range r.Files {
		now := l.files[f.From]
		if !now.missing || stays(f) || f.isLayout() {
			continue
		}
		if err := c.w.putAt(f.From, now.data, now.at); err != nil {
			return err
		}
		back = append(back, f.From)
	}
	for _, f := range slices.Backward(r.Files) {
		if f.To == "" {
			continue
		}
		if stays(f) {
			c.known[f.From] = f.To
			continue
		}
		p := c.w.abs(f.To)
		sum, err := c.sumOf(f.To)
		if err != nil {
			return err
		}
		switch {
		case sum == f.Before:
		case sum != f.New:
			continue
		case f.Before == "":
			if err := c.removeRetrying(p); err != nil {
				return err
			}
			continue
		default:
			data, at, err := c.fromCopy(r, f.To, f.Before)
			if err != nil {
				return err
			}
			if data == nil {
				c.known[f.From] = f.To
				continue
			}
			if err := c.w.putAt(f.To, data, at); err != nil {
				return err
			}
		}
		if f.ReadOnly {
			if err := os.Chmod(p, 0o444); err != nil {
				return err
			}
		}
	}
	c.sweep(r, back...)
	c.removeEmpty(r.Folders)
	return c.forget()
}

func (c *conversion) sweep(r *record, more ...string) {
	rels := append(more, startedFile)
	for _, f := range r.Files {
		rels = append(rels, f.To, r.Copy+"/"+f.From)
	}
	known, dirs := map[string]bool{}, map[string]bool{}
	for _, rel := range rels {
		known[fold(rel)], dirs[path.Dir(rel)] = true, true
	}
	for dir := range dirs {
		entries, _ := os.ReadDir(c.w.abs(dir))
		for _, e := range entries {
			if m := tempName.FindStringSubmatch(e.Name()); m != nil && known[fold(path.Join(dir, m[1]))] {
				os.Remove(c.w.abs(dir + "/" + e.Name()))
			}
		}
	}
}
