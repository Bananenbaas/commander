// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

// FolderMark is a line per TOML file directly in dir, in dir/profiles, and in
// dir/devices/kb7, dir/devices/displaypad and their profiles/, and in
// dir/devices/motherboard: its name, size and time of change. Two marks
// differ when a file was added, removed or written. It only looks at names,
// sizes and times, so it is cheap enough to take every few seconds.
func FolderMark(dir string) string {
	var b strings.Builder
	for _, sub := range []string{"", paths.Profiles, paths.KB7.Dir(), KB7ProfilesFolder, PadFolder, PadProfilesFolder, paths.Motherboard.Dir()} {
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
