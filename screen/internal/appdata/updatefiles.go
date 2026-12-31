// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

type UpdateFiles struct {
	New    string `toml:"update_new"`
	Old    string `toml:"update_old"`
	OldSum string `toml:"update_old_sum"`
}

func LoadUpdateFiles() (f UpdateFiles, err error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	path, raw, err := readSettings()
	if err != nil {
		return UpdateFiles{}, err
	}
	if err := toml.Unmarshal(raw, &f); err != nil {
		return UpdateFiles{}, fmt.Errorf("reading %s: %w", path, err)
	}
	return f, nil
}

func SaveUpdateFiles(f UpdateFiles) error {
	return update(func(s *settings) { s.UpdateNew, s.UpdateOld, s.UpdateOldSum = f.New, f.Old, f.OldSum })
}
