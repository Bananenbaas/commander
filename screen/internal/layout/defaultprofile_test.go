// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"path/filepath"
	"strings"
	"testing"
)

func defaultName(c *Config) string {
	if c.Desktop == nil {
		return ""
	}
	return c.Desktop.Name
}

func gameNames(c *Config) string {
	var out []string
	for _, g := range c.Games {
		out = append(out, g.Name)
	}
	return strings.Join(out, ",")
}

func TestDefaultProfileWithoutChoice(t *testing.T) {
	c, err := Load(byProfile(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if defaultName(c) != "Desktop5" || c.DesktopProfile() != 0 || gameNames(c) != "StarCitizen,Notes" {
		t.Fatalf("default %q games %q profile %d", defaultName(c), gameNames(c), c.DesktopProfile())
	}
}

func TestDefaultProfileChosen(t *testing.T) {
	dir := byProfile(t, map[string]string{
		ProfilesSettingsFile:    "default = \"profiles/sc.toml\"\n",
		"profiles/desktop.toml": "[devices]\nkb7 = 0\n",
	})
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if defaultName(c) != "StarCitizen" || c.Desktop.Program != "" || c.DesktopProfile() != 1 {
		t.Fatalf("default %+v", c.Desktop)
	}
	if c.Desktop.File != filepath.Join(c.Dir, "profiles", "sc.toml") {
		t.Fatalf("default file %q", c.Desktop.File)
	}
	if gameNames(c) != "Desktop,Notes" {
		t.Fatalf("games %q", gameNames(c))
	}
	if p, g := c.Choose([]string{"StarCitizen.exe"}); p != 1 || g != nil {
		t.Fatalf("the default profile's program switched: %d %+v", p, g)
	}
	if p, g := c.Choose(nil); p != 1 || g != nil {
		t.Fatalf("no game: %d %+v", p, g)
	}
	if len(c.Profiles) != 3 || c.Profiles[0].Name != "Desktop" || c.Profiles[1].Name != "StarCitizen" {
		t.Fatalf("profiles %+v", c.Profiles)
	}
	if got := PadFileOf(c.Desktop); got != "sc.toml" {
		t.Fatalf("PadFileOf(def) = %q", got)
	}

	dir = byProfile(t, map[string]string{
		ProfilesSettingsFile:    "default = \"profiles/sc.toml\"\n",
		"profiles/desktop.toml": "name = \"Desktop\"\nprogram = \"Home.exe\"\n[devices]\nkb7 = 0\n",
	})
	if c, err = Load(dir); err != nil {
		t.Fatal(err)
	}
	if p, g := c.Choose([]string{"Home.exe"}); p != 0 || g == nil || g.Name != "Desktop" {
		t.Fatalf("Desktop's program: %d %+v", p, g)
	}
}

func TestDefaultProfileWithAProgram(t *testing.T) {
	dir := byProfile(t, map[string]string{
		"profiles/desktop.toml": "name = \"Desktop\"\nprogram = \"A.exe\"\n[devices]\nkb7 = 0\n",
	})
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if defaultName(c) != "Desktop" || c.Desktop.Program != "" {
		t.Fatalf("default %+v", c.Desktop)
	}
	if p, g := c.Choose([]string{"A.exe"}); p != 0 || g != nil {
		t.Fatalf("Choose: %d %+v", p, g)
	}
}

func TestDefaultProfileChoiceThatDoesNotFit(t *testing.T) {
	for _, def := range []string{"profiles/gone.toml", "profiles/off.toml", "sc.toml", "profiles/x/sc.toml", "profiles/desktop.toml", ""} {
		dir := byProfile(t, map[string]string{
			ProfilesSettingsFile: "default = \"" + def + "\"\n",
			"profiles/off.toml":  "name = \"Off\"\n",
		})
		c, err := Load(dir)
		if err != nil {
			t.Fatalf("%q: %v", def, err)
		}
		if defaultName(c) != "Desktop5" || gameNames(c) != "Off,StarCitizen,Notes" {
			t.Errorf("%q: default %q games %q", def, defaultName(c), gameNames(c))
		}
	}
	dir := tree(t, map[string]string{
		ProfilesSettingsFile:           "default = \"profiles/gone.toml\"\n",
		"profiles/sc.toml":             "name = \"SC\"\nprogram = \"SC.exe\"\n[devices]\nkb7 = 1\n",
		"devices/kb7/profiles/sc.toml": buttonTOML,
	})
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Desktop != nil || c.DesktopProfile() != 0 || gameNames(c) != "SC" {
		t.Fatalf("default %+v games %q", c.Desktop, gameNames(c))
	}
}

func TestDefaultProfileFileErrors(t *testing.T) {
	for _, data := range []string{"default = \"profiles/sc.toml\"\nother = 1\n", "default = \n"} {
		_, err := Load(byProfile(t, map[string]string{ProfilesSettingsFile: data}))
		if err == nil || !strings.Contains(err.Error(), ProfilesSettingsFile) {
			t.Errorf("%q: %v", data, err)
		}
	}
}

func TestDefaultProfileFromFiles(t *testing.T) {
	dir := byProfile(t, map[string]string{ProfilesSettingsFile: "default = \"profiles/sc.toml\"\n"})
	c, err := LoadWith(dir, map[string][]byte{ProfilesSettingsFile: []byte("default = \"profiles/notes.toml\"\n")})
	if err != nil {
		t.Fatal(err)
	}
	if defaultName(c) != "Notes" {
		t.Fatalf("default %q", defaultName(c))
	}
	if c, err = LoadWith(dir, map[string][]byte{ProfilesSettingsFile: nil}); err != nil || defaultName(c) != "Desktop5" {
		t.Fatalf("default %q, %v", defaultName(c), err)
	}
}

func TestProfilesFileRoundTrip(t *testing.T) {
	data, err := (&ProfilesFile{Default: DefaultRel("sc.toml")}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), Header) || !strings.Contains(string(data), "default = \"profiles/sc.toml\"") {
		t.Fatalf("encoded %q", data)
	}
	f, err := DecodeProfilesFile(data)
	if err != nil || f.Default != "profiles/sc.toml" {
		t.Fatalf("decoded %+v, %v", f, err)
	}
}

func TestDefaultProfileInBothForms(t *testing.T) {
	for _, def := range []string{"profiles/sc.toml", `profiles\sc.toml`, "games/sc.toml", `games\sc.toml`} {
		c, err := Load(byProfile(t, map[string]string{ProfilesSettingsFile: "default = '" + def + "'\n"}))
		if err != nil {
			t.Fatalf("%s: %v", def, err)
		}
		if defaultName(c) != "StarCitizen" {
			t.Errorf("%s: default %q", def, defaultName(c))
		}
	}
	c, err := Load(byProfile(t, map[string]string{ProfilesSettingsFile: "default = \"games/x/sc.toml\"\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if defaultName(c) != "Desktop5" {
		t.Errorf("a path in a folder of games/: default %q", defaultName(c))
	}
}

func TestIsRootLayout(t *testing.T) {
	for name, want := range map[string]bool{
		"kb7-sc.toml":      true,
		"KB7-SC.TOML":      true,
		"settings.toml":    false,
		"Settings.toml":    false,
		"profiles/sc.toml": false,
		"notes.txt":        false,
	} {
		if got := IsRootLayout(name); got != want {
			t.Errorf("IsRootLayout(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestSettingsFileAloneIsNoLayout(t *testing.T) {
	const choice = "default = \"profiles/sc.toml\"\n"
	onDisk := tree(t, map[string]string{ProfilesSettingsFile: choice})
	for _, c := range []struct {
		name  string
		dir   string
		files map[string][]byte
	}{
		{"on disk", onDisk, nil},
		{"on disk and given", onDisk, map[string][]byte{ProfilesSettingsFile: []byte(choice)}},
		{"given", t.TempDir(), map[string][]byte{ProfilesSettingsFile: []byte(choice)}},
	} {
		cfg, err := LoadWith(c.dir, c.files)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if cfg.Legacy || len(cfg.Profiles) != 0 || len(cfg.Games) != 0 {
			t.Errorf("%s: %+v, want an empty folder", c.name, cfg)
		}
	}
}
