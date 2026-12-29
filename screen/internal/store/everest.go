// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func SaveEverest(dir, id string, l *layout.EverestLighting) (Result, error) {
	saveMu.Lock()
	defer saveMu.Unlock()
	v, err := openView(dir, viewOpts{})
	if err != nil {
		return Result{}, err
	}
	g := v.gameWith(id)
	if g == nil && !isDefault(v.cfg, id) {
		return Result{}, fmt.Errorf("unknown game profile %q", id)
	}
	rel := layout.EverestFileOf(g)
	old, err := v.read(rel)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Result{}, err
	}
	if err == nil {
		if _, err := layout.DecodeEverestFile(old); err != nil {
			return Result{}, &DamagedError{otherFile(fmt.Errorf("%s: %w", rel, err))}
		}
	}
	var data []byte
	if l != nil {
		if err := l.Check(); err != nil {
			return Result{}, err
		}
		data, err = (layout.EverestFile{Lighting: *l}).Encode()
		if err != nil {
			return Result{}, err
		}
		if _, err = layout.DecodeEverestFile(data); err != nil {
			return Result{}, err
		}
	} else if old == nil {
		return Result{}, nil
	}
	res := Result{Change: Reload}
	err = commit(v.abs, []Write{{Rel: rel, Data: data, had: had(old)}}, &res)
	return res, err
}

func everestLossless(data []byte) bool {
	f, err := layout.DecodeEverestFile(data)
	if err != nil {
		return false
	}
	out, err := f.Encode()
	return err == nil && string(out) == string(data)
}
