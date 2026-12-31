// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func RememberUnit(dir string, u layout.Unit) (Result, error) {
	u, _, err := layout.TakeUnit(u)
	if err != nil {
		return Result{}, err
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Result{}, err
	}
	rel := paths.Device(u.ID).Settings()
	old, err := readIfThere(abs, rel)
	if err != nil || old == nil && !u.Shown() {
		return Result{}, err
	}
	if old != nil {
		if _, err := layout.DecodeUnit(old, u.ID); err != nil {
			return Result{}, &DamagedError{otherFile(fmt.Errorf("%s: %w", rel, err))}
		}
	}
	data, err := u.Encode()
	if err != nil || string(data) == string(old) {
		return Result{}, err
	}
	res := Result{}
	err = commit(abs, []Write{{Rel: rel, Data: data, had: had(old)}}, &res)
	return res, err
}

func SaveUnitLighting(dir string, u layout.Unit, name string, looks []layout.UnitLight) (Result, error) {
	u, _, err := layout.TakeUnit(u)
	if err != nil {
		return Result{}, err
	}
	part, ok := u.Lighting()
	if !ok {
		return Result{}, fmt.Errorf("%s has no lighting to save", u.ID)
	}
	d := paths.Device(u.ID)
	rel, err := profileRel(d.Profiles(), name)
	if err != nil {
		return Result{}, err
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Result{}, err
	}
	old, err := readIfThere(abs, rel)
	if err != nil {
		return Result{}, err
	}
	f := &layout.UnitFile{}
	if old != nil {
		if f, err = layout.DecodeUnitFile(old); err != nil {
			return Result{}, &DamagedError{otherFile(fmt.Errorf("%s: %w", rel, err))}
		}
	}
	if looks == nil && old == nil {
		return Result{}, nil
	}
	var writes []Write
	var data []byte
	if looks != nil {
		if err := part.CheckLooks(looks); err != nil {
			return Result{}, err
		}
		if data, err = withLooks(part, *f, looks).Encode(); err != nil {
			return Result{}, err
		}
		if writes, err = description(abs, u); err != nil {
			return Result{}, err
		}
	}
	res := Result{Change: Reload}
	err = commit(abs, append(writes, Write{Rel: rel, Data: data, had: had(old)}), &res)
	return res, err
}

func readIfThere(abs, rel string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(abs, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

func description(abs string, u layout.Unit) ([]Write, error) {
	rel := paths.Device(u.ID).Settings()
	if old, err := readIfThere(abs, rel); err != nil || old != nil {
		return nil, err
	}
	data, err := u.Encode()
	return []Write{{Rel: rel, Data: data, had: had(nil)}}, err
}

func withLooks(part layout.UnitPart, f layout.UnitFile, looks []layout.UnitLight) layout.UnitFile {
	var out layout.UnitFile
	at := func(list []layout.UnitLight, id string) int {
		return slices.IndexFunc(list, func(l layout.UnitLight) bool { return l.ID == id })
	}
	shown := part.Looks(f)
	for _, z := range part.Zones {
		n := at(looks, z.ID)
		if n < 0 {
			continue
		}
		next := looks[n]
		if i := at(f.Zones, z.ID); i >= 0 && sameLook(shown[at(shown, z.ID)], next) {
			next = f.Zones[i]
		}
		out.Zones = append(out.Zones, next)
	}
	for _, l := range f.Zones {
		if at(looks, l.ID) < 0 {
			out.Zones = append(out.Zones, l)
		}
	}
	return out
}

func sameLook(a, b layout.UnitLight) bool {
	return a.ID == b.ID && a.Effect == b.Effect && a.Brightness == b.Brightness && slices.Equal(a.Colors, b.Colors)
}

func unitLossless(rel string) func(data []byte) bool {
	id, rest := inUnit(rel)
	return func(data []byte) bool {
		var out []byte
		var err error
		if rest == paths.SettingsFile {
			var u layout.Unit
			if u, err = layout.DecodeUnit(data, id); err == nil {
				out, err = u.Encode()
			}
		} else {
			var f *layout.UnitFile
			if f, err = layout.DecodeUnitFile(data); err == nil {
				out, err = f.Encode()
			}
		}
		return err == nil && string(out) == string(data)
	}
}

func inUnit(rel string) (id, rest string) {
	inside, ok := strings.CutPrefix(rel, paths.Devices+"/")
	id, rest, _ = strings.Cut(inside, "/")
	if !ok || !paths.ValidUnit(id) {
		return "", ""
	}
	return id, rest
}

func isUnitFile(rel string) bool { id, _ := inUnit(rel); return id != "" }

func unitLightOf(d paths.Device, g *layout.Game) string {
	return d.Profiles() + "/" + layout.PadFileOf(g)
}

func (v *view) unitCopies(from, to *layout.Game, off []string) ([]Write, error) {
	var writes []Write
	for _, d := range paths.Units(v.abs) {
		if slices.Contains(off, string(d)) {
			continue
		}
		data, err := v.read(unitLightOf(d, from))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if _, err := layout.DecodeUnitFile(data); err != nil {
			return nil, otherFile(fmt.Errorf("%s: %w", unitLightOf(d, from), err))
		}
		writes = append(writes, Write{Rel: unitLightOf(d, to), Data: data, had: had(nil)})
	}
	return writes, nil
}

func (v *view) unitFilesOf(g *layout.Game) ([]string, error) {
	var out []string
	if layout.PadFileOf(g) == layout.PadFileOf(v.cfg.Desktop) {
		return nil, nil
	}
	for _, d := range paths.Units(v.abs) {
		rel := unitLightOf(d, g)
		if _, err := v.read(rel); err == nil {
			out = append(out, rel)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return out, nil
}

func descriptionsOf(files []string) []string {
	var out []string
	for _, rel := range files {
		id, _ := inUnit(rel)
		out = append(out, paths.Device(id).Settings())
	}
	return out
}

type keptLight struct {
	device      paths.Device
	data        []byte
	description []byte
}

func keptLights(abs, from string, g *layout.Game) ([]keptLight, error) {
	entries, err := os.ReadDir(filepath.Join(abs, filepath.FromSlash(from+paths.Devices)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var out []keptLight
	for _, e := range entries {
		if !e.IsDir() || !paths.ValidUnit(e.Name()) {
			continue
		}
		d := paths.Device(e.Name())
		data, err := readIfThere(abs, from+unitLightOf(d, g))
		if err != nil {
			return nil, err
		}
		if data == nil {
			continue
		}
		if _, err := layout.DecodeUnitFile(data); err != nil {
			return nil, otherFile(fmt.Errorf("%s: %w", from+unitLightOf(d, g), err))
		}
		about, err := readIfThere(abs, from+d.Settings())
		if err != nil {
			return nil, err
		}
		out = append(out, keptLight{d, data, about})
	}
	return out, nil
}

func keptFolders(lights []keptLight) []string {
	var out []string
	for _, l := range lights {
		out = append(out, l.device.Profiles())
	}
	return out
}

func keptWrites(abs string, lights []keptLight, g *layout.Game) []Write {
	var out []Write
	for _, l := range lights {
		if l.description != nil && !fileThere(abs, l.device.Settings()) {
			out = append(out, Write{Rel: l.device.Settings(), Data: l.description})
		}
		out = append(out, Write{Rel: unitLightOf(l.device, g), Data: l.data})
	}
	return out
}

func unitProfiles(abs string) []string {
	var out []string
	for _, d := range paths.Units(abs) {
		out = append(out, d.Profiles())
	}
	return out
}
