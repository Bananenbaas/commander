// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"path/filepath"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/folder"
)

func settingsFiles(dir string) []string {
	files := slices.Clone(fixedSettingsFiles)
	for _, d := range folder.Units(dir) {
		files = append(files, filepath.FromSlash(d.Settings()))
	}
	return files
}
