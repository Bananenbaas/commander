// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"os"
	"path/filepath"
	"testing"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

func TestFolderMarkWatchesEachFolder(t *testing.T) {
	for _, rel := range []string{
		"a.toml",
		"settings.toml",
		paths.DesktopFile,
		"devices/kb7/settings.toml",
		"devices/kb7/profiles/a.toml",
		"devices/displaypad/settings.toml",
		"devices/displaypad/profiles/a.toml",
		"devices/everest/settings.toml",
		"devices/everest/profiles/a.toml",
		"devices/motherboard/settings.toml",
	} {
		dir := t.TempDir()
		path := paths.Path(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		mark := FolderMark(dir)
		for _, data := range []string{"", "a = 1\n"} {
			if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
			next := FolderMark(dir)
			if next == mark {
				t.Errorf("%s with %q written: the mark is still %q", rel, data, mark)
			}
			mark = next
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if FolderMark(dir) == mark {
			t.Errorf("%s removed: the mark is still %q", rel, mark)
		}
	}
}
