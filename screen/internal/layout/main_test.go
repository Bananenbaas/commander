// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"path/filepath"
	"strings"
	"testing"
)

// mainName is the name of the main profile of c, "" when there is none.
func mainName(c *Config) string {
	if c.Desktop == nil {
		return ""
	}
	return c.Desktop.Name
}

// gameNames are the names of c's games other than the main profile.
func gameNames(c *Config) string {
	var out []string
	for _, g := range c.Games {
		out = append(out, g.Name)
	}
	return strings.Join(out, ",")
}

// TestMainProfileWithoutChoice: a folder without profiles/settings.toml, as
// every folder before the main profile could be chosen, has Desktop as its
// main profile.
func TestMainProfileWithoutChoice(t *testing.T) {
	c, err := Load(byProfile(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if mainName(c) != "Desktop5" || c.DesktopProfile() != 0 || gameNames(c) != "StarCitizen,Notes" {
		t.Fatalf("main %q games %q profile %d", mainName(c), gameNames(c), c.DesktopProfile())
	}
}

// TestMainProfileChosen: the game profile profiles/settings.toml names is
// the main profile. It is not among the games, its program is not used, and
// it is what the KB7 shows when no game runs. Desktop is an ordinary game
// profile that keeps its name, its place on the KB7 and its program.
func TestMainProfileChosen(t *testing.T) {
	dir := byProfile(t, map[string]string{
		ProfilesSettingsFile: "main = \"games/sc.toml\"\n",
		"games/desktop.toml": "[devices]\nkb7 = 0\n",
	})
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if mainName(c) != "StarCitizen" || c.Desktop.Program != "" || c.DesktopProfile() != 1 {
		t.Fatalf("main %+v", c.Desktop)
	}
	if c.Desktop.File != filepath.Join(c.Dir, "games", "sc.toml") {
		t.Fatalf("main file %q", c.Desktop.File)
	}
	if gameNames(c) != "Desktop,Notes" {
		t.Fatalf("games %q", gameNames(c))
	}
	if p, g := c.Choose([]string{"StarCitizen.exe"}); p != 1 || g != nil {
		t.Fatalf("the main profile's program switched: %d %+v", p, g)
	}
	if p, g := c.Choose(nil); p != 1 || g != nil {
		t.Fatalf("no game: %d %+v", p, g)
	}
	// The KB7's profiles follow the game profiles as before.
	if len(c.Profiles) != 3 || c.Profiles[0].Name != "Desktop" || c.Profiles[1].Name != "StarCitizen" {
		t.Fatalf("profiles %+v", c.Profiles)
	}
	if got := PadFileOf(c.Desktop); got != "sc.toml" {
		t.Fatalf("PadFileOf(main) = %q", got)
	}

	// Desktop as an ordinary game profile may have a program.
	dir = byProfile(t, map[string]string{
		ProfilesSettingsFile: "main = \"games/sc.toml\"\n",
		"games/desktop.toml": "name = \"Desktop\"\nprogram = \"Home.exe\"\n[devices]\nkb7 = 0\n",
	})
	if c, err = Load(dir); err != nil {
		t.Fatal(err)
	}
	if p, g := c.Choose([]string{"Home.exe"}); p != 0 || g == nil || g.Name != "Desktop" {
		t.Fatalf("Desktop's program: %d %+v", p, g)
	}
}

// TestMainProfileWithAProgram: a program left in the main profile's file,
// such as when a save stopped half way, is not used; the folder loads.
func TestMainProfileWithAProgram(t *testing.T) {
	dir := byProfile(t, map[string]string{
		"games/desktop.toml": "name = \"Desktop\"\nprogram = \"A.exe\"\n[devices]\nkb7 = 0\n",
	})
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if mainName(c) != "Desktop" || c.Desktop.Program != "" {
		t.Fatalf("main %+v", c.Desktop)
	}
	if p, g := c.Choose([]string{"A.exe"}); p != 0 || g != nil {
		t.Fatalf("Choose: %d %+v", p, g)
	}
}

// TestMainProfileChoiceThatDoesNotFit: a choice that names no game profile
// that can be the main profile (a file that is gone, a game profile that is
// not on the KB7, a path outside games/, or Desktop itself) loads, with
// Desktop as the main profile; without games/desktop.toml there is then no
// main profile's file, as in a folder that never had one.
func TestMainProfileChoiceThatDoesNotFit(t *testing.T) {
	for _, main := range []string{"games/gone.toml", "games/off.toml", "sc.toml", "games/x/sc.toml", "games/desktop.toml", ""} {
		dir := byProfile(t, map[string]string{
			ProfilesSettingsFile: "main = \"" + main + "\"\n",
			"games/off.toml":     "name = \"Off\"\n",
		})
		c, err := Load(dir)
		if err != nil {
			t.Fatalf("%q: %v", main, err)
		}
		if mainName(c) != "Desktop5" || gameNames(c) != "Off,StarCitizen,Notes" {
			t.Errorf("%q: main %q games %q", main, mainName(c), gameNames(c))
		}
	}
	dir := tree(t, map[string]string{
		ProfilesSettingsFile:   "main = \"games/gone.toml\"\n",
		"games/sc.toml":        "name = \"SC\"\nprogram = \"SC.exe\"\n[devices]\nkb7 = 1\n",
		"kb7/profiles/sc.toml": buttonTOML,
	})
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Desktop != nil || c.DesktopProfile() != 0 || gameNames(c) != "SC" {
		t.Fatalf("main %+v games %q", c.Desktop, gameNames(c))
	}
}

// TestMainProfileFileErrors: profiles/settings.toml is checked as every
// file of Commander: an unknown key or bad TOML is an error that names it.
func TestMainProfileFileErrors(t *testing.T) {
	for _, data := range []string{"main = \"games/sc.toml\"\nother = 1\n", "main = \n"} {
		_, err := Load(byProfile(t, map[string]string{ProfilesSettingsFile: data}))
		if err == nil || !strings.Contains(err.Error(), ProfilesSettingsFile) {
			t.Errorf("%q: %v", data, err)
		}
	}
}

// TestMainProfileFromFiles: LoadWith takes the choice from its files, and a
// nil there is no choice.
func TestMainProfileFromFiles(t *testing.T) {
	dir := byProfile(t, map[string]string{ProfilesSettingsFile: "main = \"games/sc.toml\"\n"})
	c, err := LoadWith(dir, map[string][]byte{ProfilesSettingsFile: []byte("main = \"games/notes.toml\"\n")})
	if err != nil {
		t.Fatal(err)
	}
	if mainName(c) != "Notes" {
		t.Fatalf("main %q", mainName(c))
	}
	if c, err = LoadWith(dir, map[string][]byte{ProfilesSettingsFile: nil}); err != nil || mainName(c) != "Desktop5" {
		t.Fatalf("main %q, %v", mainName(c), err)
	}
}

// TestProfilesFileRoundTrip: the file as Commander writes it reads back.
func TestProfilesFileRoundTrip(t *testing.T) {
	data, err := (&ProfilesFile{Main: MainRel("sc.toml")}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), Header) || !strings.Contains(string(data), "main = \"games/sc.toml\"") {
		t.Fatalf("encoded %q", data)
	}
	f, err := DecodeProfilesFile(data)
	if err != nil || f.Main != "games/sc.toml" {
		t.Fatalf("decoded %+v, %v", f, err)
	}
}
