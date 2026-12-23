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

// Every KB7 profile belongs to a game profile: the KB7's settings of a game
// profile are its file in layout.KB7ProfilesFolder, and its place on the KB7
// is the kb7 of its own file. The calls of the KB7 page that make or delete
// a KB7 profile therefore make or delete a game profile without a program,
// which is switched to by hand only.

// DuplicateProfile copies the KB7 profile slot (0-4) into the lowest profile
// that no game profile uses and returns that profile. The copy belongs to a
// new game profile without a program, named after the game profile of slot
// with " copy" added (made unique). Desktop stays on its profile. The change
// is an Apply.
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
	data, err := layout.ProfileOf(saved.file).Encode()
	if err != nil {
		return 0, Result{}, err
	}
	n, res, err := v.newProfileGame(base+" copy", data)
	return n, res, err
}

// NewProfile makes a KB7 profile on the lowest profile that no game profile
// uses and returns that profile. It belongs to a new game profile without a
// program, named "Profile N" (N the profile, 1 to 5, made unique), and
// starts as a copy of the default profile's KB7 settings (empty when the default
// profile has none). A game profile on the KB7 without a KB7 file, such as
// Desktop in a new folder, gets an empty one first instead. The default profile
// stays on its profile. The change is an Apply.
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
	// A game profile on the KB7 without a KB7 file, such as Desktop in a
	// new folder, gets the profile first.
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
	// A new game profile starts as a copy of the default profile.
	if data, err = v.defaultKB7(data); err != nil {
		return 0, Result{}, err
	}
	return v.newProfileGame(fmt.Sprintf("Profile %d", free+1), data)
}

// defaultKB7 is the KB7 file a new game profile starts with: a copy of the default
// profile's after the writes that come first, or none when the default profile
// has no KB7 file (or the folder is not kept per game profile yet).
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
	return f.Encode()
}

// freeSlot is the lowest KB7 profile that no game profile uses.
func (v *view) freeSlot() (byte, bool) {
	for n := byte(0); n <= 4; n++ {
		if owner(v.cfg, n) == nil && (v.cfg.Desktop != nil || v.cfg.DesktopProfile() != n) {
			return n, true
		}
	}
	return 0, false
}

// newProfileGame writes a new game profile without a program called name
// (made unique) on the lowest free KB7 profile, with data as its KB7 file.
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
	// The KB7 file first: should the save stop between the two, it is a
	// file that no game profile uses, which is kept and not used.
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

// DeleteProfile deletes KB7 profile slot (0-4) after checking its file
// still has version base (the Version of the whole file). It is refused for
// the last profile, and while it belongs to Desktop or to a game profile
// with a program; a game profile without a program is deleted with it, as
// DeleteGame deletes one: its files, the DisplayPad's included, are kept in
// layout.KeptFolder, or with o.Files moved to backup/changed/ (the game file
// too, also when Commander wrote it). o.NoLayout does not apply: the KB7 is in
// use. The change is an Apply.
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
	// The game file first: should the save stop between the two, the KB7
	// file is one that no game profile uses, which is kept and not used.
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

// fiveProfiles is the refusal of a sixth profile.
const fiveProfiles = "The KB7 has five profiles and all five are in use."

// ErrProfilesFull is the refusal of a sixth profile, with the words of
// fiveProfiles. The window's answer says it again with the KB7 named as
// the user named it.
var ErrProfilesFull = errors.New(fiveProfiles)

// PicturesError refuses a save that would need more different pictures
// than the KB7 holds: Max, and Want with the save. Its text names the KB7 by
// its product's name; the window's answer says it with the KB7 named as the
// user named it.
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
