// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"maps"
	"path/filepath"
	"strings"
)

func leftoversKey(dir string) string {
	return strings.ToLower(filepath.ToSlash(filepath.Clean(dir)))
}

func LoadFolderLeftovers(dir string) (map[string]string, error) {
	s, _, err := load()
	if err != nil {
		return nil, err
	}
	return maps.Clone(s.FolderLeftovers[leftoversKey(dir)]), nil
}

func SaveFolderLeftovers(dir string, sums map[string]string) error {
	return update(func(s *settings) {
		if len(sums) == 0 {
			delete(s.FolderLeftovers, leftoversKey(dir))
			return
		}
		if s.FolderLeftovers == nil {
			s.FolderLeftovers = map[string]map[string]string{}
		}
		s.FolderLeftovers[leftoversKey(dir)] = maps.Clone(sums)
	})
}
