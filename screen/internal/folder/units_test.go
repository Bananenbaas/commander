// SPDX-License-Identifier: GPL-2.0-or-later

package folder

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestValidUnit(t *testing.T) {
	for _, id := range []string{"razer-basilisk-v3", "a-b", "8-bit", "a--b", strings.Repeat("a", 31) + "-" + strings.Repeat("b", 32)} {
		if !ValidUnit(id) {
			t.Errorf("%q was refused", id)
		}
	}
	for _, id := range []string{
		string(KB7), string(G703), string(DisplayPad), string(Everest), string(Motherboard),
		"con", "nul", "razer", "Razer-x", "a-b~2", "../a-b", "a-b/c", `a-b\c`, "-a", "a-", "-a-", "", "a_b-c", "a b-c", "a-b.", "\u00e9-a",
		strings.Repeat("a", 32) + "-" + strings.Repeat("b", 32),
	} {
		if ValidUnit(id) {
			t.Errorf("%q passed", id)
		}
	}
}

func TestUnits(t *testing.T) {
	dir := t.TempDir()
	if got := Units(dir); len(got) != 0 {
		t.Fatalf("an empty folder has %v", got)
	}
	for _, rel := range []string{
		"devices/zeta-one/settings.toml",
		"devices/acme-comet/settings.toml",
		"devices/acme-comet/profiles/a.toml",
		"devices/kb7/settings.toml",
		"devices/x~2/settings.toml",
		"devices/my-notes/profiles/a.toml",
		"devices/a-folder/settings.toml/x",
		"devices/a-file",
	} {
		path := Path(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := Units(dir), []Device{"acme-comet", "zeta-one"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
