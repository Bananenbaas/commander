// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

const work = "backup/.plugin-update"
const journal = "backup/plugin-update.json"
const previous = "backup/plugins/"
const preferences = "backup/plugin-icons/"

var errUnsafe = errors.New("Commander doesn't use it")

type Store struct {
	Archive     *Archive
	Forget      func(string, bool) error
	CheckMove   func(string) error
	Fingerprint func(string) (string, error)
	Dir         string
	Source      Source
	Now         func() time.Time
	Logf        func(string, ...any)
	IconOK      func([]byte) bool
}

func New(dir, version string, now func() time.Time, logf func(string, ...any)) Store {
	if now == nil {
		now = time.Now
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	client := &update.Client{UserAgent: "Commander/" + version, Logf: logf}
	return Store{Dir: dir, Source: client.PluginSource, Now: now, Logf: logf}
}

func (s Store) path(name string) string { return filepath.Join(s.Dir, filepath.FromSlash(name)) }

func (s Store) safe(name string) error {
	if !fs.ValidPath(name) {
		return fs.ErrInvalid
	}
	path := ""
	for _, part := range strings.Split(name, "/") {
		path = filepath.ToSlash(filepath.Join(path, part))
		info, err := os.Lstat(s.path(path))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || (path != name && !info.IsDir()) {
			return fmt.Errorf("%s is a link or not a folder: %w", path, errUnsafe)
		}
	}
	return nil
}

func (s Store) read(name string, dst any) error {
	if err := s.safe("backup/" + name); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.path("backup"))
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2*maxList {
		return fs.ErrInvalid
	}
	b, err := io.ReadAll(io.LimitReader(f, 2*maxList+1))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

func (s Store) write(name string, b []byte) error {
	if err := s.safe("backup/" + name); err != nil {
		return err
	}
	if err := os.MkdirAll(s.path("backup"), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.path("backup"), ".write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), s.path("backup/"+name))
}

func (s Store) Previous(id string) string { return s.path(previous + id) }

func (s Store) Exists(name string) bool {
	if s.safe(name) != nil {
		return false
	}
	st, err := os.Lstat(s.path(name))
	return err == nil && st.IsDir()
}

func (s Store) HasPrevious(id string) bool {
	return action.ValidID(id) && s.Exists(previous+id)
}

func (s Store) Version(id string) string {
	if !action.ValidID(id) || !s.Exists(folder.Plugins+"/"+id) {
		return ""
	}
	return Installed(s.path(folder.Plugins+"/"+id), id)
}

func dataName(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	name := ""
	for _, e := range entries {
		if strings.EqualFold(e.Name(), "data") {
			if !e.IsDir() || name != "" {
				return "", errors.New("invalid data folder")
			}
			name = e.Name()
		}
	}
	return name, nil
}

func (s Store) Clean() error {
	if err := s.safe(work); err != nil {
		return err
	}
	if _, err := os.Lstat(s.path(journal)); !errors.Is(err, fs.ErrNotExist) {
		return errors.New("unfinished plugin exchange")
	}
	if _, err := os.Lstat(s.path(work)); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	root, err := os.OpenRoot(s.path("backup"))
	if err != nil {
		return err
	}
	defer root.Close()
	err = fs.WalkDir(root.FS(), ".plugin-update", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		parent := filepath.ToSlash(filepath.Dir(path))
		protected := parent == ".plugin-update/outgoing" || parent == ".plugin-update/discard" || strings.HasPrefix(parent, ".plugin-update/incoming/") && strings.Count(parent, "/") == 2
		if d.Type()&fs.ModeSymlink != 0 || protected && strings.EqualFold(d.Name(), "data") {
			return fmt.Errorf("refusing to remove %q", path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return root.RemoveAll(".plugin-update")
}

func (s Store) prepare(id string) (string, error) {
	if !action.ValidID(id) || !validName(id) {
		return "", fs.ErrInvalid
	}
	if err := s.Clean(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(s.path("backup"), 0700); err != nil {
		return "", err
	}
	if err := os.Mkdir(s.path(work), 0700); err != nil {
		return "", err
	}
	return s.path(work), nil
}

func (s Store) Restore(id string) (string, error) {
	if !s.HasPrevious(id) || !s.Exists(folder.Plugins+"/"+id) {
		return "", fs.ErrNotExist
	}
	if _, err := s.prepare(id); err != nil {
		return "", err
	}
	return s.Previous(id), nil
}
