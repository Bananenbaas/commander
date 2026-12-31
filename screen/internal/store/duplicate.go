// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type CopyOpts struct {
	NoLayout  bool
	NoEverest bool
	Off       []string
}

func DuplicateGame(dir, id string, o CopyOpts) (file string, r Result, err error) {
	saveMu.Lock()
	defer saveMu.Unlock()
	v, err := openView(dir, viewOpts{rewrite: !o.NoLayout, pin: true})
	if err != nil {
		return "", Result{}, err
	}
	from := v.gameWith(id)
	if from == nil {
		return "", Result{}, ErrChanged
	}
	data, err := v.read(v.relOf(from.File))
	if err != nil {
		return "", Result{}, err
	}
	was, err := layout.DecodeGameFile(data)
	if err != nil {
		return "", Result{}, err
	}
	next, err := v.nextGame(from.Name + " copy")
	if err != nil {
		return "", Result{}, err
	}
	gf := &layout.GameFile{
		Name: next.name, ShortName: shortCopy(was.ShortName, strings.TrimPrefix(next.name, from.Name)),
		Order: next.order, Devices: maps.Clone(was.Devices),
	}
	if gf.Devices == nil {
		gf.Devices = map[string]any{}
	}
	to := &layout.Game{File: filepath.Join(v.abs, filepath.FromSlash(next.rel))}
	if free, ok := v.freeSlot(); ok && from.KB7 != nil && !o.NoLayout {
		to.KB7 = &free
	}
	putOnKB7(gf.Devices, to.KB7)
	writes, err := v.deviceCopies(from, to, o)
	if err != nil {
		return "", Result{}, err
	}
	if data, err = gf.Encode(); err != nil {
		return "", Result{}, err
	}
	writes = append(writes, Write{Rel: next.rel, Data: data, had: had(nil)})

	all := v.files(writes)
	cfg, err := layout.LoadWith(v.abs, all)
	if err != nil {
		return "", Result{}, otherFile(err)
	}
	if _, err := layout.LoadPad(v.abs, all); err != nil {
		return "", Result{}, otherFile(err)
	}
	res := Result{Change: max(Reload, v.change(), changeOf(v.cfg, cfg, true))}
	if err := v.commitWhole(writes, &res); err != nil {
		return "", res, err
	}
	res.Version = Version(data)
	return next.rel, res, nil
}

func putOnKB7(devices map[string]any, place *byte) {
	delete(devices, "kb7")
	if place != nil {
		devices["kb7"] = int64(*place)
	}
}

func kb7In(devices map[string]any) (place any, is bool) {
	place, is = devices["kb7"]
	return place, is
}

func isOnKB7(devices map[string]any) bool {
	_, is := kb7In(devices)
	return is
}

func shortCopy(short, ending string) string {
	if short == "" || len(short)+len(ending) > proto.MaxNameLen {
		return ""
	}
	return short + ending
}

func (v *view) deviceCopies(from, to *layout.Game, o CopyOpts) ([]Write, error) {
	var writes []Write
	rewritten, rel := v, layout.KB7FileOf(to)
	if v.cfg.Legacy {
		var err error
		if rewritten, err = openView(v.abs, viewOpts{rewrite: true, pin: true}); err != nil {
			return nil, err
		}
		rel = layout.CopiesFolder + "/" + filepath.Base(rel)
	}
	data, err := rewritten.kb7Copy(layout.KB7FileOf(from))
	if err != nil {
		return nil, err
	}
	if data == nil && to.KB7 != nil {
		none, err := (&layout.ProfileFile{}).Encode()
		if err != nil {
			return nil, err
		}
		if data, err = v.defaultKB7(none); err != nil {
			return nil, err
		}
	}
	if data != nil {
		writes = append(writes, Write{Rel: rel, Data: data, had: had(nil)})
	}
	if !o.NoEverest {
		light, err := v.read(layout.EverestFileOf(from))
		if err == nil {
			if _, err := layout.DecodeEverestFile(light); err != nil {
				return nil, otherFile(err)
			}
			writes = append(writes, Write{Rel: layout.EverestFileOf(to), Data: light, had: had(nil)})
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	lights, err := v.unitCopies(from, to, o.Off)
	if err != nil {
		return nil, err
	}
	writes = append(writes, lights...)
	pad, err := PadFile(v.abs, layout.PadFileOf(from))
	if err != nil {
		return nil, otherFile(err)
	}
	if len(pad.Buttons) == 0 {
		return writes, nil
	}
	for i := range pad.Buttons {
		pad.Buttons[i].ConfirmOff = nil
	}
	if data, err = pad.Encode(); err != nil {
		return nil, err
	}
	return append(writes, Write{Rel: layout.PadProfilesFolder + "/" + layout.PadFileOf(to), Data: data, had: had(nil)}), nil
}

func (v *view) kb7Copy(rel string) ([]byte, error) {
	data, err := v.read(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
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

func (v *view) relOf(file string) string {
	rel, err := filepath.Rel(v.abs, file)
	if err != nil {
		return ""
	}
	return filepath.ToSlash(rel)
}

func (v *view) gameWith(id string) *layout.Game {
	if isDefault(v.cfg, id) {
		return v.cfg.Desktop
	}
	program, built := strings.CutPrefix(id, layoutPrefix)
	for i := range v.cfg.Games {
		g := &v.cfg.Games[i]
		if built && g.Program == program || !built && v.relOf(g.File) == id {
			return g
		}
	}
	return nil
}

type nextGame struct {
	name, rel string
	order     int64
}

func (v *view) nextGame(base string) (nextGame, error) {
	names := map[string]bool{}
	slugs := map[string]bool{"desktop": true}
	order := 0
	all := append([]layout.Game(nil), v.cfg.Games...)
	if v.cfg.Desktop != nil {
		all = append(all, *v.cfg.Desktop)
	}
	for _, g := range all {
		names[strings.ToLower(g.Name)] = true
		slugs[stemOf(g.File)] = true
		order = max(order, g.Order)
	}
	if err := takenFiles(v.abs, slugs); err != nil {
		return nextGame{}, err
	}
	for rel, b := range v.files(nil) {
		if b != nil {
			slugs[stemOf(rel)] = true
		}
	}
	name := unique(base, " ", names)
	return nextGame{name: name, rel: paths.Profiles + "/" + unique(slug(name), "-", slugs) + ".toml", order: int64(min(order+1, layout.MaxGameOrder))}, nil
}
