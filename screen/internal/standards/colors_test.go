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
@media (max-width: 900px) { .a { width: max(420px, 45px); } }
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
	if got := unpaired(themesOf(css)[0].vars, css, css); len(got) != 1 || got["--new"] != 3 {
		t.Errorf("got %v", got)
	}
}

func TestLooseColorsInScripts(t *testing.T) {
	f := source(t, scriptDir+"/a.js", "var a = \"#00AAFF\"; // \"#fff\"\nvar b = \"rgb(\" + r + \")\", c = \"#bp-font\", d = /^#[0-9a-f]{6}$/;\n")
	expect(t, worse(nil, looseInScript(f)), scriptDir+"/a.js:1: a.js has a color of its own 2 times (rule 12).")
}

func scriptColors(t *testing.T, script string) []string {
	t.Helper()
	return worse(nil, looseInScript(source(t, scriptDir+"/a.js", script)))
}

func TestColorsAScriptSets(t *testing.T) {
	for _, script := range []string{
		`e.style.color = "red";`,
		`e.style.color = bad ? "red" : "";`,
		`e.style.border = "1px solid #ff0000";`,
		`e.style.background = "linear-gradient(#ff0000, #00ff00)";`,
		`e.style.cssText = "top: 0; color: #ff0000";`,
		`e.style.cssText = "top: 0; color: red";`,
		`e.style.setProperty("background-color", "white");`,
		`e.setAttribute("fill", "black");`,
		`svgEl("rect", { x: "1", fill: "black" });`,
		"e.style.color = `${bad ? \"#ff0000\" : c}`;",
	} {
		if got := scriptColors(t, script+"\n"); len(got) != 1 || !strings.HasPrefix(got[0], scriptDir+"/a.js:1: a.js has a color of its own (rule 12).") {
			t.Errorf("%s: %q", script, got)
		}
	}
	for _, script := range []string{
		`document.querySelector("#add");`,
		`e.closest("#bad .row");`,
		`var a = "#bad-text", b = "url(#fade)", c = "Pick a red lamp";`,
		`e.setAttribute("fill", "none"); e.style.color = "var(--text)"; e.style.background = "transparent";`,
		`e.style.color = c; var name = "red";`,
		`if (e.style.color === "red") { f(); }`,
	} {
		if got := scriptColors(t, script+"\n"); len(got) != 0 {
			t.Errorf("%s: %q", script, got)
		}
	}
}

func TestWidthsAScriptSets(t *testing.T) {
	for _, script := range []string{
		`e.style.width = "300px";`, `e.style.setProperty("width", "300px");`, `e.style.cssText = "top: 0; width: 300px;";`,
		`e.style.gridTemplateColumns = "1fr 300px";`,
	} {
		if got := scriptColors(t, script+"\n"); len(got) != 1 || !strings.HasPrefix(got[0], scriptDir+"/a.js:1: a.js sets a fixed width in px (rule 12).") {
			t.Errorf("%s: %q", script, got)
		}
	}
	for _, script := range []string{`e.style.width = "44px";`, `e.style.width = n + "%";`, `e.style.maxWidth = "300px";`, `e.style.width = w + "px";`} {
		if got := scriptColors(t, script+"\n"); len(got) != 0 {
			t.Errorf("%s: %q", script, got)
		}
	}
}

func TestStylesInAFolderOfTheWindow(t *testing.T) {
	app := source(t, styleFile, ":root { --text: #000; --new: #123456; }\n")
	card := source(t, scriptDir+"/components/card.css", ":root { --own: #777; }\n.zz { color: var(--new); background: red; width: 300px; }\n")
	script := source(t, scriptDir+"/components/card.js", "var a = \"#ff0000\";\n")
	got := strings.Join(worse(nil, checkColors(&tree{files: []*file{app, card, script}})), "\n")
	for _, want := range []string{
		"components/card.css:1: :root has a color of its own", "components/card.css:2: .zz has a color of its own", "components/card.css:2: .zz has a fixed width in px",
		"components/card.css:2: --new colors text and its contrast is not measured", "components/card.js:1: components/card.js has a color of its own",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

func TestWidthsThatFollowTheWindow(t *testing.T) {
	expect(t, styleFindings(t, `.a { width: calc(100% - 48px); }
.b { width: min(100%, 420px); }
.c { width: min(420px, calc(100vw - 48px)); }
.d { grid-template-columns: calc(50% - 60px) minmax(120px, 220px); }
.e { grid-template: 60px 1fr / auto 1fr; }
`))
	expect(t, styleFindings(t, `.a { inline-size: 300px; }
.b { grid-auto-columns: 300px; }
.c { grid-template-columns: minmax(300px, 300px) 1fr; }
.d { grid-template-columns: calc(50% - 60px) 64px; }
.e { width: calc(300px + 2px); }
.f { grid-template: 1fr / 300px 1fr; }
`),
		"internal/gui/web/app.css:1: .a has a fixed width in px (rule 12).",
		"internal/gui/web/app.css:2: .b has a fixed width in px (rule 12).",
		"internal/gui/web/app.css:3: .c has a fixed width in px (rule 12).",
		"internal/gui/web/app.css:4: .d has a fixed width in px (rule 12).",
		"internal/gui/web/app.css:5: .e has a fixed width in px (rule 12).",
		"internal/gui/web/app.css:6: .f has a fixed width in px (rule 12).")
}

func TestAMixedTextColorIsNotMeasured(t *testing.T) {
	app := source(t, styleFile, ":root { --text: #000; }\n.a { background: color-mix(in srgb, var(--text) 25%, transparent); }\n.zz { color: color-mix(in srgb, var(--text) 25%, transparent); }\n")
	got := strings.Join(worse(nil, checkColors(&tree{files: []*file{app}})), "\n")
	if !strings.Contains(got, "app.css:3: the mix in .zz colors text and its contrast is not measured") || strings.Contains(got, "mix in .a") {
		t.Errorf("got\n%s", got)
	}
}
