// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func DuplicateProfile(dir string, slot byte) (newSlot byte, r Result, err error) {
	saveMu.Lock()
	defer saveMu.Unlock()
	v, err := openView(dir, viewOpts{rewrite: true, pin: true})
	if err != nil {
		return 0, Result{}, err
	}
	saved, err := v.kb7File(slot)
	if err != nil {
		return 0, Result{}, err
	}
	from := owner(v.cfg, slot)
	base := fmt.Sprintf("Profile %d", int(slot)+1)
	if from != nil {
		base = from.Name
	}
	copied := layout.ProfileOf(saved.file)
	copied.Buttons = layout.HoldingAgain(copied.Buttons)
	data, err := copied.Encode()
	if err != nil {
		return 0, Result{}, err
	}
	n, res, err := v.newProfileGame(base+" copy", data)
	return n, res, err
}

func NewProfile(dir string) (newSlot byte, r Result, err error) {
	saveMu.Lock()
	defer saveMu.Unlock()
	v, err := openView(dir, viewOpts{rewrite: true, pin: true})
	if err != nil {
		return 0, Result{}, err
	}
	data, err := (&layout.ProfileFile{}).Encode()
	if err != nil {
		return 0, Result{}, err
	}
	for n := byte(0); n <= 4; n++ {
		g := owner(v.cfg, n)
		if g == nil || profileOf(v.cfg, n) != nil {
			continue
		}
		writes := []Write{{Rel: layout.KB7FileOf(g), Data: data}}
		if _, err := layout.LoadWith(v.abs, v.files(writes)); err != nil {
			return 0, Result{}, otherFile(err)
		}
		res := Result{Change: Apply}
		if err := v.commit(writes, &res); err != nil {
			return 0, res, err
		}
		res.Version = Version(data)
		return n, res, nil
	}
	free, ok := v.freeSlot()
	if !ok {
		return 0, Result{}, ErrProfilesFull
	}
	if data, err = v.defaultKB7(data); err != nil {
		return 0, Result{}, err
	}
	return v.newProfileGame(fmt.Sprintf("Profile %d", free+1), data)
}

func (v *view) defaultKB7(none []byte) ([]byte, error) {
	if v.cfg.Legacy || v.cfg.Desktop == nil {
		return none, nil
	}
	rel := layout.KB7FileOf(v.cfg.Desktop)
	data, err := v.read(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return none, nil
	}
	if err != nil {
		return nil, err
	}
	f, err := layout.DecodeProfileFile(data)
	if err != nil {
		return nil, otherFile(fmt.Errorf("%s: %w", rel, err))
	}
	f.Buttons = layout.HoldingAgain(f.Buttons)
	return f.Encode()
}

func (v *view) freeSlot() (byte, bool) {
	for n := byte(0); n <= 4; n++ {
		if owner(v.cfg, n) == nil && (v.cfg.Desktop != nil || v.cfg.DesktopProfile() != n) {
			return n, true
		}
	}
	return 0, false
}

func (v *view) newProfileGame(name string, data []byte) (byte, Result, error) {
	free, ok := v.freeSlot()
	if !ok {
		return 0, Result{}, ErrProfilesFull
	}
	names := map[string]bool{}
	slugs := map[string]bool{"desktop": true}
	order := 0
	all := append([]layout.Game(nil), v.cfg.Games...)
	if v.cfg.Desktop != nil {
		all = append(all, *v.cfg.Desktop)
	}
	for _, g := range all {
		names[strings.ToLower(g.Name)] = true
		slugs[strings.ToLower(strings.TrimSuffix(filepath.Base(g.File), filepath.Ext(g.File)))] = true
		order = max(order, g.Order)
	}
	if err := takenFiles(v.abs, slugs); err != nil {
		return 0, Result{}, err
	}
	for rel, b := range v.files(nil) {
		if b != nil {
			slugs[strings.ToLower(strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel)))] = true
		}
	}
	name = unique(name, " ", names)
	rel := paths.Profiles + "/" + unique(slug(name), "-", slugs) + ".toml"
	gd, err := (&layout.GameFile{Name: name, Order: int64(order + 1), Devices: map[string]any{"kb7": int64(free)}}).Encode()
	if err != nil {
		return 0, Result{}, err
	}
	kb7rel := layout.KB7FileOf(&layout.Game{File: filepath.Join(v.abs, filepath.FromSlash(rel))})
	writes := []Write{{Rel: kb7rel, Data: data}, {Rel: rel, Data: gd}}
	cfg, err := layout.LoadWith(v.abs, v.files(writes))
	if err != nil {
		return 0, Result{}, otherFile(err)
	}
	if profileOf(cfg, free) == nil {
		return 0, Result{}, fmt.Errorf("store: no profile %d after the save", free)
	}
	res := Result{Change: Apply}
	if err := v.commit(writes, &res); err != nil {
		return 0, res, err
	}
	res.Version = Version(data)
	return free, res, nil
}

func DeleteProfile(dir string, slot byte, base string, o DeleteOpts) (Result, error) {
	o.NoLayout = false
	saveMu.Lock()
	defer saveMu.Unlock()
	v, err := openView(dir, viewOpts{rewrite: true, pin: true})
	if err != nil {
		return Result{}, err
	}
	saved, err := v.kb7File(slot)
	if err != nil {
		return Result{}, err
	}
	if base != "" && Version(saved.data) != base {
		return Result{}, ErrChanged
	}
	if len(v.cfg.Profiles) < 2 {
		return Result{}, errors.New("The last profile can't be deleted.")
	}
	g := owner(v.cfg, slot)
	if g == nil {
		return Result{}, fmt.Errorf("store: no game profile on profile %d", slot)
	}
	if g == v.cfg.Desktop || g.Program != "" {
		return Result{}, fmt.Errorf("%s uses this profile; choose another profile there first.", g.Name)
	}
	rel, err := filepath.Rel(v.abs, g.File)
	if err != nil {
		return Result{}, err
	}
	f, err := filesOf(v, filepath.ToSlash(rel), g, o)
	if err != nil {
		return Result{}, err
	}
	if f.kb7 == "" {
		f.kb7 = saved.rel
	}
	writes := []Write{{Rel: f.game}, {Rel: f.kb7}}
	if _, err := layout.LoadWith(v.abs, v.files(writes)); err != nil {
		return Result{}, otherFile(err)
	}
	res := Result{Change: Apply}
	if err := v.commit(nil, &res); err != nil {
		return res, err
	}
	if err := removeGame(v.abs, f, o, false, &res); err != nil {
		return res, err
	}
	return res, nil
}

const fiveProfiles = "The KB7 has five profiles and all five are in use."

var ErrProfilesFull = errors.New(fiveProfiles)

type PicturesError struct {
	Max, Want int
}

func (e *PicturesError) Error() string {
	return fmt.Sprintf("The KB7 holds %d different pictures; this would be %d.", e.Max, e.Want)
}

func asFiles(writes []Write) map[string][]byte {
	m := map[string][]byte{}
	for _, w := range writes {
		m[w.Rel] = w.Data
	}
	return m
}

func fileBytes(writes []Write, rel string) []byte {
	for _, w := range writes {
		if w.Rel == rel {
			return w.Data
		}
	}
	return nil
}
