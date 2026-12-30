// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/folder"
)

type Exchange struct {
	ID      string
	Install bool
	Remove  bool
	Removed bool
	Restore bool
	Older   bool
	Icons   bool
	Data    string
	Empty   string
	Aside   string
	Prior   string
	Record  bool
	Step    int
	store   Store
}

type move struct{ from, to string }

const (
	moveTries = 20
	moveWait  = 150 * time.Millisecond
)

func (x *Exchange) moves() []move {
	live := folder.Plugins + "/" + x.ID
	prev := previous + x.ID
	incoming := work + "/incoming/" + x.ID
	icons := preferences + x.ID
	if x.Install || x.Remove {
		return x.membershipMoves(live, incoming)
	}
	var out []move
	if x.Restore {
		incoming = prev
	} else if x.Older {
		out = append(out, x.previousMove())
	}
	out = append(out, move{live, work + "/outgoing"})
	if x.Data != "" {
		out = append(out, move{work + "/outgoing/" + x.Data, incoming + "/" + x.Data})
	}
	out = append(out, move{incoming, live}, move{work + "/outgoing", prev})
	if x.Icons {
		out = append(out, move{icons, work + "/old-icons"})
	}
	return append(out, move{work + "/icons", icons})
}

func (x *Exchange) previousMove() move {
	to := work + "/discard"
	if x.Prior != "" {
		to = removed + x.Prior
	}
	return move{previous + x.ID, to}
}

func (s Store) matches(name, files string) bool {
	if files == "" || s.Fingerprint == nil {
		return false
	}
	fp, err := s.Fingerprint(s.path(name))
	return err == nil && fp == files
}

func (x *Exchange) keepPrevious(before string) error {
	s := x.store
	if !x.Older || x.Restore || s.matches(previous+x.ID, before) {
		return nil
	}
	if err := s.safe(strings.TrimSuffix(removed, "/")); err != nil {
		return err
	}
	if err := os.MkdirAll(s.path(removed), 0700); err != nil {
		return err
	}
	var err error
	x.Prior, err = s.freeName(x.ID, "")
	return err
}

func (s Store) Begin(id string, restore bool, from string, files Files) (*Exchange, error) {
	if !action.ValidID(id) || !validName(id) {
		return nil, fs.ErrInvalid
	}
	for _, name := range []string{previous + id, preferences + id, folder.Plugins + "/" + id, work} {
		if err := s.safe(name); err != nil {
			return nil, err
		}
	}
	for _, dir := range []string{previous, preferences} {
		if err := os.MkdirAll(s.path(dir), 0700); err != nil {
			return nil, err
		}
	}
	live := folder.Plugins + "/" + id
	data, err := dataName(s.path(live))
	if err != nil {
		return nil, err
	}
	x := &Exchange{ID: id, Data: data, Restore: restore, Older: s.HasPrevious(id), Icons: s.Exists(preferences + id), store: s}
	if x.Older {
		if d, err := dataName(s.Previous(id)); err != nil || d != "" {
			return nil, errors.New("previous plugin has data or can't be read")
		}
	}
	incoming := work + "/incoming/" + id
	if restore {
		incoming = previous + id
	}
	if err := s.safe(incoming); err != nil {
		return nil, err
	}
	if d, err := dataName(s.path(incoming)); err != nil || d != "" {
		return nil, errors.New("incoming plugin has data or can't be read")
	}
	if from == "" {
		from = "unknown"
	}
	h := s.History(id)
	if err := x.keepPrevious(h.Before); err != nil {
		return nil, err
	}
	if err := s.stageIcons(id, h.next(from, restore, files), s.path(live), s.path(incoming)); err != nil {
		return nil, err
	}
	if err := x.record(); err != nil {
		return nil, err
	}
	return x, nil
}

func (x *Exchange) record() error {
	b, err := json.Marshal(x)
	if err != nil {
		return err
	}
	return x.store.write("plugin-update.json", b)
}

func (s Store) present(name string) (bool, error) {
	if err := s.safe(name); err != nil {
		return false, err
	}
	st, err := os.Lstat(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !st.IsDir() {
		return false, fs.ErrInvalid
	}
	return true, nil
}

func (s Store) move(from, to string) error {
	if err := s.safe(from); err != nil {
		return err
	}
	if exists, err := s.present(to); err != nil || exists {
		return errors.Join(err, fs.ErrExist)
	}
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return err
	}
	defer root.Close()
	s.Logf("plugin exchange: moving %s to %s", from, to)
	for tries := 0; ; tries++ {
		err = root.Rename(from, to)
		if err == nil || tries == moveTries || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrExist) {
			return err
		}
		time.Sleep(moveWait)
	}
}

func (x *Exchange) Apply() error {
	for i, m := range x.moves() {
		exists, err := x.store.present(m.to)
		if err != nil || exists {
			return errors.Join(err, fs.ErrExist)
		}
		x.Step = i + 1
		if err := x.record(); err != nil {
			x.Step--
			return err
		}
		if err := x.store.move(m.from, m.to); err != nil {
			return err
		}
	}
	return nil
}

func (x *Exchange) Undo() error {
	if !x.Install && !x.Remove && x.Step == len(x.moves()) && x.Data == "" && x.store.Exists(folder.Plugins+"/"+x.ID) {
		name, err := dataName(x.store.path(folder.Plugins + "/" + x.ID))
		if err != nil {
			return err
		}
		if name != "" {
			x.Data = name
			x.Step++
			if err := x.record(); err != nil {
				return err
			}
		}
	}
	steps := x.moves()
	for x.Step > 0 {
		m := steps[x.Step-1]
		exists, err := x.store.present(m.from)
		if err != nil {
			return err
		}
		moved, err := x.store.present(m.to)
		if err != nil {
			return err
		}
		if exists && moved {
			return fmt.Errorf("both %s and %s are there", m.from, m.to)
		}
		if !exists {
			if err := x.store.move(m.to, m.from); err != nil {
				return err
			}
		}
		x.Step--
		if err := x.record(); err != nil {
			return err
		}
	}
	return x.Commit()
}

func (x *Exchange) Commit() error {
	if err := os.Remove(x.store.path(journal)); err != nil {
		return err
	}
	if err := x.store.Clean(); err != nil {
		x.store.Logf("plugin %s: cleaning up: %v", x.ID, err)
	}
	return nil
}

func (x *Exchange) valid() bool {
	for _, name := range []string{x.Data, x.Empty} {
		if name != "" && !strings.EqualFold(name, "data") {
			return false
		}
	}
	for _, name := range []string{x.Aside, x.Prior} {
		if name != "" && (!strings.HasPrefix(name, x.ID+".") || !validName(name)) {
			return false
		}
	}
	return action.ValidID(x.ID) && validName(x.ID) && x.Step >= 0 && x.Step <= len(x.moves())
}

func (s Store) Recover(approved func(string) bool) (string, error) {
	var x Exchange
	err := s.read("plugin-update.json", &x)
	for tries := 0; tries < moveTries && err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, errUnsafe); tries++ {
		time.Sleep(moveWait)
		x = Exchange{}
		err = s.read("plugin-update.json", &x)
	}
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if cleanErr := s.Clean(); cleanErr != nil {
				s.Logf("plugin exchange: cleaning up after restart: %v", cleanErr)
			}
			return "", nil
		}
		return "", err
	}
	x.store = s
	if !x.valid() {
		return "", fmt.Errorf("invalid plugin exchange journal")
	}
	s.Logf("plugin %s: recovering after step %d", x.ID, x.Step)
	if x.Install || x.Remove {
		if x.Install && x.Remove || x.Restore {
			return "", fs.ErrInvalid
		}
		if x.Step == len(x.moves()) {
			last := x.moves()[x.Step-1]
			exists, err := s.present(last.from)
			if err != nil {
				return x.ID, err
			}
			if !exists && s.Exists(last.to) {
				return x.ID, x.Finish()
			}
		}
		return x.ID, x.Undo()
	}
	if x.Step == len(x.moves()) && s.Exists(previous+x.ID) && s.Exists(preferences+x.ID) && !s.Exists(work+"/icons") && approved(x.ID) {
		return x.ID, x.Commit()
	}
	return x.ID, x.Undo()
}
