// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

type History struct {
	Failed  string
	Failure string
	Skipped string
	From    string
	Changed bool
	Keep    bool
	Back    bool
	Files   string
	Before  string
	Saved   string
}

type Files struct{ Was, Now string }

func (h History) next(from string, restore bool, files Files) History {
	n := History{From: from, Saved: h.Saved, Keep: h.Keep, Back: restore, Skipped: h.Skipped, Failed: h.Failed, Failure: h.Failure}
	if restore && from != "unknown" && (n.Skipped == "" || Newer(from, n.Skipped)) {
		n.Skipped = from
	}
	if h.Files == files.Was {
		n.Before = h.Files
	}
	if !restore || h.Before == files.Now {
		n.Files = files.Now
	}
	return n
}

func (s Store) History(id string) History {
	var h History
	if action.ValidID(id) {
		s.read("plugin-icons/"+id+"/choice.json", &h)
	}
	return h
}

func (s Store) RecordFailure(id, version, message string) error {
	if !action.ValidID(id) {
		return fs.ErrInvalid
	}
	dir := preferences + id
	if err := s.safe(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(s.path(dir), 0700); err != nil {
		return err
	}
	h := s.History(id)
	if h.Failed != "" && Newer(h.Failed, version) {
		return nil
	}
	h.Failed, h.Failure = version, message
	return s.saveChoice(id, h)
}

func (s Store) ChooseIcons(id string, use bool) error {
	h := s.History(id)
	if !h.Changed && !h.Keep {
		return errors.New("no icon choice")
	}
	h.Keep = !use
	h.Changed = false
	return s.saveChoice(id, h)
}

func (s Store) saveChoice(id string, h History) error {
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return s.write("plugin-icons/"+id+"/choice.json", b)
}

func (s Store) IconDir(id, name, dir string) string {
	if h := s.History(id); !h.Keep && !h.Changed {
		return dir
	}
	base := preferences + id
	if s.safe(base+"/"+name) != nil {
		return dir
	}
	if st, err := os.Lstat(s.path(base + "/" + name)); err == nil && st.Mode().IsRegular() {
		return s.path(base)
	}
	return dir
}

func icon(dir, name string) []byte {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	st, err := root.Lstat(name)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return nil
	}
	f, err := root.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
	if err != nil || len(b) > 1<<20 {
		return nil
	}
	return b
}

func (s Store) stageIcons(id string, h History, old, next string) error {
	dst := s.path(work + "/icons")
	if err := os.Mkdir(dst, 0700); err != nil {
		return err
	}
	for _, folder := range []string{"symbols", "pictures"} {
		if err := os.Mkdir(filepath.Join(dst, folder), 0700); err != nil {
			return err
		}
		if err := s.safe("plugins/" + id + "/" + folder); err != nil {
			return err
		}
		entries, err := os.ReadDir(filepath.Join(old, folder))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			key, png := strings.CutSuffix(entry.Name(), ".png")
			if !png || !action.ValidID(key) {
				continue
			}
			name := folder + "/" + entry.Name()
			before := icon(s.IconDir(id, name, old), name)
			after := icon(next, name)
			if before == nil || after == nil || s.IconOK != nil && (!s.IconOK(before) || !s.IconOK(after)) {
				continue
			}
			if !h.Back && !bytes.Equal(before, after) {
				h.Changed = true
			}
			if err := os.WriteFile(filepath.Join(dst, name), before, 0600); err != nil {
				return err
			}
		}
	}
	return writeHistory(dst, h)
}

func writeHistory(dst string, h History) error {
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dst, "choice.json"), b, 0600)
}
