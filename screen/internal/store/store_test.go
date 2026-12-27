// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func steps(t *testing.T, ss ...string) []action.Step {
	t.Helper()
	var out []action.Step
	for _, s := range ss {
		st, err := action.ParseStep(s)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, st)
	}
	return out
}

func TestChangedTextOnAPicture(t *testing.T) {
	b := layout.Button{Picture: "image.png", Title: "Map", PictureText: true}
	was := &layout.Profile{Buttons: []layout.Button{b}}
	b.Title = "Radar"
	now := &layout.Profile{Buttons: []layout.Button{b}}
	if Decide(was, now) != Apply {
		t.Error("missed the new text")
	}
	was.Buttons[0].PictureText, now.Buttons[0].PictureText = false, false
	if Decide(was, now) != NoChange {
		t.Error("redrew a picture alone")
	}
}

func TestDecide(t *testing.T) {
	red := color.NRGBA{R: 0xFF, A: 0xFF}
	base := func() *layout.Profile {
		return &layout.Profile{Number: 1, File: "kb7-sc.toml", Buttons: []layout.Button{
			{Page: 1, Position: 0, Title: "Gear", Label: "GEAR", Color: red, Action: steps(t, "G")},
			{Page: 1, Position: 1, Title: "Boost", Color: red, Mode: layout.Hold, Action: steps(t, "LShift")},
			{Page: 2, Position: 0, Title: "Light", Color: red, State: "gear", Picture: "p.png"},
		}}
	}
	cases := []struct {
		name   string
		change func(p *layout.Profile)
		want   Change
	}{
		{"same", func(p *layout.Profile) {}, NoChange},
		{"action", func(p *layout.Profile) { p.Buttons[0].Action = steps(t, "H") }, Reload},
		{"mode", func(p *layout.Profile) { p.Buttons[1].Mode = layout.Tap }, Reload},
		{"confirm", func(p *layout.Profile) { p.Buttons[0].Confirm = time.Second }, Reload},
		{"state", func(p *layout.Profile) { p.Buttons[2].State = "quantum" }, Reload},
		{"frame", func(p *layout.Profile) { p.Buttons[0].NoFrame = true }, Apply},
		{"hidden", func(p *layout.Profile) { p.Buttons[0].HideTitle = true }, Apply},
		{"symbol size", func(p *layout.Profile) { p.Buttons[0].SymbolSize = 85 }, Apply},
		{"title color", func(p *layout.Profile) { p.Buttons[0].TitleColor = red }, Apply},
		{"title", func(p *layout.Profile) { p.Buttons[0].Title = "Wheels" }, Apply},
		{"color", func(p *layout.Profile) { p.Buttons[0].Color = color.NRGBA{B: 0xFF, A: 0xFF} }, Apply},
		{"symbol", func(p *layout.Profile) { p.Buttons[0].Symbol = "s.png" }, Apply},
		{"picture", func(p *layout.Profile) { p.Buttons[2].Picture = "q.png" }, Apply},
		{"label", func(p *layout.Profile) { p.Buttons[0].Label = "WHEELS" }, Apply},
		{"title place", func(p *layout.Profile) { p.Buttons[0].TitleAt = picture.Place{X: 0.5, Y: 0.5, Set: true} }, Apply},
		{"title size", func(p *layout.Profile) { p.Buttons[0].TitleSize = "large" }, Apply},
		{"font", func(p *layout.Profile) { p.Buttons[0].Font = "Orbitron" }, Apply},
		{"picture text", func(p *layout.Profile) { p.Buttons[2].PictureText = true }, Apply},
		{"picture zoom", func(p *layout.Profile) { p.Buttons[2].Crop.Zoom = 2 }, Apply},
		{"picture place", func(p *layout.Profile) { p.Buttons[2].Crop.At = picture.Place{X: 0, Y: 1, Set: true} }, Apply},
		{"plugin value", func(p *layout.Profile) {
			p.Buttons[0].Shows = &layout.PluginValue{Plugin: "sc", Value: "shields", Text: "{value}"}
		}, Apply},
		{"added", func(p *layout.Profile) {
			p.Buttons = append(p.Buttons, layout.Button{Page: 3, Position: 0, Action: steps(t, "A")})
		}, Apply},
		{"removed", func(p *layout.Profile) { p.Buttons = p.Buttons[:2] }, Apply},
		{"moved", func(p *layout.Profile) { p.Buttons[1].Position = 5 }, Apply},
		{"reordered only", func(p *layout.Profile) { p.Buttons[0], p.Buttons[1] = p.Buttons[1], p.Buttons[0] }, NoChange},
		{"action and title", func(p *layout.Profile) {
			p.Buttons[0].Action = steps(t, "H")
			p.Buttons[1].Title = "Afterburner"
		}, Apply},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := base()
			c.change(p)
			if got := Decide(base(), p); got != c.want {
				t.Fatalf("Decide = %v, want %v", got, c.want)
			}
		})
	}
	if got := Decide(nil, base()); got != Apply {
		t.Errorf("Decide(nil, p) = %v, want apply", got)
	}
	for c, s := range map[Change]string{NoChange: "none", Reload: "reload", Apply: "apply"} {
		if c.String() != s {
			t.Errorf("%d.String() = %q, want %q", c, c.String(), s)
		}
	}
}

const handSC = `# Star Citizen, written by hand.
profile = 1
name = "SC"   # shown on the keyboard

[light]
fps = 30

[[light.layer]]
effect = "state"
name = "gear"
toggle = "N"
keys = ["N"]
color = "#30E070"

[stored_light]
color = "#112233"
brightness = 50

# The landing gear.
[[button]]
page = 1
position = 0
title = "Gear"
label = "GEAR"
color = "#FF0000"
action = ["N"]
state = "gear"
confirm = "hold 1s"

[[button]]
page = 1
position = 1
title = "Boost"
mode = "hold"
action = ["LShift"]

[[button]]
page = 2
position = 3
title = "Hail"
action = ["open https://example.org", "wait 600ms", "LCtrl+H"]
`

const handDesk = "profile = 0\n[[button]]\npage = 1\nposition = 0\ntitle = \"Mail\"\naction = [\"A\"]\n"

func handFolder(t *testing.T) string {
	return folder(t, perGame(map[string]string{"kb7-desk.toml": handDesk, "kb7-sc.toml": handSC}))
}

const (
	scRel   = "devices/kb7/profiles/kb7-sc.toml"
	deskRel = "devices/kb7/profiles/desktop.toml"
)

var (
	layoutProfile = regexp.MustCompile(`(?m)^profile = (\d)\n`)
	layoutName    = regexp.MustCompile(`(?m)^name = "([^"]*)".*\n`)
)

func kb7Part(s string) string {
	head, rest := s, ""
	if i := strings.Index(s, "\n["); i >= 0 {
		head, rest = s[:i+1], s[i+1:]
	}
	return layoutName.ReplaceAllString(layoutProfile.ReplaceAllString(head, ""), "") + rest
}

func perGame(files map[string]string) map[string]string {
	out := map[string]string{}
	for rel, data := range files {
		m := layoutProfile.FindStringSubmatch(data)
		if strings.Contains(rel, "/") || !strings.HasSuffix(rel, ".toml") || m == nil {
			out[rel] = data
			continue
		}
		stem := strings.TrimSuffix(rel, ".toml")
		name := stem
		head := data
		if i := strings.Index(data, "\n["); i >= 0 {
			head = data[:i]
		}
		if n := layoutName.FindStringSubmatch(head); n != nil && n[1] != "" {
			name = n[1]
		}
		if m[1] == "0" {
			stem = "desktop"
			out["profiles/desktop.toml"] = "[devices]\nkb7 = 0\n"
		} else {
			out["profiles/"+stem+".toml"] = fmt.Sprintf("name = %q\n[devices]\nkb7 = %s\n", name, m[1])
		}
		out["devices/kb7/profiles/"+stem+".toml"] = kb7Part(data)
	}
	return out
}

func buttonsOf(t *testing.T, dir, rel string) ([]layout.FileButton, string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	f, err := layout.DecodeFile(data)
	if err != nil {
		t.Fatal(err)
	}
	return f.Buttons, ButtonsVersion(rel, f)
}

func mustLoad(t *testing.T, dir string) *layout.Config {
	t.Helper()
	cfg, err := layout.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		m[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSaveButtons(t *testing.T) {
	dir := handFolder(t)
	before := mustLoad(t, dir)
	buttons, base := buttonsOf(t, dir, scRel)
	buttons[1].Title = "Afterburner"

	res, err := SaveButtons(dir, 1, base, buttons)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, scRel))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), layout.Header) {
		t.Errorf("saved file does not start with the header:\n%s", data)
	}
	saved, err := layout.DecodeFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if res.Version != ButtonsVersion(scRel, saved) {
		t.Errorf("Version = %q, want the buttons version %q", res.Version, ButtonsVersion(scRel, saved))
	}
	if res.Change != Apply {
		t.Errorf("Change = %v, want apply", res.Change)
	}
	if res.Migrated {
		t.Error("Migrated without any switch_when_running")
	}
	if len(res.Backups) != 1 || !strings.HasPrefix(res.Backups[0], "backup/changed/devices-kb7-profiles-kb7-sc-") {
		t.Fatalf("Backups = %v", res.Backups)
	}
	if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(res.Backups[0]))); err != nil || string(b) != kb7Part(handSC) {
		t.Fatalf("backup does not hold the original (%v)", err)
	}

	after := mustLoad(t, dir)
	old, _ := layout.DecodeFile([]byte(handSC))
	if !reflect.DeepEqual(old.Light, saved.Light) {
		t.Errorf("light changed:\n%+v\n%+v", old.Light, saved.Light)
	}
	for i := range before.Profiles {
		before.Profiles[i].Light, after.Profiles[i].Light = nil, nil
	}
	before.Profiles[1].Buttons[1].Title = "Afterburner"
	if !reflect.DeepEqual(before.Profiles, after.Profiles) {
		t.Errorf("profiles differ beyond the title:\nbefore %+v\nafter  %+v", before.Profiles, after.Profiles)
	}
	if desk, _ := os.ReadFile(filepath.Join(dir, deskRel)); string(desk) != kb7Part(handDesk) {
		t.Error("the other layout was rewritten")
	}
}

func TestSaveButtonsMigratesOnce(t *testing.T) {
	dir := migrationFolder(t, nil)
	buttons, _ := buttonsOf(t, dir, "kb7-0.toml")
	base := ButtonsVersion(deskRel, &layout.File{Buttons: buttons})
	buttons[0].Title = "Mail"
	res, err := SaveButtons(dir, 0, base, buttons)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Migrated || res.Change < Reload {
		t.Fatalf("first save: Migrated %v, Change %v", res.Migrated, res.Change)
	}
	if len(res.Backups) != 3 {
		t.Errorf("first save backed up %v, want the three hand-written layouts", res.Backups)
	}
	cfg := mustLoad(t, dir)
	for _, p := range cfg.Profiles {
		if p.SwitchWhenRunning != "" {
			t.Errorf("%s keeps switch_when_running", filepath.Base(p.File))
		}
	}
	if p, _ := cfg.Choose([]string{"StarCitizen.exe"}); p != 1 {
		t.Errorf("StarCitizen.exe chooses %d, want 1", p)
	}
	if cfg.Desktop == nil || *cfg.Desktop.KB7 != 0 {
		t.Errorf("Desktop = %+v", cfg.Desktop)
	}

	buttons[0].Title = "Inbox"
	res, err = SaveButtons(dir, 0, res.Version, buttons)
	if err != nil {
		t.Fatal(err)
	}
	if res.Migrated {
		t.Error("second save migrated again")
	}
	if len(res.Backups) != 0 {
		t.Errorf("second save made backups %v", res.Backups)
	}
	if res.Change != Apply {
		t.Errorf("second save Change = %v, want apply", res.Change)
	}
}

func TestSaveButtonsRefuses(t *testing.T) {
	sixteen := func(t *testing.T, dir string) []layout.FileButton {
		var bs []layout.FileButton
		for i := 0; i < 15; i++ {
			bs = append(bs, layout.FileButton{Page: 1 + i/12, Position: i % 12, Title: fmt.Sprintf("B%d", i), Action: []string{"A"}})
		}
		return bs
	}
	badColor := func(t *testing.T, dir string) []layout.FileButton {
		bs, _ := buttonsOf(t, dir, scRel)
		bs[1].Color = "red"
		return bs
	}
	cases := []struct {
		name    string
		dir     func(t *testing.T) string
		slot    byte
		stale   bool
		buttons func(t *testing.T, dir string) []layout.FileButton
		check   func(t *testing.T, err error)
	}{
		{"stale version", handFolder, 1, true,
			func(t *testing.T, dir string) []layout.FileButton {
				bs, _ := buttonsOf(t, dir, scRel)
				return bs
			},
			func(t *testing.T, err error) {
				if !errors.Is(err, ErrChanged) {
					t.Fatalf("err = %v, want ErrChanged", err)
				}
			}},
		{"bad color", handFolder, 1, false, badColor, func(t *testing.T, err error) {
			var be *ButtonError
			if !errors.As(err, &be) || be.Page != 1 || be.Position != 1 || be.Err.Field != "color" {
				t.Fatalf("err = %#v, want a ButtonError for page 1 position 1, field color", err)
			}
		}},
		{"bad color before migrating", func(t *testing.T) string {
			return migrationFolder(t, map[string]string{"kb7-sc.toml": "profile = 3\n[[button]]\npage = 1\nposition = 0\naction = [\"A\"]\n[[button]]\npage = 1\nposition = 1\naction = [\"A\"]\n"})
		}, 3, false, func(t *testing.T, dir string) []layout.FileButton {
			bs, _ := buttonsOf(t, dir, "kb7-sc.toml")
			bs[1].Color = "red"
			return bs
		}, func(t *testing.T, err error) {
			var be *ButtonError
			if !errors.As(err, &be) || be.Err.Field != "color" {
				t.Fatalf("err = %v, want a ButtonError for color", err)
			}
		}},
		{"duplicate position", handFolder, 1, false, func(t *testing.T, dir string) []layout.FileButton {
			bs, _ := buttonsOf(t, dir, scRel)
			bs[1].Position = 0
			return bs
		}, func(t *testing.T, err error) {
			var be *ButtonError
			if !errors.As(err, &be) || be.Page != 1 || be.Position != 0 || be.Err.Field != "position" {
				t.Fatalf("err = %v, want a ButtonError for the position", err)
			}
		}},
		{"another layout has an error", func(t *testing.T) string {
			return folder(t, perGame(map[string]string{
				"kb7-sc.toml":  handSC,
				"kb7-bad.toml": "profile = 2\n[[button]]\npage = 1\nposition = 0\ncolor = \"red\"\naction = [\"A\"]\n",
			}))
		}, 1, false, func(t *testing.T, dir string) []layout.FileButton {
			bs, _ := buttonsOf(t, dir, scRel)
			return bs
		},
			func(t *testing.T, err error) {
				want := `devices/kb7/profiles/kb7-bad.toml has an error, fix it first: devices/kb7/profiles/kb7-bad.toml: page 1 position 0: color must be #RRGGBB or #RRGGBBAA, got "red"`
				var be *ButtonError
				if err == nil || err.Error() != want || errors.As(err, &be) {
					t.Fatalf("err = %v, want %q", err, want)
				}
			}},
		{"sixteen pictures", handFolder, 1, false, sixteen, func(t *testing.T, err error) {
			var pe *PicturesError
			if !errors.As(err, &pe) || pe.Max != 15 || pe.Want != 16 {
				t.Fatalf("err = %#v, want a PicturesError of 15 and 16", err)
			}
			if want := "The KB7 can hold 15 different pictures. This would make 16."; err == nil || err.Error() != want {
				t.Fatalf("err = %v, want %q", err, want)
			}
		}},
		{"picture that does not render", func(t *testing.T) string {
			return folder(t, perGame(map[string]string{"kb7-sc.toml": handSC, "media/pictures/bad.png": "not a PNG"}))
		}, 1, false, func(t *testing.T, dir string) []layout.FileButton {
			bs, _ := buttonsOf(t, dir, scRel)
			bs[2].Picture = "media/pictures/bad.png"
			return bs
		}, func(t *testing.T, err error) {
			var be *ButtonError
			if !errors.As(err, &be) || be.Page != 2 || be.Position != 3 || be.Err.Field != "picture" {
				t.Fatalf("err = %v, want a ButtonError for the picture of page 2 position 3", err)
			}
		}},
		{"no layout", handFolder, 4, false, sixteen, func(t *testing.T, err error) {
			if want := "There's no profile 5."; err == nil || err.Error() != want {
				t.Fatalf("err = %v, want %q", err, want)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := c.dir(t)
			base := "0000000000000000"
			if !c.stale {
				if rel, data, err := LayoutFile(dir, c.slot); err == nil {
					if f, err := layout.DecodeFile(data); err == nil {
						base = ButtonsVersion(rel, f)
					}
				}
			}
			bs := c.buttons(t, dir)
			before := snapshot(t, dir)
			_, err := SaveButtons(dir, c.slot, base, bs)
			c.check(t, err)
			if after := snapshot(t, dir); !reflect.DeepEqual(before, after) {
				t.Fatalf("the folder changed:\nbefore %v\nafter  %v", keys(before), keys(after))
			}
		})
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestSaveButtonsInterrupted(t *testing.T) {
	dir := migrationFolder(t, nil)
	broken := errors.New("disk full")
	orig := newSaveWriter
	t.Cleanup(func() { newSaveWriter = orig })
	calls := 0
	newSaveWriter = func(dir string) *writer {
		w := newWriter(dir)
		next := w.writeFile
		w.writeFile = func(path string, data []byte) error {
			calls++
			if calls == 6 {
				return broken
			}
			return next(path, data)
		}
		return w
	}

	buttons, _ := buttonsOf(t, dir, "kb7-0.toml")
	base := ButtonsVersion(deskRel, &layout.File{Buttons: buttons})
	buttons[0].Title = "Mail"
	res, err := SaveButtons(dir, 0, base, buttons)
	if !errors.Is(err, broken) {
		t.Fatalf("err = %v, want the write error", err)
	}
	if len(res.Backups) != 2 {
		t.Errorf("Backups = %v, want the two made before the failing write", res.Backups)
	}
	if !res.Written {
		t.Error("Written = false, but files were written before the failure")
	}
	mustLoad(t, dir)
	for rel := range snapshot(t, dir) {
		if strings.Contains(rel, ".tmp-") {
			t.Errorf("temporary file %s left behind", rel)
		}
	}
}

func TestSaveButtonsFirstWriteFails(t *testing.T) {
	dir := migrationFolder(t, nil)
	broken := errors.New("disk full")
	orig := newSaveWriter
	t.Cleanup(func() { newSaveWriter = orig })
	newSaveWriter = func(dir string) *writer {
		w := newWriter(dir)
		w.writeFile = func(string, []byte) error { return broken }
		return w
	}
	buttons, _ := buttonsOf(t, dir, "kb7-0.toml")
	base := ButtonsVersion(deskRel, &layout.File{Buttons: buttons})
	buttons[0].Title = "Mail"
	res, err := SaveButtons(dir, 0, base, buttons)
	if !errors.Is(err, broken) {
		t.Fatalf("err = %v, want the write error", err)
	}
	if res.Written {
		t.Error("Written = true, but no file was written")
	}
}

func stack(t *testing.T, color string) *light.Stack {
	t.Helper()
	st, err := light.Build(light.Config{Layers: []light.LayerConfig{{Effect: "static", Settings: map[string]any{"color": color}}}})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestDecideLighting(t *testing.T) {
	red := color.NRGBA{R: 0xFF, A: 0xFF}
	base := func(stored *layout.StoredLight) *layout.Profile {
		return &layout.Profile{Number: 1, Light: stack(t, "#FF0000"), StoredLight: stored}
	}
	still := func() *layout.StoredLight { return &layout.StoredLight{Brightness: 50} }
	solid := func() *layout.StoredLight { return &layout.StoredLight{Color: red, Brightness: -1} }
	cases := []struct {
		name     string
		old, new *layout.Profile
		want     Change
	}{
		{"nothing changed", base(solid()), base(solid()), NoChange},
		{"light changed, no stored light", base(nil), &layout.Profile{Number: 1, Light: stack(t, "#0000FF")}, Apply},
		{"light changed, stored still", base(still()), &layout.Profile{Number: 1, Light: stack(t, "#0000FF"), StoredLight: still()}, Apply},
		{"light changed, stored color", base(solid()), &layout.Profile{Number: 1, Light: stack(t, "#0000FF"), StoredLight: solid()}, Reload},
		{"light removed, stored color", base(solid()), &layout.Profile{Number: 1, StoredLight: solid()}, Reload},
		{"stored brightness changed", base(still()), base(&layout.StoredLight{Brightness: 80}), Apply},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Decide(c.old, c.new); got != c.want {
				t.Fatalf("Decide = %v, want %v", got, c.want)
			}
		})
	}
}

func fileOf(t *testing.T, dir, rel string) *layout.File {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	f, err := layout.DecodeFile(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func lightPtr(l *layout.FileLight) **layout.FileLight { return &l }

var noState = strings.Replace(handSC, "state = \"gear\"\n", "", 1)

func TestSaveProfileVersionsPerSection(t *testing.T) {
	blue := &layout.FileLight{Layers: []map[string]any{
		{"effect": "static", "color": "#0000FF"},
		{"effect": "state", "name": "gear", "toggle": "N", "keys": []string{"N"}, "color": "#30E070"},
	}}

	t.Run("lighting with a stale buttons version", func(t *testing.T) {
		dir := handFolder(t)
		f := fileOf(t, dir, scRel)
		bases := map[string]string{"buttons": "0000000000000000", "light": LightVersion(scRel, f)}
		res, err := SaveProfile(dir, 1, bases, Edit{Light: lightPtr(blue)})
		if err != nil {
			t.Fatal(err)
		}
		saved := fileOf(t, dir, scRel)
		if res.Version != LightVersion(scRel, saved) {
			t.Errorf("Version = %q, want the lighting version %q", res.Version, LightVersion(scRel, saved))
		}
		if res.Version == LightVersion(scRel, f) {
			t.Error("the lighting version did not change")
		}
		if ButtonsVersion(scRel, saved) != ButtonsVersion(scRel, f) {
			t.Error("the buttons version changed in a lighting save")
		}
		if res.Change != Reload {
			t.Errorf("Change = %v, want reload (the profile has a stored color)", res.Change)
		}
	})

	t.Run("buttons with a stale lighting version", func(t *testing.T) {
		dir := handFolder(t)
		f := fileOf(t, dir, scRel)
		f.Buttons[1].Title = "Afterburner"
		bases := map[string]string{"buttons": ButtonsVersion(scRel, fileOf(t, dir, scRel)), "light": "0000000000000000"}
		if _, err := SaveProfile(dir, 1, bases, Edit{Buttons: &f.Buttons}); err != nil {
			t.Fatal(err)
		}
		if got := fileOf(t, dir, scRel).Buttons[1].Title; got != "Afterburner" {
			t.Errorf("title = %q", got)
		}
	})

	t.Run("stale lighting version", func(t *testing.T) {
		dir := handFolder(t)
		f := fileOf(t, dir, scRel)
		before := snapshot(t, dir)
		bases := map[string]string{"buttons": ButtonsVersion(scRel, f), "light": "0000000000000000"}
		if _, err := SaveProfile(dir, 1, bases, Edit{Light: lightPtr(blue)}); !errors.Is(err, ErrChanged) {
			t.Fatalf("err = %v, want ErrChanged", err)
		}
		var none *layout.FileStored
		if _, err := SaveProfile(dir, 1, bases, Edit{StoredLight: &none}); !errors.Is(err, ErrChanged) {
			t.Fatalf("stored light: err = %v, want ErrChanged", err)
		}
		if !reflect.DeepEqual(before, snapshot(t, dir)) {
			t.Fatal("the folder changed")
		}
	})

	t.Run("versions of absent and empty sections", func(t *testing.T) {
		empty := &layout.File{Profile: 1}
		if LightVersion(scRel, empty) != LightVersion(scRel, &layout.File{Profile: 3, Buttons: []layout.FileButton{{Page: 1}}}) {
			t.Error("the lighting version depends on the rest of the file")
		}
		if ButtonsVersion(scRel, empty) != ButtonsVersion(scRel, &layout.File{Profile: 2, Buttons: []layout.FileButton{}}) {
			t.Error("no buttons and an empty button list have different versions")
		}
		if ButtonsVersion(scRel, empty) != ButtonsVersion(scRel, &layout.File{Profile: 1, Light: blue}) {
			t.Error("the buttons version depends on the lighting")
		}
		if LightVersion(scRel, empty) == LightVersion(scRel, &layout.File{Light: &layout.FileLight{}}) {
			t.Error("no [light] and an empty [light] have the same version")
		}
	})
}

func TestSaveProfileLightError(t *testing.T) {
	dir := handFolder(t)
	f := fileOf(t, dir, scRel)
	before := snapshot(t, dir)
	wave := &layout.FileLight{Layers: []map[string]any{
		{"effect": "wave", "colors": []string{"#FF0000"}},
		{"effect": "state", "name": "gear", "toggle": "N", "keys": []string{"N"}, "color": "#30E070"},
	}}
	res, err := SaveProfile(dir, 1, map[string]string{"light": LightVersion(scRel, f)}, Edit{Light: lightPtr(wave)})
	var le *LightError
	if !errors.As(err, &le) || le.Layer != 1 || le.Setting != "colors" {
		t.Fatalf("err = %#v, want a LightError for layer 1, setting colors", err)
	}
	if want := "light.layer 1: wave: wave: colors: needs at least two colors"; err.Error() != want {
		t.Errorf("err = %q, want %q", err, want)
	}
	if res.Written {
		t.Error("Written = true")
	}
	if !reflect.DeepEqual(before, snapshot(t, dir)) {
		t.Fatal("the folder changed")
	}

	off := &layout.FileLight{Layers: []map[string]any{{"effect": "static", "color": "#FF0000", "enabled": false}}}
	dir = folder(t, perGame(map[string]string{"kb7-sc.toml": noState}))
	f = fileOf(t, dir, scRel)
	_, err = SaveProfile(dir, 1, map[string]string{"light": LightVersion(scRel, f)}, Edit{Light: lightPtr(off)})
	if !errors.As(err, &le) || le.Layer != 0 || le.Setting != "" {
		t.Fatalf("err = %#v, want a LightError for the lighting as a whole", err)
	}
	if want := "light: every lighting layer is off; turn one on or remove the lighting"; err.Error() != want {
		t.Errorf("err = %q, want %q", err, want)
	}

	bright := int64(120)
	bad := &layout.FileStored{Brightness: &bright}
	_, err = SaveProfile(dir, 1, map[string]string{"light": LightVersion(scRel, f)}, Edit{StoredLight: &bad})
	if !errors.As(err, &le) || le.Layer != 0 {
		t.Fatalf("err = %#v, want a LightError for the lighting as a whole", err)
	}
	if want := "stored_light: brightness must be 0 to 100, got 120"; err.Error() != want {
		t.Errorf("err = %q, want %q", err, want)
	}
}

func TestSaveProfileRemovesLight(t *testing.T) {
	dir := folder(t, perGame(map[string]string{"kb7-sc.toml": noState}))
	f := fileOf(t, dir, scRel)
	var none *layout.FileLight
	res, err := SaveProfile(dir, 1, map[string]string{"light": LightVersion(scRel, f)}, Edit{Light: &none})
	if err != nil {
		t.Fatal(err)
	}
	saved := fileOf(t, dir, scRel)
	if saved.Light != nil {
		t.Errorf("[light] kept: %+v", saved.Light)
	}
	if !reflect.DeepEqual(saved.Buttons, f.Buttons) || !reflect.DeepEqual(saved.StoredLight, f.StoredLight) {
		t.Errorf("buttons or stored light changed:\n%+v\n%+v", f, saved)
	}
	if res.Change != Reload {
		t.Errorf("Change = %v, want reload", res.Change)
	}
}

const handLight = `profile = 2
[light]
fps = 20

[[light.layer]]
effect = "wave"
colors = ["#FF0000", "#0000FF"]
speed = 1.0
length = 20

[[light.layer]]
effect = "fixed"
keys = ["wrist"]
color = "#FFFFFF"

[[light.layer]]
effect = "breathing"
enabled = false
period = "4s"
low = 0.25

[[button]]
page = 1
position = 0
action = ["A"]
`

func TestSaveProfileUnchangedLight(t *testing.T) {
	dir := folder(t, perGame(map[string]string{"kb7-light.toml": handLight}))
	before := mustLoad(t, dir)
	const lightRel = "devices/kb7/profiles/kb7-light.toml"
	f := fileOf(t, dir, lightRel)
	decoded := f.Light
	res, err := SaveProfile(dir, 2, map[string]string{"light": LightVersion(lightRel, f)}, Edit{Light: &decoded})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != NoChange {
		t.Errorf("Change = %v, want none", res.Change)
	}
	saved := fileOf(t, dir, "devices/kb7/profiles/kb7-light.toml")
	if !reflect.DeepEqual(saved.Light, f.Light) {
		t.Errorf("[light] changed:\nbefore %#v\nafter  %#v", f.Light, saved.Light)
	}
	if _, ok := saved.Light.Layers[0]["length"].(int64); !ok {
		t.Errorf("length = %#v, want an integer", saved.Light.Layers[0]["length"])
	}
	if _, ok := saved.Light.Layers[0]["speed"].(float64); !ok {
		t.Errorf("speed = %#v, want a float", saved.Light.Layers[0]["speed"])
	}
	if res.Version != LightVersion(lightRel, f) {
		t.Errorf("Version = %q, want the unchanged lighting version %q", res.Version, LightVersion(lightRel, f))
	}
	after := mustLoad(t, dir)
	if !reflect.DeepEqual(before.Profiles, after.Profiles) {
		t.Errorf("Load differs:\nbefore %+v\nafter  %+v", before.Profiles, after.Profiles)
	}
}

func TestSaveLeavesTheDefaultsFolderAlone(t *testing.T) {
	dir := handFolder(t)
	info := defaults.Info{Taken: time.Now(), Version: "1.2.3", Kind: defaults.KindFactory}
	if err := defaults.Save(dir, defaults.Factory(), info); err != nil {
		t.Fatal(err)
	}
	if err := defaults.SetRest(dir, defaults.RestDefaults); err != nil {
		t.Fatal(err)
	}
	inDefaults := func() map[string]string {
		m := map[string]string{}
		for rel, data := range snapshot(t, dir) {
			if strings.HasPrefix(rel, "devices/kb7/defaults/") {
				m[rel] = data
			}
		}
		return m
	}
	before := inDefaults()
	if len(before) != 18 {
		t.Fatalf("%d files in devices/kb7/defaults/, want the sixteen tables, defaults.toml and rest: %v", len(before), keys(before))
	}

	buttons, base := buttonsOf(t, dir, scRel)
	buttons[1].Title = "Afterburner"
	res, err := SaveButtons(dir, 1, base, buttons)
	if err != nil {
		t.Fatalf("SaveButtons with a defaults folder: %v", err)
	}
	if res.Change != Apply {
		t.Errorf("Change = %v, want apply", res.Change)
	}
	if rel, _, err := LayoutFile(dir, 0); err != nil || rel != deskRel {
		t.Errorf("LayoutFile(0) = %q, %v", rel, err)
	}
	if got := mustLoad(t, dir).Profiles[1].Buttons[1].Title; got != "Afterburner" {
		t.Errorf("title after the save = %q", got)
	}
	if after := inDefaults(); !reflect.DeepEqual(before, after) {
		t.Errorf("devices/kb7/defaults/ changed with a save:\nbefore %v\nafter  %v", keys(before), keys(after))
	}
	if _, _, err := defaults.Load(dir); err != nil {
		t.Errorf("the defaults no longer loads: %v", err)
	}
	if rest, err := defaults.AtRest(dir); err != nil || !rest {
		t.Errorf("AtRest = %v, %v after a save", rest, err)
	}
}

func TestReadLayoutsPassesOverTheSettings(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"settings.toml", "kb7-sc.toml"} {
		mustWrite(t, filepath.Join(dir, name), []byte("default = \"profiles/sc.toml\"\n"))
	}
	got, err := readLayouts(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].rel != "kb7-sc.toml" {
		t.Errorf("layouts %+v, want kb7-sc.toml alone", got)
	}
}
