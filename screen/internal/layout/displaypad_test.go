// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

// padFolder makes a configuration folder with devices/displaypad/ holding
// files.
func padFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, PadFolder), 0o755); err != nil {
		t.Fatal(err)
	}
	for n, c := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, filepath.FromSlash(n))), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, dir, filepath.FromSlash(n), c)
	}
	return dir
}

const padDesktop = `[[button]]
position = 0
title = "Mail"
action = ["open https://example.org"]

[[button]]
position = 11
title = "Talk"
action = ["LCtrl+T"]
mode = "hold"
`

func TestLoadPad(t *testing.T) {
	dir := padFolder(t, map[string]string{
		"devices/displaypad/profiles/desktop.toml":  padDesktop,
		"devices/displaypad/profiles/SC.toml":       "[[button]]\nposition = 6\naction = [\"F1\"]\nconfirm = \"hold 1s\"\n",
		"devices/displaypad/profiles/settings.toml": "",
		"devices/displaypad/settings.toml":          "brightness = 40\nlock_picture = \"media/pictures/lock.png\"\n",
		"media/pictures/lock.png":                   "not read here",
		"devices/displaypad/profiles/notes.txt":     "not a toml file",
	})
	pad, err := LoadPad(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pad.Brightness != 40 {
		t.Errorf("Brightness %d, want 40", pad.Brightness)
	}
	if want := filepath.Join(dir, "media", "pictures", "lock.png"); pad.LockPicture != want {
		t.Errorf("LockPicture %q, want %q", pad.LockPicture, want)
	}
	d := pad.Buttons["desktop.toml"]
	if len(d) != 2 || d[0].Position != 0 || d[0].Page != 1 || d[1].Position != 11 || d[1].Mode != Hold {
		t.Fatalf("desktop buttons %+v", d)
	}
	if _, ok := d[0].Action[0].(action.Open); !ok {
		t.Errorf("the first step is %T, want an Open", d[0].Action[0])
	}
	sc := pad.Buttons["sc.toml"]
	if len(sc) != 1 || sc[0].Position != 6 || sc[0].Confirm == 0 {
		t.Fatalf("sc buttons %+v", sc)
	}
	if _, ok := pad.Buttons["settings.toml"]; !ok {
		t.Error("settings.toml is not listed as a file of buttons")
	}
}

func TestLoadPadWithoutFolder(t *testing.T) {
	pad, err := LoadPad(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if pad.Brightness != -1 || pad.LockPicture != "" || len(pad.Buttons) != 0 {
		t.Fatalf("pad %+v, want nothing", pad)
	}
}

func TestLoadPadWithFiles(t *testing.T) {
	dir := padFolder(t, map[string]string{"devices/displaypad/profiles/desktop.toml": padDesktop})
	pad, err := LoadPad(dir, map[string][]byte{
		"devices/displaypad/profiles/desktop.toml": nil,
		"devices/displaypad/profiles/dayz.toml":    []byte("[[button]]\nposition = 3\naction = [\"wait 10ms\"]\n"),
		"devices/displaypad/settings.toml":         []byte("brightness = 0\n"),
		"profiles/dayz.toml":                       []byte("not a pad file"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pad.Buttons["desktop.toml"]; ok {
		t.Error("a file removed by the caller was read")
	}
	if len(pad.Buttons["dayz.toml"]) != 1 || pad.Brightness != 0 {
		t.Fatalf("pad %+v", pad)
	}
}

func TestLoadPadErrors(t *testing.T) {
	for _, c := range []struct{ name, file, data, want string }{
		{"position 12", "devices/displaypad/profiles/sc.toml", "[[button]]\nposition = 12\naction = [\"A\"]\n", "position must be 0 to 11"},
		{"a page", "devices/displaypad/profiles/sc.toml", "[[button]]\npage = 1\nposition = 1\naction = [\"A\"]\n", "unknown key"},
		{"a state", "devices/displaypad/profiles/sc.toml", "[[button]]\nposition = 1\nstate = \"x\"\n", "unknown key"},
		{"no steps", "devices/displaypad/profiles/sc.toml", "[[button]]\nposition = 1\n", "at least one step"},
		{"twice", "devices/displaypad/profiles/sc.toml", "[[button]]\nposition = 1\naction = [\"A\"]\n[[button]]\nposition = 1\naction = [\"B\"]\n", "duplicate button"},
		{"brightness elsewhere", "devices/displaypad/profiles/sc.toml", "brightness = 10\n", "belong in devices/displaypad/settings.toml"},
		{"brightness 101", "devices/displaypad/settings.toml", "brightness = 101\n", "0 to 100"},
		{"no lock picture", "devices/displaypad/settings.toml", "lock_picture = \"media/pictures/gone.png\"\n", "does not exist"},
		{"a button among the settings", "devices/displaypad/settings.toml", "brightness = 10\n[[button]]\nposition = 1\naction = [\"A\"]\n", "unknown key(s): button"},
		{"brightness of a game profile called Settings", "devices/displaypad/profiles/settings.toml", "brightness = 10\n", "belong in devices/displaypad/settings.toml"},
	} {
		dir := padFolder(t, map[string]string{c.file: c.data})
		_, err := LoadPad(dir, nil)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), c.file+": ") {
			t.Errorf("%s: %v, want an error naming %s with %q", c.name, err, c.file, c.want)
		}
	}
}

func TestCheckPadButton(t *testing.T) {
	var fe *FieldError
	err := CheckPadButton(t.TempDir(), PadButton{Position: -1, Action: []string{"A"}})
	if !errors.As(err, &fe) || fe.Field != "position" {
		t.Fatalf("position -1: %v", err)
	}
	err = CheckPadButton(t.TempDir(), PadButton{Position: 3, Action: []string{"Nope"}})
	if !errors.As(err, &fe) || fe.Field != "action" || fe.Step != 0 {
		t.Fatalf("an unknown key: %v", err)
	}
	if err := CheckPadButton(t.TempDir(), PadButton{Position: 11, Title: "OK", Action: []string{"A"}}); err != nil {
		t.Fatal(err)
	}
}

func TestPadFileOf(t *testing.T) {
	for _, c := range []struct {
		g    *Game
		want string
	}{
		{nil, "desktop.toml"},
		{&Game{Name: "Desktop", File: "/c/profiles/desktop.toml"}, "desktop.toml"},
		{&Game{Name: "Star Citizen", Program: "StarCitizen.exe", File: filepath.Join("c", "profiles", "Star-Citizen.toml")}, "star-citizen.toml"},
		{&Game{Name: "sc", Program: "sc.exe", File: filepath.Join("c", "kb7-sc.toml")}, "kb7-sc.toml"},
	} {
		if got := PadFileOf(c.g); got != c.want {
			t.Errorf("PadFileOf(%+v) = %q, want %q", c.g, got, c.want)
		}
	}
}

func TestShownFile(t *testing.T) {
	sc := &Game{Name: "Star Citizen", Program: "StarCitizen.exe", File: filepath.Join("c", "profiles", "sc.toml")}
	dayz := &Game{Name: "DayZ", Program: "DayZ_x64.exe", File: filepath.Join("c", "profiles", "dayz.toml")}
	p := &Pad{Buttons: map[string][]Button{
		"sc.toml":   {{Page: 1, Position: 4}},
		"dayz.toml": {},
	}}
	for _, c := range []struct {
		g    *Game
		want string
	}{
		{nil, "desktop.toml"},
		{sc, "sc.toml"},
		{dayz, "desktop.toml"}, // a file without buttons
		{&Game{Name: "New", Program: "new.exe", File: filepath.Join("c", "profiles", "new.toml")}, "desktop.toml"}, // no file
	} {
		if got := p.ShownFile(c.g, nil); got != c.want {
			t.Errorf("ShownFile(%+v) = %q, want %q", c.g, got, c.want)
		}
	}
	// Desktop shows its own, also without buttons.
	if got := (&Pad{}).ShownFile(nil, nil); got != "desktop.toml" {
		t.Errorf("Desktop shows %q", got)
	}
}

// TestShownFileOfAnotherDefault: with another game profile as the default
// profile, a game profile without buttons of its own shows the default
// profile's, the default profile always shows its own, and Desktop is an
// ordinary game profile with its own buttons.
func TestShownFileOfAnotherDefault(t *testing.T) {
	sc := &Game{Name: "Star Citizen", File: filepath.Join("c", "profiles", "sc.toml")}
	desk := &Game{Name: "Desktop", File: filepath.Join("c", "profiles", "desktop.toml")}
	dayz := &Game{Name: "DayZ", Program: "DayZ_x64.exe", File: filepath.Join("c", "profiles", "dayz.toml")}
	p := &Pad{Buttons: map[string][]Button{
		"desktop.toml": {{Page: 1, Position: 1}},
	}}
	for _, c := range []struct {
		g    *Game
		want string
	}{
		{nil, "sc.toml"},
		{sc, "sc.toml"},
		{dayz, "sc.toml"},
		{desk, "desktop.toml"},
	} {
		if got := p.ShownFile(c.g, sc); got != c.want {
			t.Errorf("ShownFile(%+v) = %q, want %q", c.g, got, c.want)
		}
	}
	if got := (&Pad{}).ShownFile(desk, sc); got != "sc.toml" {
		t.Errorf("Desktop without buttons shows %q", got)
	}
}

func TestPadFileRoundTrip(t *testing.T) {
	b := int64(55)
	f := &PadFile{Brightness: &b, LockPicture: "media/pictures/lock.png", Buttons: []PadButton{{Position: 2, Title: "A", Action: []string{"A"}}}}
	data, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), Header) || strings.Contains(string(data), "page") {
		t.Fatalf("encoded:\n%s", data)
	}
	back, err := DecodePadFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if *back.Brightness != 55 || back.LockPicture != f.LockPicture || len(back.Buttons) != 1 || back.Buttons[0].Position != 2 {
		t.Fatalf("decoded %+v", back)
	}
}

func TestPadSettingsRoundTrip(t *testing.T) {
	b, zoom, x, y := int64(55), 2.0, 0.25, 0.75
	f := &PadSettings{Brightness: &b, LockPicture: "media/pictures/lock.png", LockPictureZoom: &zoom, LockPictureX: &x, LockPictureY: &y}
	data, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), Header) {
		t.Fatalf("encoded:\n%s", data)
	}
	back, err := DecodePadSettings(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, f) {
		t.Fatalf("decoded %+v, want %+v", back, f)
	}
}

func TestLoadPadWithoutItsSettings(t *testing.T) {
	dir := padFolder(t, map[string]string{
		"devices/displaypad/settings.toml":         "brightness = 40\n",
		"devices/displaypad/profiles/desktop.toml": padDesktop,
	})
	pad, err := LoadPad(dir, map[string][]byte{"devices/displaypad/settings.toml": nil})
	if err != nil {
		t.Fatal(err)
	}
	if pad.Brightness != -1 || len(pad.Buttons["desktop.toml"]) != 2 {
		t.Fatalf("pad %+v, want the buttons and no settings", pad)
	}
}

func TestPadFileOfLoadedGames(t *testing.T) {
	c, err := Load(byProfile(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, g := range append([]Game{*c.Desktop}, c.Games...) {
		if want := filepath.Join(c.Dir, "profiles"); filepath.Dir(g.File) != want {
			t.Errorf("the file of %s is %s, want it in %s", g.Name, g.File, want)
		}
		if IsDesktopFile(g.File) != (g.Name == c.Desktop.Name) {
			t.Errorf("IsDesktopFile(%s) = %v", g.File, IsDesktopFile(g.File))
		}
		got[PadFileOf(&g)] = true
	}
	if len(got) != 3 || !got["desktop.toml"] || !got["sc.toml"] || !got["notes.toml"] {
		t.Errorf("the DisplayPad files are %v", got)
	}
}
