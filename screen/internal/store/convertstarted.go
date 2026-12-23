// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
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
	Gone     bool   `toml:"gone,omitempty"`
}

type record struct {
	Copy     string       `toml:"copy"`
	Computer string       `toml:"computer"`
	Removing int          `toml:"removing"`
	Check    string       `toml:"check"`
	Remove   []string     `toml:"remove"`
	Stays    []string     `toml:"stays"`
	Folders  []string     `toml:"folders"`
	Files    []recordFile `toml:"file"`
}

func (r *record) check() (string, error) {
	plain := *r
	plain.Check, plain.Computer = "", ""
	var b bytes.Buffer
	err := toml.NewEncoder(&b).Encode(plain)
	return Version(b.Bytes()), err
}

func thisComputer() string {
	name, err := os.Hostname()
	if err != nil {
		return ""
	}
	return name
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
	r := &record{Copy: c.into, Computer: thisComputer(), Remove: c.toRemove(), Stays: c.stays}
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

type whereabouts int

const (
	inPlace whereabouts = iota
	edited
	deleted
	moved
	replaced
	taken
)

type foundFile struct {
	is   whereabouts
	data []byte
	at   time.Time
}

type found struct {
	files    map[string]foundFile
	copied   map[string][]byte
	changed  bool
	finished bool
}

func (c *conversion) examine(r *record, old bool) (*found, error) {
	l := &found{files: map[string]foundFile{}, copied: map[string][]byte{}}
	p := newPlacing(newConversion(c.w, func(string, ...any) {}))
	if err := p.read(); err != nil {
		return nil, err
	}
	listed := map[string]oldFile{}
	for _, f := range p.files {
		listed[f.rel] = f
	}
	read := func(rel string) (foundFile, error) {
		if f, ok := listed[rel]; ok {
			return foundFile{data: f.data, at: f.at}, nil
		}
		f, err := p.onDisk(rel)
		return foundFile{data: f.data, at: f.at}, err
	}
	put, sums := map[string]string{}, map[string]string{}
	for _, f := range r.Files {
		sums[f.From] = f.Old
		if f.To != "" {
			put[fold(f.To)] = f.New
		}
	}
	var there, same []bool
	for _, rel := range r.Remove {
		_, err := os.Lstat(c.w.abs(rel))
		there = append(there, !notThere(err))
		now, err := read(rel)
		same = append(same, err != nil || Version(now.data) == sums[rel])
	}
	left := slices.Contains(there, true)
	loose := !old && !left || r.Computer == "" || r.Computer != thisComputer()
	reach := removedUpTo(there, same, r.Removing)
	if loose {
		reach = len(r.Remove)
	}
	l.finished = !left && (loose || r.Removing > 0)
	wasRemoved := func(rel string) bool {
		return slices.ContainsFunc(r.Remove[:reach], func(gone string) bool { return rel == gone || strings.HasPrefix(rel, gone+"/") })
	}
	for _, f := range r.Files {
		now, err := read(f.From)
		want, target := put[fold(f.From)]
		_, known := newPlace(f.From, now.data)
		switch sum := Version(now.data); {
		case notThere(err) && target && want == "":
			now.is = replaced
		case notThere(err) && (f.Gone || wasRemoved(f.From)):
			now.is = moved
		case notThere(err) && loose:
			now.is = taken
		case notThere(err):
			now.is = deleted
		case err != nil:
			return nil, err
		case sum == f.Old:
		case target && sum == want:
			now.is = replaced
		case target && !known:
			now.is = taken
		default:
			now.is = edited
		}
		l.files[f.From] = now
		b, _, err := c.fromCopy(r, f.From, f.Old)
		if err != nil {
			return nil, err
		}
		if b != nil {
			l.copied[f.From] = b
		} else if _, err := os.Lstat(c.w.abs(r.Copy + "/" + f.From)); !notThere(err) {
			l.changed = true
		}
		l.changed = l.changed || now.is == edited || now.is == deleted
	}
	added := func(rel string) bool {
		_, known := l.files[rel]
		_, target := put[fold(rel)]
		return !known && !target && !slices.Contains(r.Stays, rel)
	}
	l.changed = l.changed || slices.ContainsFunc(p.files, func(f oldFile) bool { return added(f.rel) }) ||
		slices.ContainsFunc(p.c.layouts, func(w Write) bool { return added(w.Rel) })
	return l, nil
}

func removedUpTo(there, same []bool, most int) int {
	if most < len(there) {
		return most
	}
	odd := 0
	for _, is := range there {
		if !is {
			odd++
		}
	}
	reach, least := 0, odd
	for i, is := range there {
		if !is {
			odd--
		} else if same[i] {
			odd++
		}
		if odd < least {
			reach, least = i+1, odd
		}
	}
	return reach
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

func (c *conversion) resume(r *record, old bool) error {
	l, err := c.examine(r, old)
	if err != nil {
		return err
	}
	switch {
	case !l.changed:
		return c.carryOn(r, l)
	case l.finished:
		return nil
	}
	return c.startOver(r, l)
}

func (c *conversion) carryOn(r *record, l *found) error {
	c.record, c.into, c.copies = r, r.Copy, l.copied
	for _, f := range r.Files {
		if f.To == "" && layout.IsRootLayout(f.From) {
			continue
		}
		now := l.files[f.From]
		m := move{from: f.From, to: f.To, old: now.data, new: now.data, at: now.at, put: f.To != "", gone: now.is != inPlace, drop: f.New == ""}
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

func (c *conversion) startOver(r *record, l *found) error {
	c.logf("configuration folder: it changed after a conversion that stopped half way; the conversion starts over")
	if slices.ContainsFunc(r.Files, func(f recordFile) bool { return f.Gone }) {
		c.sweep(r, func(f recordFile) string { return f.From })
	}
	r.Computer, r.Removing = thisComputer(), 0
	for i, f := range r.Files {
		r.Files[i].Gone = l.files[f.From].is == moved
	}
	if err := c.writeRecord(r); err != nil {
		return err
	}
	for i, f := range r.Files {
		if !f.Gone {
			continue
		}
		data, at, err := c.fromCopy(r, f.From, f.Old)
		if err == nil && data != nil {
			err = c.w.putAt(f.From, data, at)
			r.Files[i].Gone = err != nil
		}
		if err != nil {
			return errors.Join(pathError(err), c.writeRecord(r))
		}
	}
	if err := c.writeRecord(r); err != nil {
		return err
	}
	return c.takeBack(r, l)
}

func (c *conversion) undo(r *record) error {
	l, err := c.examine(r, true)
	if err != nil {
		return err
	}
	return c.takeBack(r, l)
}

func (c *conversion) takeBack(r *record, l *found) error {
	hold := func(f recordFile) bool {
		switch l.files[f.From].is {
		case inPlace, edited:
			return false
		case taken:
			return true
		}
		return l.copied[f.From] == nil
	}
	for _, f := range r.Files {
		if !inSet(f.To) {
			continue
		}
		sum, err := c.sumOf(f.To)
		if err != nil {
			return err
		}
		if hold(f) || sum != "" && sum != f.New && sum != f.Before {
			c.held[path.Dir(f.To)] = true
		}
	}
	for _, f := range slices.Backward(r.Files) {
		if f.To == "" {
			continue
		}
		if hold(f) || inSet(f.To) && c.held[path.Dir(f.To)] {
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
	c.sweep(r, func(f recordFile) string { return f.To })
	c.removeEmpty(r.Folders)
	return c.forget()
}

func (c *conversion) sweep(r *record, of func(recordFile) string) {
	names := map[string]map[string]bool{}
	add := func(rel string) {
		dir := path.Dir(rel)
		if names[dir] == nil {
			names[dir] = map[string]bool{}
		}
		names[dir][fold(path.Base(rel))] = true
	}
	add(startedFile)
	for _, f := range r.Files {
		add(r.Copy + "/" + f.From)
		if rel := of(f); rel != "" {
			add(rel)
		}
	}
	for dir, known := range names {
		entries, _ := os.ReadDir(c.w.abs(dir))
		for _, e := range entries {
			if m := tempName.FindStringSubmatch(e.Name()); m != nil && known[fold(m[1])] {
				os.Remove(c.w.abs(dir + "/" + e.Name()))
			}
		}
	}
}
