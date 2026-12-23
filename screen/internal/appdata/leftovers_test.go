// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"maps"
	"path/filepath"
	"testing"
)

func TestFolderLeftovers(t *testing.T) {
	setDirs(t)
	dir := filepath.Join(t.TempDir(), "My folder")
	if got, err := LoadFolderLeftovers(dir); err != nil || len(got) != 0 {
		t.Fatalf("without settings: %v, %v", got, err)
	}
	if err := SaveFolder(dir); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"profiles/desktop.toml": "aa", "kb7/a b.toml": "bb"}
	if err := SaveFolderLeftovers(dir, want); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadFolderLeftovers(dir + string(filepath.Separator)); err != nil || !maps.Equal(got, want) {
		t.Fatalf("saved %v, got %v, %v", want, got, err)
	}
	if got, err := LoadFolderLeftovers(filepath.Join(dir, "other")); err != nil || len(got) != 0 {
		t.Fatalf("another folder: %v, %v", got, err)
	}
	if err := SaveFolderLeftovers(dir, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadFolderLeftovers(dir); err != nil || len(got) != 0 {
		t.Fatalf("after clearing: %v, %v", got, err)
	}
	if got, err := LoadFolder(); err != nil || got != dir {
		t.Fatalf("the folder became %q, %v", got, err)
	}
}
