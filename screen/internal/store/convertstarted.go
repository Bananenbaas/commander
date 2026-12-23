// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/BurntSushi/toml"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

const (
	startedName = "conversion-started.toml"
	startedFile = paths.Changed + "/" + startedName
)

type startedPut struct {
	From     string `toml:"from"`
	To       string `toml:"to"`
	Sum      string `toml:"sum"`
	Replaced bool   `toml:"replaced,omitempty"`
}

type started struct {
	Copy     string       `toml:"copy"`
	Computer string       `toml:"computer"`
	Files    []startedPut `toml:"file"`
}

func (s *started) usable() bool {
	local := func(rel string) bool { return filepath.IsLocal(filepath.FromSlash(rel)) }
	return path.Dir(s.Copy) == paths.Changed && copyName.MatchString(fold(path.Base(s.Copy))) &&
		!slices.ContainsFunc(s.Files, func(f startedPut) bool { return !local(f.From) || !local(f.To) })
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

func (c *conversion) readStarted() (*started, error) {
	data, err := os.ReadFile(c.w.abs(startedFile))
	if notThere(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := &started{}
	err = toml.Unmarshal(data, s)
	if err == nil && !s.usable() {
		err = errors.New("it names other paths than a conversion does")
	}
	if err != nil {
		c.logf("configuration folder: %s is not used: %v", startedFile, err)
		return nil, nil
	}
	return s, nil
}

func (c *conversion) writeStarted(s *started) error {
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(s); err != nil {
		return err
	}
	return c.w.put(startedFile, b.Bytes())
}

func (c *conversion) forget() error {
	p := c.w.abs(startedFile)
	if _, err := os.Lstat(p); err != nil {
		if notThere(err) {
			return nil
		}
		return err
	}
	aside := c.w.abs(paths.Changed + "/." + startedName + ".tmp-0")
	err := c.w.rename(p, aside)
	os.Remove(aside)
	return err
}

func (c *conversion) start() error {
	s := &started{Copy: c.into, Computer: thisComputer()}
	if c.started != nil {
		s.Files = slices.Clone(c.started.Files)
	}
	some := false
	for _, m := range c.moves {
		if !m.put {
			continue
		}
		some = true
		_, err := os.Lstat(c.w.abs(m.to))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		f := startedPut{From: m.from, To: m.to, Sum: Version(m.new), Replaced: err == nil}
		i := slices.IndexFunc(s.Files, func(o startedPut) bool { return fold(o.To) == fold(m.to) })
		if i < 0 {
			s.Files = append(s.Files, f)
			continue
		}
		f.Replaced = s.Files[i].Replaced
		s.Files[i] = f
	}
	if !some {
		return nil
	}
	if err := c.writeStarted(s); err != nil {
		return errors.Join(pathError(err), c.settle())
	}
	return nil
}

func (c *conversion) settle() error {
	if c.started != nil {
		return pathError(c.writeStarted(c.started))
	}
	return pathError(c.forget())
}

func (c *conversion) resume() error {
	s, err := c.readStarted()
	if err != nil || s == nil {
		return err
	}
	copies, err := filesIn(c.w.abs(s.Copy))
	if err != nil && !notThere(err) {
		return err
	}
	same, err := c.unchanged(s, copies)
	if err != nil {
		return err
	}
	if same {
		c.started = s
		return nil
	}
	c.logf("configuration folder: it changed after a conversion that stopped half way; the conversion starts over")
	return c.takeBack(s, copies)
}

func (c *conversion) unchanged(s *started, copies map[string][]byte) (bool, error) {
	p := newPlacing(&conversion{w: c.w, logf: c.logf})
	if err := p.read(); err != nil {
		return false, err
	}
	put := map[string]string{}
	for _, f := range s.Files {
		put[fold(f.To)] = f.Sum
	}
	known := func(rel string, data []byte) bool {
		b, ok := copies[rel]
		return ok && bytes.Equal(b, data) || put[fold(rel)] == Version(data)
	}
	for _, f := range p.files {
		if !known(f.rel, f.data) {
			return false, nil
		}
	}
	_, own, ok := copyOf(copies, "settings.toml")
	for _, w := range p.c.roots {
		if !known(w.Rel, w.Data) && !(ok && fold(w.Rel) == movedLayout && bytes.Equal(w.Data, own)) {
			return false, nil
		}
	}
	for rel := range copies {
		data, err := os.ReadFile(c.w.abs(rel))
		switch {
		case notThere(err):
			if !tempName.MatchString(path.Base(rel)) {
				return false, nil
			}
		case err != nil:
			return false, err
		case !known(rel, data):
			return false, nil
		}
	}
	return true, nil
}

func copyOf(copies map[string][]byte, rel string) (at string, data []byte, ok bool) {
	if data, ok := copies[rel]; ok {
		return rel, data, true
	}
	for at, data := range copies {
		if strings.EqualFold(at, rel) {
			return at, data, true
		}
	}
	return "", nil, false
}

func (c *conversion) takeBack(s *started, copies map[string][]byte) error {
	here := s.Computer != "" && s.Computer == thisComputer()
	var dirs []string
	for _, f := range slices.Backward(s.Files) {
		p := c.w.abs(f.To)
		now, err := os.ReadFile(p)
		if notThere(err) {
			continue
		}
		if err != nil {
			return err
		}
		if _, ok := copies[f.From]; !ok || Version(now) != f.Sum {
			continue
		}
		if _, err := os.Stat(c.w.abs(f.From)); err != nil && !notThere(err) {
			return err
		} else if err != nil && !here {
			continue
		}
		if !f.Replaced {
			if err := c.removeRetrying(p); err != nil {
				return err
			}
			for dir := path.Dir(f.To); dir != "."; dir = path.Dir(dir) {
				dirs = append(dirs, dir)
			}
			continue
		}
		rel, data, ok := copyOf(copies, f.To)
		if !ok {
			continue
		}
		fi, err := os.Stat(c.w.abs(s.Copy + "/" + rel))
		if err != nil {
			return err
		}
		if err := c.w.putAt(rel, data, fi.ModTime()); err != nil {
			return err
		}
	}
	c.removeEmpty(dirs)
	c.fresh = true
	return c.forget()
}
