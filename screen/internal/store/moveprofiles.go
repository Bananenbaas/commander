// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func profilesOf(cfg *layout.Config) []*layout.Game {
	var all []*layout.Game
	if cfg.Desktop != nil {
		all = append(all, cfg.Desktop)
	}
	for i := range cfg.Games {
		all = append(all, &cfg.Games[i])
	}
	return all
}

func PlacesVersion(cfg *layout.Config) string {
	var lines []string
	if cfg.Desktop == nil {
		lines = append(lines, fmt.Sprintf("%s %d", desktopRel, cfg.DesktopProfile()))
	}
	for _, g := range profilesOf(cfg) {
		if g.KB7 != nil {
			lines = append(lines, fmt.Sprintf("%s/%s %d", paths.Profiles, strings.ToLower(filepath.Base(g.File)), *g.KB7))
		}
	}
	slices.Sort(lines)
	return Version([]byte(strings.Join(lines, "\n")))
}

func MoveProfiles(dir, base string, places int, to map[string]byte) (Result, error) {
	saveMu.Lock()
	defer saveMu.Unlock()
	v, err := openView(dir, viewOpts{rewrite: true, pin: true})
	if err != nil {
		return Result{}, err
	}
	if PlacesVersion(v.cfg) != base {
		return Result{}, ErrChanged
	}
	moves, err := v.movesTo(places, to)
	if err != nil {
		return Result{}, err
	}
	writes, record, err := v.moved(moves)
	if err != nil {
		return Result{}, err
	}
	cfg, err := layout.LoadWith(v.abs, v.files(writes))
	if err != nil {
		return Result{}, otherFile(err)
	}
	res := Result{Change: max(v.change(), changeOf(v.cfg, cfg, len(writes) > 0))}
	if err := v.commitRewrite(&res); err != nil {
		return res, err
	}
	if err := commitMoves(v.abs, writes, record, base, PlacesVersion(cfg), &res); err != nil {
		return res, err
	}
	res.Version = PlacesVersion(cfg)
	return res, nil
}

func (v *view) movesTo(places int, to map[string]byte) (map[*layout.Game]byte, error) {
	moves := map[*layout.Game]byte{}
	for id, place := range to {
		g := v.gameWith(id)
		if g == nil || g.KB7 == nil {
			return nil, ErrChanged
		}
		if int(place) >= places {
			return nil, fmt.Errorf("store: there is no place %d", place)
		}
		if *g.KB7 != place {
			moves[g] = place
		}
	}
	taken := map[byte]*layout.Game{}
	for _, g := range profilesOf(v.cfg) {
		if g.KB7 == nil {
			continue
		}
		place, isMoved := moves[g]
		if !isMoved {
			place = *g.KB7
		}
		if other := taken[place]; other != nil {
			return nil, fmt.Errorf("store: %s and %s can't both have place %d", other.Name, g.Name, place)
		}
		taken[place] = g
	}
	return moves, nil
}

func (v *view) moved(moves map[*layout.Game]byte) (writes []Write, record *layout.Moving, err error) {
	record = &layout.Moving{}
	for _, g := range profilesOf(v.cfg) {
		to, ok := moves[g]
		if !ok {
			continue
		}
		rel := v.relOf(g.File)
		was, err := v.read(rel)
		if err != nil {
			return nil, nil, err
		}
		data, err := withPlace(was, to)
		if err != nil {
			return nil, nil, otherFile(fmt.Errorf("%s: %w", rel, err))
		}
		writes = append(writes, Write{Rel: rel, Data: data, had: had(was)})
		record.Profiles = append(record.Profiles, layout.MovingProfile{File: rel, From: int64(*g.KB7), To: int64(to)})
	}
	return writes, record, nil
}

func withPlace(data []byte, to byte) ([]byte, error) {
	gf, err := layout.DecodeGameFile(data)
	if err != nil {
		return nil, err
	}
	if gf.Devices == nil {
		gf.Devices = map[string]any{}
	}
	putOnKB7(gf.Devices, &to)
	return gf.Encode()
}

func commitMoves(abs string, writes []Write, record *layout.Moving, before, after string, res *Result) error {
	if len(writes) < 2 {
		return commitAll(abs, writes, res)
	}
	data, err := record.Encode()
	if err != nil {
		return err
	}
	w := newSaveWriter(abs)
	for _, wr := range writes {
		if err := w.unchanged(wr.Rel, wr.had); err != nil {
			return err
		}
	}
	if err := w.put(layout.MovingFile, data); err != nil {
		return err
	}
	if err := commitAll(abs, writes, res); err != nil {
		cfg, loadErr := layout.Load(abs)
		if loadErr == nil && PlacesVersion(cfg) == after {
			appdata.Notef("configuration folder: the new places are in %s, and the next save puts them in the game files: %v", layout.MovingFile, err)
			res.Written = true
			return nil
		}
		if loadErr != nil || PlacesVersion(cfg) != before {
			appdata.Notef("configuration folder: %s stays until the next save: %v", layout.MovingFile, errors.Join(err, loadErr))
			return err
		}
		removeRecord(w)
		return err
	}
	removeRecord(w)
	return nil
}

func removeRecord(w *writer) {
	pause := 10 * time.Millisecond
	err := w.remove(w.abs(layout.MovingFile))
	for ; fileInUse(err) && pause < 400*time.Millisecond; pause *= 2 {
		w.wait(pause)
		err = w.remove(w.abs(layout.MovingFile))
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		appdata.Notef("configuration folder: %s was not removed, the next save tries again: %v", layout.MovingFile, err)
	}
}

func (r *rewrite) readMoving(abs string, disk *layout.Config) error {
	if r.moving = fileThere(abs, layout.MovingFile); !r.moving {
		return nil
	}
	w := newWriter(abs)
	for _, g := range profilesOf(disk) {
		rel := (&view{abs: abs}).relOf(g.File)
		if g.KB7 == nil || !strings.HasPrefix(rel, paths.Profiles+"/") {
			continue
		}
		now, err := w.read(rel)
		if err != nil {
			return err
		}
		gf, err := layout.DecodeGameFile(now.data)
		if err != nil {
			return otherFile(fmt.Errorf("%s: %w", rel, err))
		}
		if at, _ := kb7In(gf.Devices); at == int64(*g.KB7) {
			continue
		}
		data, err := withPlace(now.data, *g.KB7)
		if err != nil {
			return err
		}
		r.moved = append(r.moved, Write{Rel: rel, Data: data, had: had(now.data)})
	}
	return nil
}

func (r *rewrite) finishMoving(abs string, res *Result) error {
	if !r.moving {
		return nil
	}
	if err := commitAll(abs, r.moved, res); err != nil {
		return err
	}
	removeRecord(newSaveWriter(abs))
	return nil
}
