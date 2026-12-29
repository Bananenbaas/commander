// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func SaveEverestDock(dir string, d layout.EverestDock) (Result, error) {
	if err := d.Check(); err != nil {
		return Result{}, err
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Result{}, err
	}
	if _, err := layout.LoadEverestDock(abs); err != nil {
		var unread *fs.PathError
		if errors.As(err, &unread) {
			return Result{}, err
		}
		return Result{}, &DamagedError{otherFile(err)}
	}
	data, err := layout.EverestSettings{Dock: &d}.Encode()
	if err != nil {
		return Result{}, err
	}
	res := Result{Change: Reload}
	err = commit(abs, []Write{{Rel: layout.EverestSettingsFile, Data: data}}, &res)
	return res, err
}

func everestSettingsLossless(data []byte) bool {
	s, err := layout.DecodeEverestSettings(data)
	if err != nil {
		return false
	}
	out, err := s.Encode()
	return err == nil && string(out) == string(data)
}
