// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func NewProfile(dir string) (newSlot byte, r Result, err error) { return newProfile(dir, nil) }

func NewProfileOn(dir string, place byte) (newSlot byte, r Result, err error) {
	return newProfile(dir, &place)
}

func newProfile(dir string, place *byte) (newSlot byte, r Result, err error) {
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
		if g == nil || profileOf(v.cfg, n) != nil || place != nil && *place != n {
			continue
		}
		writes := []Write{{Rel: layout.KB7FileOf(g), Data: data, had: had(nil)}}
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
	free, err := v.placeFor(place)
	if err != nil {
		return 0, Result{}, err
	}
	if data, err = v.defaultKB7(data); err != nil {
		return 0, Result{}, err
	}
	return v.newProfileGame(free, fmt.Sprintf("Profile %d", free+1), data)
}

func (v *view) defaultKB7(none []byte) ([]byte, error) {
	if v.cfg.Legacy || v.cfg.Desktop == nil {
		return none, nil
	}
	data, err := v.kb7Copy(layout.KB7FileOf(v.cfg.Desktop))
	if err != nil || data != nil {
		return data, err
	}
	return none, nil
}

func (v *view) placeFor(place *byte) (byte, error) {
	if place != nil && *place > 4 {
		return 0, fmt.Errorf("store: there is no profile %d", *place)
	}
	if place != nil && !v.isFree(*place) {
		return 0, ErrPlaceTaken
	}
	if place != nil {
		return *place, nil
	}
	free, ok := v.freeSlot()
	if !ok {
		return 0, ErrProfilesFull
	}
	return free, nil
}

func (v *view) isFree(n byte) bool {
	return owner(v.cfg, n) == nil && (v.cfg.Desktop != nil || v.cfg.DesktopProfile() != n)
}

func (v *view) freeSlot() (byte, bool) {
	for n := byte(0); n <= 4; n++ {
		if v.isFree(n) {
			return n, true
		}
	}
	return 0, false
}

func (v *view) newProfileGame(free byte, name string, data []byte) (byte, Result, error) {
	next, err := v.nextGame(name)
	if err != nil {
		return 0, Result{}, err
	}
	gd, err := (&layout.GameFile{Name: next.name, Order: next.order, Devices: map[string]any{"kb7": int64(free)}}).Encode()
	if err != nil {
		return 0, Result{}, err
	}
	kb7rel := layout.KB7FileOf(&layout.Game{File: filepath.Join(v.abs, filepath.FromSlash(next.rel))})
	writes := []Write{{Rel: kb7rel, Data: data, had: had(nil)}, {Rel: next.rel, Data: gd, had: had(nil)}}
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

const fiveProfiles = "All 5 profiles on the KB7 are in use."

var ErrProfilesFull = errors.New(fiveProfiles)

var ErrPlaceTaken = errors.New("Another game profile uses this profile now.")

type PicturesError struct {
	Max, Want int
}

func (e *PicturesError) Error() string {
	return fmt.Sprintf("The KB7 can hold %d different pictures. This would make %d.", e.Max, e.Want)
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
