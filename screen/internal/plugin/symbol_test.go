// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func gearButton() layout.Button {
	b := button("Gear {value}")
	b.Shows.Plugin, b.Shows.Value = "lim", "gear"
	b.Symbol = filepath.Join("media", "symbols", "lim-gear.png")
	return b
}

func TestValueOnAPicture(t *testing.T) {
	m, p, _ := helloPlug(t)
	putFile(t, filepath.Join(p.man.Dir, "all.png"), iconPNG(t, 12, 12))
	handled(t, m, p, helloWithIcons)
	b := gearButton()
	b.Symbol, b.Picture, b.PictureText = "", "mine.png", true
	b.Crop.Zoom = 2
	check := func(title string) {
		t.Helper()
		got := m.Fill(b)
		if got.Title != title || got.Picture != b.Picture || !got.PictureText || got.Crop != b.Crop {
			t.Errorf("want %q on my picture, got %+v", title, got)
		}
	}
	check("Gear -")
	handled(t, m, p, `{"value":{"id":"gear","text":"Down"}}`)
	check("Gear Down")
	handled(t, m, p, `{"value":{"id":"gear","picture":"all.png"}}`)
	if got := m.Fill(b); got.Picture != filepath.Join(p.man.Dir, "all.png") || got.PictureText || got.Crop.Zoom != 0 || got.Title != "" {
		t.Errorf("plugin picture: %+v", got)
	}
	m.entries["lim"] = Entry{}
	check(OffText(p.man.Name))
}

func TestSymbolWithAText(t *testing.T) {
	m, p, lg := helloPlug(t)
	down := filepath.Join(p.man.Dir, "symbols", "gear_down.png")
	putFile(t, down, iconPNG(t, 12, 12))
	putFile(t, filepath.Join(p.man.Dir, "all.png"), iconPNG(t, 12, 12))
	handled(t, m, p, helloWithIcons)
	b := gearButton()
	if got := m.Fill(b); got.Symbol != b.Symbol || got.Title != "Gear -" {
		t.Errorf("before a value: %+v", got)
	}
	handled(t, m, p, `{"value": {"id": "gear", "text": "Down", "symbol": "gear_down", "color": "#ff3030"}}`)
	for _, path := range []string{
		b.Symbol, "media/symbols/lim-gear-2.png", "LIM-Speed-12.PNG",
		"symbols/lim-other.png", "lim-" + strings.Repeat("x", 64) + "-2.png",
	} {
		b.Symbol = path
		got := m.Fill(b)
		if got.Symbol != down || got.Title != "Gear Down" || got.Color != (color.NRGBA{R: 255, G: 48, B: 48, A: 255}) {
			t.Errorf("with %q: %+v", path, got)
		}
	}
	for _, path := range []string{"", "media/symbols/mine.png", "media/symbols/other-gear.png", "media/symbols/limit-gear.png", "lim-.png", "lim-x.jpg"} {
		b.Symbol = path
		if got := m.Fill(b); got.Symbol != path || got.Title != "Gear Down" {
			t.Errorf("with %q: %+v", path, got)
		}
	}
	b = gearButton()
	m.entries["lim"] = Entry{}
	if got := m.Fill(b); got.Symbol != b.Symbol || got.Color != b.Color {
		t.Errorf("off: %+v", got)
	}
	m.entries["lim"] = Entry{On: true}
	handled(t, m, p, `{"value":{"id":"gear","symbol":"gear_down"}}`)
	if got := m.Fill(b); got.Title != "Gear Down" {
		t.Errorf("a symbol alone changed the value: %+v", got)
	}
	handled(t, m, p, `{"value":{"id":"gear","text":"Down","symbol":"missing","picture":"all.png"}}`)
	if got := m.Fill(b); got.Picture != filepath.Join(p.man.Dir, "all.png") || got.Symbol != "" || got.Title != "" {
		t.Errorf("picture: %+v", got)
	}
	if lg.count("neither text nor picture") != 1 || len(problems(lg)) != 1 {
		t.Errorf("logged %q", problems(lg))
	}
	handled(t, m, p, `{"value":{"id":"gear","text":"Down","symbol":"gear_down"}}`)
	m.clear(p)
	if got := m.Fill(b); got.Symbol != b.Symbol {
		t.Errorf("after the plugin stopped: %q", got.Symbol)
	}
}

func TestAValueWithoutItsText(t *testing.T) {
	m, p, _ := helloPlug(t)
	down := filepath.Join(p.man.Dir, "symbols", "gear_down.png")
	putFile(t, down, iconPNG(t, 12, 12))
	putFile(t, filepath.Join(p.man.Dir, "all.png"), iconPNG(t, 12, 12))
	handled(t, m, p, helloWithIcons)
	b := gearButton()
	b.HideTitle = true
	b.Shows.Text = "Gear {value}"
	shows := func(when, symbol, picture string) {
		t.Helper()
		if got := m.Fill(b); got.Title != "" || got.Symbol != symbol || got.Picture != picture {
			t.Errorf("%s: %q, %q, %q, want no text, %q, %q", when, got.Title, got.Symbol, got.Picture, symbol, picture)
		}
		if m.Cuts(b) {
			t.Errorf("%s: something doesn't fit", when)
		}
	}
	shows("before a value", b.Symbol, "")
	handled(t, m, p, `{"value":{"id":"gear","text":"`+strings.Repeat("Down ", 12)+`","symbol":"gear_down"}}`)
	shows("with an icon", down, "")
	handled(t, m, p, `{"value":{"id":"gear","text":"Up"}}`)
	shows("without an icon", b.Symbol, "")
	handled(t, m, p, `{"value":{"id":"gear","picture":"all.png"}}`)
	shows("with a picture", "", filepath.Join(p.man.Dir, "all.png"))
	m.entries["lim"] = Entry{}
	shows("off", b.Symbol, "")
	b.Shows.Plugin = "gone"
	shows("not found", b.Symbol, "")
}

func TestIconWhileTheStateIsNotKnown(t *testing.T) {
	m, p, _ := helloPlug(t)
	putFile(t, filepath.Join(p.man.Dir, "symbols", "gear_down.png"), iconPNG(t, 12, 12))
	putFile(t, filepath.Join(p.man.Dir, "all.png"), iconPNG(t, 12, 12))
	handled(t, m, p, helloWithIcons)
	b := gearButton()
	dims := func(when string, want bool) {
		t.Helper()
		for _, text := range []string{"Gear {value}", "{value}", ""} {
			b.Shows.Text = text
			if got := m.Fill(b); got.Dim != want {
				t.Errorf("%s, with the text %q: dimmed %v", when, text, got.Dim)
			}
		}
	}
	dims("before a value", true)
	handled(t, m, p, `{"value":{"id":"gear","text":"Down","symbol":"gear_down"}}`)
	dims("a text and a symbol", false)
	handled(t, m, p, `{"value":{"id":"gear","text":""}}`)
	dims("an empty text", true)
	handled(t, m, p, `{"value":{"id":"gear","text":"","symbol":"gear_down"}}`)
	dims("only a symbol", false)
	handled(t, m, p, `{"value":{"id":"gear","text":" ","color":"#ff3030","number":1}}`)
	dims("a color and a number without a text", true)
	b.Symbol = "media/symbols/lim-gear-2.png"
	dims("a second copy of the icon", true)
	for _, own := range []string{"", "media/symbols/mine.png", "media/symbols/other-gear.png"} {
		b.Symbol = own
		dims("with the icon "+own, false)
	}
	b = gearButton()
	handled(t, m, p, `{"value":{"id":"gear","text":"Down"}}`)
	dims("a text", false)
	handled(t, m, p, `{"value":{"id":"gear","picture":"all.png"}}`)
	dims("a picture", false)
	handled(t, m, p, `{"value":{"id":"gear","text":"Down"}}`)
	m.entries["lim"] = Entry{}
	dims("off", true)
	m.entries["lim"] = Entry{On: true}
	m.clear(p)
	dims("stopped", true)
	b.Shows.Plugin, b.Symbol = "gone", "media/symbols/gone-gear.png"
	dims("not found", true)
	b.Shows.Text = ""
	if plain := (layout.Button{Symbol: b.Symbol}); m.Fill(plain).Dim {
		t.Error("a button without a value is dimmed")
	}
}

func TestOnlyTheSymbolChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, p, _ := helloPlug(t)
		for _, id := range []string{"down", "up"} {
			putFile(t, filepath.Join(p.man.Dir, "symbols", id+".png"), iconPNG(t, 8, 8))
		}
		handled(t, m, p, helloWithIcons)
		notices := 0
		m.o.OnValues = func() { notices++ }
		b := gearButton()
		for _, step := range []struct {
			id   string
			want int
		}{{"down", 1}, {"down", 1}, {"up", 2}, {"", 3}, {"", 3}} {
			field, path := "", b.Symbol
			if step.id != "" {
				field = `,"symbol":"` + step.id + `"`
				path = filepath.Join(p.man.Dir, "symbols", step.id+".png")
			}
			handled(t, m, p, `{"value":{"id":"gear","text":"OK"`+field+`}}`)
			time.Sleep(time.Second)
			if got := m.Fill(b); got.Symbol != path || got.Color != b.Color || notices != step.want {
				t.Errorf("%q: %q, color %v, %d notices, want %q, %v, %d", step.id, got.Symbol, got.Color, notices, path, b.Color, step.want)
			}
			if got := liveValue(t, m, "gear"); got != `{"text":"OK"`+field+`}` {
				t.Errorf("window after %q: %s", step.id, got)
			}
		}
	})
}

func TestUnreadableValueSymbols(t *testing.T) {
	m, p, lg := iconPlug(t)
	b := gearButton()
	putFile(t, filepath.Join(p.man.Dir, "gear.png"), iconPNG(t, 8, 8))
	handled(t, m, p, `{"value":{"id":"gear","text":"Down","symbol":"gear"}}`)
	for _, id := range []string{"gone", "broken", "wide", "heavy", "eject", "../gear", "a.b"} {
		for range 2 {
			handled(t, m, p, fmt.Sprintf(`{"value":{"id":"gear","text":"Down","symbol":%q}}`, id))
			if got := m.Fill(b); got.Symbol != b.Symbol || got.Title != "Gear Down" {
				t.Errorf("with %q: %+v", id, got)
			}
		}
		if n := lg.count(id + ".png"); n != 1 {
			t.Errorf("%q: %d log lines, want one", id, n)
		}
	}
	if lg.count("is not a field") != 0 || lg.count("cannot be read as a PNG") != 1 || lg.count("invalid id") != 2 {
		t.Errorf("logged %q", problems(lg))
	}
}

func TestASymbolThatCanBeReadLater(t *testing.T) {
	const down = `{"value":{"id":"gear","text":"Down","symbol":"gear_down"}}`
	for name, c := range map[string]struct {
		before, between func(file string)
		is              bool
	}{
		"a file that was away": {
			func(file string) { os.Remove(file) },
			func(file string) { putFile(t, file, iconPNG(t, 12, 12)) }, true,
		},
		"a file that was no icon": {
			func(file string) { putFile(t, file, []byte("not a picture")) },
			func(file string) { putFile(t, file, iconPNG(t, 12, 12)) }, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, p, lg := helloPlug(t)
			file := filepath.Join(p.man.Dir, "symbols", "gear_down.png")
			putFile(t, file, iconPNG(t, 12, 12))
			handled(t, m, p, helloWithIcons)
			c.before(file)
			b := gearButton()
			for range 3 {
				handled(t, m, p, down)
				if got := m.Fill(b); got.Symbol != b.Symbol || got.Title != "Gear Down" {
					t.Errorf("before: %+v", got)
				}
			}
			c.between(file)
			handled(t, m, p, down)
			if got := m.Fill(b); (got.Symbol == file) != c.is {
				t.Errorf("afterward: %q", got.Symbol)
			}
			if n := lg.count("gear_down.png"); n != 1 {
				t.Errorf("%d log lines, want one: %q", n, problems(lg))
			}
		})
	}
}

func TestSymbolsOfAFolderThatCanBeReadLater(t *testing.T) {
	m, p, _ := helloPlug(t)
	dir := p.man.Dir
	p.man.Dir = filepath.Join(dir, "later")
	handled(t, m, p, helloWithIcons)
	file := filepath.Join(p.man.Dir, "symbols", "gear_down.png")
	putFile(t, file, iconPNG(t, 12, 12))
	handled(t, m, p, `{"value":{"id":"gear","text":"Down","symbol":"gear_down"}}`)
	if got := m.Fill(gearButton()); got.Symbol != file {
		t.Errorf("%q", got.Symbol)
	}
}

func TestAnotherPictureIsAnotherValue(t *testing.T) {
	m, p, _ := helloPlug(t)
	handled(t, m, p, helloWithIcons)
	seen := map[string]string{}
	for _, name := range []string{"a.png", "b.png"} {
		putFile(t, filepath.Join(p.man.Dir, name), iconPNG(t, 12, 12))
		handled(t, m, p, `{"value":{"id":"gear","picture":"`+name+`"}}`)
		is := liveValue(t, m, "gear")
		if other := seen[is]; other != "" || !strings.Contains(is, `"picture":true`) {
			t.Errorf("%s is %s, as %q", name, is, other)
		}
		seen[is] = name
	}
}
