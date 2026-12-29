// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/folder"
)

const removed = "backup/removed-plugins/"

func (s Store) Vacant(id string) error {
	if !action.ValidID(id) || !validName(id) {
		return fs.ErrInvalid
	}
	if err := s.safe(folder.Plugins + "/" + id); err != nil {
		return err
	}
	list, err := os.ReadDir(s.path(folder.Plugins))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, entry := range list {
		if strings.EqualFold(entry.Name(), id) {
			return fs.ErrExist
		}
	}
	return nil
}

func (x *Exchange) membershipMoves(live, incoming string) []move {
	saved := removed + x.ID
	var steps []move
	if x.Older {
		steps = append(steps, move{previous + x.ID, work + "/discard"})
	}
	if x.Icons {
		steps = append(steps, move{preferences + x.ID, work + "/old-icons"})
	}
	if x.Install {
		if x.Data != "" {
			steps = append(steps, move{saved + "/" + x.Data, incoming + "/" + x.Data})
		}
		if x.Record {
			steps = append(steps, move{work + "/icons", preferences + x.ID})
		}
		return append(steps, move{incoming, live})
	}
	if x.Aside != "" {
		steps = append(steps, move{saved, removed + x.Aside})
	} else if x.Removed {
		steps = append(steps, move{saved, work + "/removed"})
		if x.Empty != "" {
			steps = append(steps, move{live + "/" + x.Empty, work + "/empty"})
		}
		if x.Data != "" {
			steps = append(steps, move{work + "/removed/" + x.Data, live + "/" + x.Data})
		}
	}
	return append(steps, move{live, saved})
}

func (s Store) BeginInstall(id, files string) (*Exchange, error) {
	return s.beginMembership(id, true, files)
}

func (s Store) BeginRemoval(id string) (*Exchange, error) {
	return s.beginMembership(id, false, "")
}

func (x *Exchange) recordFiles(files string) error {
	s := x.store
	if err := s.safe(preferences + x.ID); err != nil {
		return err
	}
	if err := os.MkdirAll(s.path(preferences), 0700); err != nil {
		return err
	}
	if err := os.Mkdir(s.path(work+"/icons"), 0700); err != nil {
		return err
	}
	x.Record = true
	return writeHistory(s.path(work+"/icons"), History{Files: files})
}

func (s Store) beginMembership(id string, install bool, files string) (*Exchange, error) {
	if !action.ValidID(id) || !validName(id) {
		return nil, fs.ErrInvalid
	}
	live := folder.Plugins + "/" + id
	if install {
		if err := s.Vacant(id); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(s.path(folder.Plugins), 0700); err != nil {
			return nil, err
		}
	} else if _, err := s.prepare(id); err != nil {
		return nil, err
	}
	if err := s.safe(removed + id); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.path(removed), 0700); err != nil {
		return nil, err
	}
	x := &Exchange{ID: id, store: s, Install: install, Remove: !install}
	var err error
	if x.Older, err = s.checkExisting(previous+id, true); err != nil {
		return nil, err
	}
	if x.Icons, err = s.checkExisting(preferences+id, true); err != nil {
		return nil, err
	}
	if x.Removed, err = s.checkExisting(removed+id, !install); err != nil {
		return nil, err
	}
	if x.Older {
		if d, err := dataName(s.Previous(id)); err != nil || d != "" {
			return nil, fs.ErrInvalid
		}
	}
	if err := x.checkFolders(live); err != nil {
		return nil, err
	}
	if install {
		if err := x.recordFiles(files); err != nil {
			return nil, err
		}
	}
	if err := x.record(); err != nil {
		return nil, err
	}
	return x, nil
}

func (s Store) checkExisting(name string, moving bool) (bool, error) {
	found, err := s.present(name)
	if found && moving && err == nil {
		err = s.movable(name)
	}
	return found, err
}

func (x *Exchange) checkFolders(live string) error {
	s := x.store
	if x.Removed {
		name, err := dataName(s.path(removed + x.ID))
		if err != nil {
			return err
		}
		x.Data = name
		if x.Install && name != "" {
			if err := s.movable(removed + x.ID + "/" + name); err != nil {
				return err
			}
		}
	}
	if x.Install {
		incoming := work + "/incoming/" + x.ID
		if err := s.safe(incoming); err != nil {
			return err
		}
		if d, err := dataName(s.path(incoming)); err != nil || d != "" {
			return fs.ErrInvalid
		}
		return nil
	}
	if err := s.safe(live); err != nil {
		return err
	}
	if err := x.keepData(live); err != nil {
		return err
	}
	return s.movable(live)
}

func (x *Exchange) keepData(live string) error {
	s := x.store
	name, err := dataName(s.path(live))
	if err != nil || name == "" || x.Data == "" {
		return err
	}
	used, err := s.hasFiles(live + "/" + name)
	if err != nil {
		return err
	}
	older, err := s.hasFiles(removed + x.ID + "/" + x.Data)
	if err != nil {
		return err
	}
	if older && !used {
		x.Empty = name
		return nil
	}
	x.Data = ""
	if older {
		x.Aside, err = s.freeName(x.ID)
	}
	return err
}

func (s Store) hasFiles(name string) (bool, error) {
	found := false
	err := filepath.WalkDir(s.path(name), func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			found = true
			return fs.SkipAll
		}
		return err
	})
	return found, err
}

func (s Store) freeName(id string) (string, error) {
	for n := 2; ; n++ {
		name := fmt.Sprintf("%s.%d", id, n)
		if _, err := os.Lstat(s.path(removed + name)); errors.Is(err, fs.ErrNotExist) {
			return name, nil
		} else if err != nil {
			return "", err
		}
	}
}

func (s Store) movable(name string) error {
	return filepath.WalkDir(s.path(name), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return errors.Join(err, fs.ErrInvalid)
		}
		if s.CheckMove != nil {
			return s.CheckMove(path)
		}
		return nil
	})
}

func (x *Exchange) Finish() error {
	if x.store.Forget != nil {
		if err := x.store.Forget(x.ID, x.Install); err != nil {
			return err
		}
	}
	return x.Commit()
}
