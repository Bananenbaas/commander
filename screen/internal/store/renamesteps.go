// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

type namingFiles struct {
	folder string
	isOff  bool
	rename func(data []byte, from, to string) ([]byte, error)
}

func renameSteps(v *view, from, to string, g GameEdit) (writes []Write, leftAlone []error, err error) {
	devices := []namingFiles{{layout.PadProfilesFolder, g.NoPad, renameInPad}}
	if !v.cfg.Legacy {
		devices = append([]namingFiles{{layout.KB7ProfilesFolder, g.NoLayout, renameInKB7}}, devices...)
	}
	for _, d := range devices {
		rels, err := v.tomlFiles(d.folder)
		if err != nil && !d.isOff {
			return nil, nil, err
		}
		if err != nil {
			leftAlone = append(leftAlone, fmt.Errorf("%s: %w", d.folder, err))
		}
		for _, rel := range rels {
			wr, err := v.renamedIn(rel, from, to, d)
			switch {
			case err != nil && !d.isOff:
				return nil, nil, err
			case err != nil:
				leftAlone = append(leftAlone, err)
			case wr != nil:
				writes = append(writes, *wr)
			}
		}
	}
	return writes, leftAlone, nil
}

func (v *view) renamedIn(rel, from, to string, d namingFiles) (*Write, error) {
	data, err := v.read(rel)
	if err != nil {
		return nil, err
	}
	out, err := d.rename(data, from, to)
	if err != nil {
		err = fmt.Errorf("%s: %w", rel, err)
		if d.isOff {
			return nil, err
		}
		return nil, otherFile(err)
	}
	if out == nil {
		return nil, nil
	}
	return &Write{Rel: rel, Data: out, had: had(data)}, nil
}

func (v *view) tomlFiles(folder string) ([]string, error) {
	seen := map[string]bool{}
	entries, err := os.ReadDir(filepath.Join(v.abs, filepath.FromSlash(folder)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
			seen[folder+"/"+e.Name()] = true
		}
	}
	for rel, b := range v.files(nil) {
		if n, ok := strings.CutPrefix(rel, folder+"/"); ok && !strings.Contains(n, "/") {
			seen[rel] = b != nil
		}
	}
	var out []string
	for rel, there := range seen {
		if there {
			out = append(out, rel)
		}
	}
	slices.Sort(out)
	return out, nil
}

func renameInKB7(data []byte, from, to string) ([]byte, error) {
	f, err := layout.DecodeProfileFile(data)
	if err != nil {
		return nil, err
	}
	isOther := false
	for i := range f.Buttons {
		isOther = renameIn(&f.Buttons[i].Action, from, to) || isOther
	}
	if !isOther {
		return nil, nil
	}
	return f.Encode()
}

func renameInPad(data []byte, from, to string) ([]byte, error) {
	f, err := layout.DecodePadFile(data)
	if err != nil {
		return nil, err
	}
	isOther := false
	for i := range f.Buttons {
		isOther = renameIn(&f.Buttons[i].Action, from, to) || isOther
	}
	if !isOther {
		return nil, nil
	}
	return f.Encode()
}

func renameIn(steps *[]string, from, to string) bool {
	isOther := false
	out := slices.Clone(*steps)
	for i, s := range out {
		st, err := action.ParseStep(s)
		if err != nil {
			continue
		}
		if sg, ok := st.(action.SwitchGame); ok && strings.EqualFold(sg.Name, from) {
			if text, err := action.FormatStep(action.SwitchGame{Name: to}); err == nil {
				out[i], isOther = text, true
			}
		}
	}
	if isOther {
		*steps = out
	}
	return isOther
}
