// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

func FolderMark(dir string) string {
	var b strings.Builder
	folders := []string{"", paths.Profiles, paths.KB7.Dir(), KB7ProfilesFolder, PadFolder, PadProfilesFolder, paths.EverestFolder, EverestProfilesFolder, paths.Motherboard.Dir()}
	for _, d := range paths.Units(dir) {
		folders = append(folders, d.Dir(), d.Profiles())
	}
	for _, sub := range folders {
		entries, err := os.ReadDir(filepath.Join(dir, sub))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
				continue
			}
			fi, err := e.Info()
			if err != nil {
				continue
			}
			fmt.Fprintf(&b, "%s/%s %d %d\n", sub, e.Name(), fi.Size(), fi.ModTime().UnixNano())
		}
	}
	return b.String()
}
