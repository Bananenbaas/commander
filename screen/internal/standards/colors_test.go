// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContrast(t *testing.T) {
	vars := map[string]string{
		"--white": "#fff", "--blue": "#00aaff", "--same": "var(--blue)", "--glow": "rgba(0, 170, 255, 0.2)", "--step": "14%",
	}
	for _, c := range []struct {
		text  string
		under []string
		want  float64
	}{
		{"#000000", []string{"#ffffff"}, 21},
		{"var(--white)", []string{"var(--white)"}, 1},
		{"var(--same)", []string{"var(--white)"}, 2.56},
		{"#777777", []string{"#ffffff"}, 4.48},
		{"#000", []string{"#fff", "rgba(0, 0, 0, 0.5)"}, 5.28},
		{"#000", []string{"var(--white)", "var(--glow)"}, 17.24},
		{"#000", []string{"color-mix(in srgb, #fff 88%, #000)"}, 15.97},
		{"#fff", []string{"color-mix(in srgb, #000, #fff var(--step))"}, 15.58},
		{"rgb(119, 119, 119)", []string{"var(--missing, #ffffff)"}, 4.48},
	} {
		got, err := contrast(vars, c.text, c.under)
		if err != nil || math.Abs(got-c.want) > 0.02 {
			t.Errorf("%s on %v is %.2f (%v), want %.2f", c.text, c.under, got, err, c.want)
		}
	}
	for _, bad := range []string{"var(--none)", "#12", "teapot", "color-mix(in hsl, #fff, #000)"} {
		if _, err := contrast(vars, bad, []string{"#fff"}); err == nil {
			t.Errorf("%s was read as a color", bad)
		}
	}
}

func appStyles(t *testing.T) *file {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "gui", "web", "app.css"))
	if err != nil {
		t.Fatal(err)
	}
	return source(t, styleFile, string(b))
}

func TestAUsersThemeIsHeldToTheSameContrast(t *testing.T) {
	dark := themesOf(parseCSS(appStyles(t).code))[0]
	if got := worse(nil, contrastFindings(dark.name, dark.vars)); len(got) != 0 {
		t.Errorf("the dark theme:\n%s", strings.Join(got, "\n"))
	}
	own := dark.with(map[string]string{"--text-muted": "#444444"})
	got := strings.Join(worse(nil, contrastFindings("Dusk", own)), "\n")
	if !strings.Contains(got, "app.css: --text-muted on --bg-raised is 1.8") || !strings.Contains(got, "in the theme Dusk") || strings.Contains(got, "--text on") {
		t.Errorf("a dim theme:\n%s", got)
	}
}

func TestTheLightThemeIsReadFromTheStyles(t *testing.T) {
	themes := themesOf(parseCSS(`:root { --a: #000; --b: #111; }
@media (prefers-color-scheme: light) { :root:not([data-theme]) { --a: #222; } }
:root[data-theme="light"] { --a: #fff; }
:root[data-theme="light"] .x { --b: #333; }
`))
	if same := themesOf(parseCSS(`:root { --a: #000; }
@media (prefers-color-scheme: light) { :root:not([data-theme]) { --a: #fff; } }
:root[data-theme="light"] { --a: #fff; }
`)); len(same) != 2 {
		t.Errorf("one light theme is read twice: %v", same)
	}
	if len(themes) != 3 || themes[0].vars["--a"] != "#000" || themes[1].vars["--a"] != "#fff" || themes[1].vars["--b"] != "#111" || themes[2].vars["--a"] != "#222" {
		t.Errorf("got %v", themes)
	}
}

func styleFindings(t *testing.T, css string) []string {
	t.Helper()
	return worse(nil, looseStyles(source(t, styleFile, css)))
}

func TestLooseColors(t *testing.T) {
	expect(t, styleFindings(t, `:root { --a: #123456; --shade: rgba(0, 0, 0, 0.2); }
:root[data-theme="light"] { --a: white; }
#add { color: var(--a); border: 1px solid currentColor; background: transparent url("red.png"); }
.red { animation: red 1s; content: "#fff"; }
@media (forced-colors: active) { .a { color: ButtonText; } }
/* .b { color: #fff; } */
`))
	expect(t, styleFindings(t, ".a, .b {\n  color: #fff;\n}\n.c { border: 1px solid white; --x: rgb(1, 2, 3); }\n"),
		"internal/gui/web/app.css:2: .a, .b has a color of its own (rule 12).",
		"internal/gui/web/app.css:4: .c has a color of its own 2 times (rule 12). Use a variable of :root.")
}

func TestFixedWidths(t *testing.T) {
	expect(t, styleFindings(t, `.a { width: 44px; min-width: 300px; max-width: 400px; width: 100%; }
.b { grid-template-columns: 22px minmax(120px, 1fr) repeat(auto-fit, minmax(340px, 1fr)); }
`))
	expect(t, styleFindings(t, `.a { width: 45px; }
@media (max-width: 900px) { .a { width: min(420px, 100%); } }
.b { grid-template-columns: minmax(0, 1fr) 64px; }
.c { grid-template-columns: repeat(6, 88px); }
`),
		"internal/gui/web/app.css:1: .a has a fixed width in px 2 times (rule 12).",
		"internal/gui/web/app.css:3: .b has a fixed width in px (rule 12).",
		"internal/gui/web/app.css:4: .c has a fixed width in px (rule 12).")
}

func TestATextColorWithoutAPair(t *testing.T) {
	css := parseCSS(`:root { --text: #000; --new: #123; --size: 3px; }
.a { color: var(--text); }
.b { --ink: var(--new); padding: var(--size); }
.b:hover { color: var(--ink); }
`)
	if got := unpaired(css); len(got) != 1 || got["--new"] != 3 {
		t.Errorf("got %v", got)
	}
}

func TestLooseColorsInScripts(t *testing.T) {
	f := source(t, scriptDir+"/a.js", "var a = \"#00AAFF\"; // \"#fff\"\nvar b = \"rgb(\" + r + \")\", c = \"#bp-font\", d = /^#[0-9a-f]{6}$/;\n")
	expect(t, worse(nil, looseInScript(f)), scriptDir+"/a.js:1: a.js has a color of its own 2 times (rule 12).")
}
