// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func iconPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func putFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

const helloWithIcons = `{"hello":{"protocol":1,
	"values":[{"id":"gear","name":"Gear"},{"id":"speed","name":"Speed"}],
	"actions":[{"id":"gear","name":"Gear"},{"id":"eject","name":"Eject"},{"id":"broken","name":"Broken"},{"id":"wide","name":"Wide"},{"id":"heavy","name":"Heavy"}],
	"signals":[{"id":"gear","name":"Gear"}]}}`

func iconPlug(t *testing.T) (*Manager, *plug, *logs) {
	t.Helper()
	m, p, lg := helloPlug(t)
	for name, data := range map[string][]byte{
		"symbols/gear.png":    iconPNG(t, 304, 304),
		"symbols/Speed.png":   iconPNG(t, 8, 8),
		"symbols/broken.png":  []byte("not a picture"),
		"symbols/wide.png":    iconPNG(t, maxIconSide+1, 4),
		"symbols/heavy.png":   make([]byte, maxIconSize+1),
		"symbols/a.b.png":     iconPNG(t, 8, 8),
		"symbols/eject.txt":   []byte("no icon"),
		"pictures/gear.png":   iconPNG(t, 16, 8),
		"pictures/speed.png":  iconPNG(t, 16, 8),
		"symbols/eject.png/x": []byte("a folder"),
	} {
		putFile(t, filepath.Join(p.man.Dir, filepath.FromSlash(name)), data)
	}
	handled(t, m, p, helloWithIcons)
	return m, p, lg
}

func TestIconsAreFoundById(t *testing.T) {
	m, _, lg := iconPlug(t)
	in := info(m, "lim")
	if want := []Named{{ID: "gear", Name: "Gear", Symbol: true}, {ID: "speed", Name: "Speed"}}; !reflect.DeepEqual(in.Values, want) {
		t.Errorf("values %+v, want %+v", in.Values, want)
	}
	if want := []Named{
		{ID: "gear", Name: "Gear", Symbol: true, Picture: true}, {ID: "eject", Name: "Eject"},
		{ID: "broken", Name: "Broken", Symbol: true}, {ID: "wide", Name: "Wide", Symbol: true}, {ID: "heavy", Name: "Heavy"},
	}; !reflect.DeepEqual(in.Actions, want) {
		t.Errorf("actions %+v, want %+v", in.Actions, want)
	}
	if want := []Named{{ID: "gear", Name: "Gear", Symbol: true}}; !reflect.DeepEqual(in.Signals, want) {
		t.Errorf("signals %+v, want %+v", in.Signals, want)
	}
	if n := lg.count("symbols/heavy.png is larger than 1 MiB; the icon is left out"); n != 1 || len(problems(lg)) != 1 {
		t.Errorf("logged:\n%s", lg)
	}
}

func TestReadingAnIcon(t *testing.T) {
	m, p, lg := iconPlug(t)
	got, err := m.Icon("lim", "gear", IconSymbol)
	if err != nil || got.Image.Bounds().Dx() != 304 || !bytes.Equal(got.Data, iconPNG(t, 304, 304)) {
		t.Fatalf("the symbol of gear: %v", err)
	}
	if got, err = m.Icon("lim", "gear", IconPicture); err != nil || got.Image.Bounds().Dy() != 8 {
		t.Fatalf("the picture of gear: %v", err)
	}
	for _, tt := range []struct{ plugin, id, kind string }{
		{"lim", "speed", IconSymbol}, {"lim", "speed", IconPicture}, {"lim", "eject", IconSymbol}, {"lim", "heavy", IconSymbol},
		{"lim", "a.b", IconSymbol}, {"lim", "../symbols/gear", IconSymbol}, {"lim", "gear", "fonts"}, {"lim", "gear", ""},
		{"other", "gear", IconSymbol}, {"lim", "", IconSymbol}, {"lim", "gear.png", IconSymbol},
	} {
		if _, err := m.Icon(tt.plugin, tt.id, tt.kind); !errors.Is(err, ErrNoIcon) {
			t.Errorf("%v: %v, want ErrNoIcon", tt, err)
		}
	}
	for id, why := range map[string]string{"broken": "symbols/broken.png cannot be read as a PNG", "wide": "symbols/wide.png is larger than 1024 by 1024 pixels"} {
		for range 3 {
			if _, err := m.Icon("lim", id, IconSymbol); !errors.Is(err, ErrBadIcon) {
				t.Errorf("%s: %v, want ErrBadIcon", id, err)
			}
		}
		if n := lg.count(why); n != 1 {
			t.Errorf("%s: %d lines with %q:\n%s", id, n, why, lg)
		}
	}
	putFile(t, filepath.Join(p.man.Dir, "symbols", "gear.png"), make([]byte, maxIconSize+1))
	if _, err := m.Icon("lim", "gear", IconSymbol); !errors.Is(err, ErrBadIcon) {
		t.Errorf("a file that grew: %v, want ErrBadIcon", err)
	}
}

func TestIconsOutsideTheFolderAreRefused(t *testing.T) {
	outside := t.TempDir()
	putFile(t, filepath.Join(outside, "gear.png"), iconPNG(t, 8, 8))
	refused := func(t *testing.T, m *Manager, p *plug) {
		t.Helper()
		handled(t, m, p, helloWithIcons)
		if a := info(m, "lim").Actions[0]; a.Symbol || a.Picture {
			t.Errorf("an icon outside the folder is offered: %+v", a)
		}
		if _, err := m.Icon("lim", "gear", IconSymbol); err == nil {
			t.Error("an icon outside the folder was read")
		}
	}
	t.Run("a link to a file", func(t *testing.T) {
		m, p, _ := helloPlug(t)
		if err := os.MkdirAll(filepath.Join(p.man.Dir, "symbols"), 0o755); err != nil {
			t.Fatal(err)
		}
		mklink(t, filepath.Join(p.man.Dir, "symbols", "gear.png"), filepath.Join(outside, "gear.png"))
		refused(t, m, p)
	})
	t.Run("a link to a folder", func(t *testing.T) {
		m, p, _ := helloPlug(t)
		mklink(t, filepath.Join(p.man.Dir, "symbols"), outside)
		refused(t, m, p)
	})
	t.Run("a junction", func(t *testing.T) {
		if runtime.GOOS != "windows" {
			t.Skip("junctions are of Windows")
		}
		m, p, _ := helloPlug(t)
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(p.man.Dir, "symbols"), outside).CombinedOutput(); err != nil {
			t.Skipf("cannot create a junction (%v: %s); skipping", err, out)
		}
		refused(t, m, p)
	})
	t.Run("a link that comes after the hello", func(t *testing.T) {
		m, p, _ := iconPlug(t)
		if err := os.RemoveAll(filepath.Join(p.man.Dir, "symbols")); err != nil {
			t.Fatal(err)
		}
		mklink(t, filepath.Join(p.man.Dir, "symbols"), outside)
		if _, err := m.Icon("lim", "gear", IconSymbol); err == nil {
			t.Error("an icon outside the folder was read")
		}
	})
}

func TestAPluginWithoutIconsIsNotLogged(t *testing.T) {
	m, p, lg := helloPlug(t)
	handled(t, m, p, helloWithIcons)
	if got := problems(lg); len(got) != 0 {
		t.Errorf("logged %q", got)
	}
}
