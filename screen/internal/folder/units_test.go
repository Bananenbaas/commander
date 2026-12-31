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

func TestLightingProfile(t *testing.T) {
	for rel, want := range map[string]string{
		"devices/acme-comet/profiles/sc.toml":   "profiles/sc.toml",
		"devices/Everest/Profiles/SC.toml":      "profiles/SC.toml",
		"devices/kb7/profiles/sc.toml":          "",
		"devices/displaypad/profiles/sc.toml":   "",
		"devices/my.notes/profiles/sc.toml":     "",
		"devices/acme-comet/settings.toml":      "",
		"devices/acme-comet/profiles/a/sc.toml": "",
		"devices/acme-comet/defaults/sc.toml":   "",
		"backup/acme-comet/profiles/sc.toml":    "",
		"profiles/sc.toml":                      "",
	} {
		if got, ok := LightingProfile(rel); got != want || ok != (want != "") {
			t.Errorf("%s: %q, %v, want %q", rel, got, ok, want)
		}
	}
}

func TestUnits(t *testing.T) {
	dir := t.TempDir()
	if got := Units(dir); len(got) != 0 {
		t.Fatalf("an empty folder has %v", got)
	}
	const described = "[device]\nname = \"One\"\n"
	for rel, text := range map[string]string{
		"devices/zeta-one/settings.toml":     described,
		"devices/acme-comet/settings.toml":   "# mine\r\n [ device ] # Comet\r\nname = \"Comet\"\r\n",
		"devices/acme-comet/profiles/a.toml": "",
		"devices/acme-dots/settings.toml":    "\ufeffdevice.name = \"Dots\"\n",
		"devices/acme-torn/settings.toml":    "[device",
		"devices/acme-wrong/settings.toml":   "name = \n\n[device]\nname = \"Wrong\n",
		"devices/kb7/settings.toml":          described,
		"devices/x~2/settings.toml":          described,
		"devices/my-notes/profiles/a.toml":   described,
		"devices/a-folder/settings.toml/x":   described,
		"devices/a-file":                     described,
		"devices/kb7-backup/settings.toml":   "[screen]\noff_after = 12\n",
		"devices/everest-old/settings.toml":  "[dock]\nclock = 3\n",
		"devices/board-old/settings.toml":    "[[board]]\nname = \"device\"\n",
		"devices/games-old/settings.toml":    "[devices]\nkb7 = 0\n",
		"devices/an-empty/settings.toml":     "",
	} {
		path := Path(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := Units(dir), []Device{"acme-comet", "acme-dots", "acme-torn", "acme-wrong", "zeta-one"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
