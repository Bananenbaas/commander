// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func TestResourceServesIndex(t *testing.T) {
	for _, p := range []string{"/", "/index.html", "/?x=1", "/index.html#top"} {
		status, ctype, body := Resource(AppOrigin + p)
		if status != 200 || ctype != "text/html; charset=utf-8" {
			t.Errorf("%s: got %d %q, want 200 text/html", p, status, ctype)
		}
		if !strings.Contains(string(body), "Commander") {
			t.Errorf("%s: body does not look like the index page", p)
		}
	}
}

// withFiles swaps the served files for the test.
func withFiles(t *testing.T, fs fstest.MapFS) {
	t.Helper()
	old := files
	files = fs
	t.Cleanup(func() { files = old })
}

func TestResourceTypes(t *testing.T) {
	withFiles(t, fstest.MapFS{
		"index.html":      {Data: []byte("<!doctype html>")},
		"app.css":         {Data: []byte("a{}")},
		"app.js":          {Data: []byte("1")},
		"img/helmet.png":  {Data: []byte("png")},
		"fonts/inter.ttf": {Data: []byte("ttf")},
		"LICENSE.txt":     {Data: []byte("text")},
		"favicon.ico":     {Data: []byte("ico")},
	})
	cases := map[string]string{
		"/app.css":         "text/css; charset=utf-8",
		"/app.js":          "text/javascript; charset=utf-8",
		"/img/helmet.png":  "image/png",
		"/fonts/inter.ttf": "font/ttf",
		"/LICENSE.txt":     "text/plain; charset=utf-8",
		"/favicon.ico":     "image/x-icon",
	}
	for p, want := range cases {
		status, ctype, body := Resource(AppOrigin + p)
		if status != 200 || ctype != want || len(body) == 0 {
			t.Errorf("%s: got %d %q (%d bytes), want 200 %q", p, status, ctype, len(body), want)
		}
	}
}

func TestResourceRefusesOtherOrigins(t *testing.T) {
	for _, u := range []string{
		"https://example.org/x",
		"http://commander.invalid/",
		"https://commander.invalid.evil/",
		"file:///C:/x",
		"https://commander.invalid:443/",
		"https://user@commander.invalid/",
		"https://COMMANDER.invalid/",
		"",
		"::",
		"commander.invalid/index.html",
	} {
		if status, _, _ := Resource(u); status != 403 {
			t.Errorf("%q: got %d, want 403", u, status)
		}
	}
}

func TestResourceUnknownPath(t *testing.T) {
	withFiles(t, fstest.MapFS{
		"index.html":  {Data: []byte("<!doctype html>")},
		"img/a.png":   {Data: []byte("png")},
		"tool.exe":    {Data: []byte("MZ")},
		"noextension": {Data: []byte("x")},
	})
	for _, p := range []string{"/nope.html", "/img", "/img/", "/tool.exe", "/noextension", "/img/b.png"} {
		if status, _, _ := Resource(AppOrigin + p); status != 404 {
			t.Errorf("%s: got %d, want 404", p, status)
		}
	}
}

func TestResourceNoTraversal(t *testing.T) {
	for _, p := range []string{
		"/../go.mod",
		"/%2e%2e/go.mod",
		"/%2E%2E/gui.go",
		"/web/../../go.mod",
		"/..%2fgo.mod",
		"/..%5cgo.mod",
		"/%5c..%5cgo.mod",
		"/./index.html/..",
		"/gui.go",
		"/web/index.html",
	} {
		if status, _, _ := Resource(AppOrigin + p); status != 404 {
			t.Errorf("%s: got %d, want 404", p, status)
		}
	}
}

func TestResponseHeaders(t *testing.T) {
	h := responseHeaders("text/css; charset=utf-8")
	for _, want := range []string{
		"Content-Type: text/css; charset=utf-8",
		"Cache-Control: no-store",
		"X-Content-Type-Options: nosniff",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("headers %q lack %q", h, want)
		}
	}
	if strings.HasSuffix(h, "\r\n") || strings.Contains(h, "\n\n") {
		t.Errorf("headers %q have a stray line break", h)
	}
}

// pageFiles are the files the window's pages are made of.
var pageFiles = []string{
	"index.html",
	"app.css",
	"app.js",
	"keys.js",
	"buttons.js",
	"lightadv.js",
	"lighting.js",
	"games.js",
	"profile.js",
	"defaults.js",
	"BarlowCondensed-SemiBold.ttf",
	"OFL.txt",
	"helmet-256.png",
}

// textPages are the pages written by hand, checked for their content.
var textPages = []string{"index.html", "app.css", "app.js", "keys.js", "buttons.js", "lightadv.js", "lighting.js", "games.js", "profile.js", "defaults.js"}

func page(t *testing.T, name string) string {
	t.Helper()
	status, _, body := Resource(AppOrigin + "/" + name)
	if status != 200 {
		t.Fatalf("%s: got %d, want 200", name, status)
	}
	return string(body)
}

func TestPagesExist(t *testing.T) {
	for _, name := range pageFiles {
		status, _, body := Resource(AppOrigin + "/" + name)
		if status != 200 || len(body) == 0 {
			t.Errorf("%s: got %d (%d bytes), want 200 with a body", name, status, len(body))
		}
	}
}

func TestPagesLoadNothingExternal(t *testing.T) {
	url := regexp.MustCompile(`https?://[^\s"'<>)]*`)
	for _, name := range textPages {
		for _, u := range url.FindAllString(page(t, name), -1) {
			if strings.HasPrefix(u, AppOrigin) {
				continue
			}
			t.Errorf("%s: refers to %q", name, u)
		}
	}
}

const wantCSP = "default-src 'none'; img-src 'self' data:; style-src 'self'; script-src 'self'; font-src 'self'; connect-src 'none'; base-uri 'none'; form-action 'none'"

func TestPagesHaveCSP(t *testing.T) {
	html := page(t, "index.html")
	if !strings.Contains(html, `http-equiv="Content-Security-Policy" content="`+wantCSP+`"`) {
		t.Errorf("index.html lacks the content security policy %q", wantCSP)
	}
	if strings.Contains(html, "<style") || strings.Contains(html, " style=") {
		t.Errorf("index.html has inline style")
	}
	if regexp.MustCompile(`<script(\s[^>]*)?>[^<]`).MatchString(html) {
		t.Errorf("index.html has an inline script")
	}
	if regexp.MustCompile(`\son[a-z]+=`).MatchString(html) {
		t.Errorf("index.html has an inline event handler")
	}
	for _, want := range []string{`<link rel="stylesheet" href="app.css">`, `<script src="keys.js" defer>`, `<script src="buttons.js" defer>`, `<script src="lightadv.js" defer>`, `<script src="lighting.js" defer>`, `<script src="games.js" defer>`, `<script src="profile.js" defer>`, `<script src="defaults.js" defer>`, `<script src="app.js" defer>`} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html lacks %s", want)
		}
	}
	// app.js makes the tabs as it loads, so every other script comes first.
	if strings.Index(html, `src="defaults.js"`) > strings.Index(html, `src="app.js"`) {
		t.Errorf("index.html loads defaults.js after app.js")
	}
	// lighting.js uses the advanced view as it loads.
	if strings.Index(html, `src="lightadv.js"`) > strings.Index(html, `src="lighting.js"`) {
		t.Errorf("index.html loads lightadv.js after lighting.js")
	}
}

func TestNoDashesInPages(t *testing.T) {
	for _, name := range textPages {
		text := page(t, name)
		if strings.ContainsRune(text, '\u2014') {
			t.Errorf("%s contains an em dash", name)
		}
		if strings.ContainsRune(text, '\u2013') {
			t.Errorf("%s contains an en dash", name)
		}
	}
}

func TestDefaultsPageCalls(t *testing.T) {
	js := page(t, "defaults.js")
	for _, want := range []string{`"defaults"`, `"restoreDefaults"`, `"putProfilesBack"`, `"saveDefaultsAgain"`, "window.CommanderDefaults"} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %s", want)
		}
	}
	// Keeping the keyboard as it is belongs to the notice, not to the tab.
	if strings.Contains(js, `"keepAsIs"`) {
		t.Errorf("defaults.js calls keepAsIs")
	}

	app := page(t, "app.js")
	for _, want := range []string{
		`"keepAsIs"`,
		`"putProfilesBack"`,
		"window.CommanderDefaults",
		"The KB7 no longer has your Commander profiles.",
		"Other software changed it, or it was reset.",
		"Put Commander profiles back",
		"Keep the keyboard as it is",
		"Saved. It goes on the KB7 when you put your Commander profiles back.",
		`{ id: "defaults", label: "Defaults" }`,
		// The KB7 item of the sidebar while Commander leaves the keyboard alone.
		`"on keyboard defaults"`,
		`"on factory settings"`,
		`"not in use by Commander"`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	// The Defaults tab comes after Profile.
	profile, defaults := strings.Index(app, `id: "profile"`), strings.Index(app, `id: "defaults"`)
	if profile < 0 || defaults < profile {
		t.Errorf(`app.js: id: "defaults" at %d, want it after id: "profile" at %d`, defaults, profile)
	}
}

// TestNoticeSaysWhyItIsUp keeps the two reasons of the notice of a changed
// keyboard: the second sentence follows the state's changedBy, and is left
// out when Commander gives no reason.
func TestNoticeSaysWhyItIsUp(t *testing.T) {
	app := page(t, "app.js")
	for _, want := range []string{
		`var NOTICE = "The KB7 no longer has your Commander profiles.";`,
		`found: "Other software changed it, or it was reset."`,
		`unfinished: "Commander's last change to it did not finish."`,
		"noticeLine(str(kb.changedBy))",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	// The one sentence is not glued to a reason anywhere else.
	if strings.Contains(app, "Commander profiles. Other software") {
		t.Errorf("app.js says that the keyboard was changed by other software whatever the reason")
	}
}

// TestRequestsStayBusyUntilTheStateShowsThem keeps the notice and the
// Defaults tab from sending a request twice: after Commander took one, their
// buttons wait for the state to show it, for at most 15 seconds.
func TestRequestsStayBusyUntilTheStateShowsThem(t *testing.T) {
	app := page(t, "app.js")
	for _, want := range []string{
		"var SETTLE_MS = 15000;",
		"function mark() {",
		"function moved(m) {",
		"app.noticeWait = m;",
		"if (app.noticeRunning || app.noticeWait || working()) {",
		"var off = !!app.noticeRunning || !!app.noticeWait || working();",
		"mark: mark,",
		"moved: moved,",
		"settleMs: SETTLE_MS",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	js := page(t, "defaults.js")
	for _, want := range []string{
		"sd.wait = m;",
		"return !!sd.running || !!sd.wait || busy();",
		"api.moved(sd.wait)",
		"api.settleMs",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %s", want)
		}
	}
}

// TestErrorsShowWhereTheyBelong keeps an error of other work from showing as
// the failure of a request: the Defaults tab asks the state whose error it
// is, and the notice leaves out an error that was there before the choice.
func TestErrorsShowWhereTheyBelong(t *testing.T) {
	js := page(t, "defaults.js")
	for _, want := range []string{
		"str(st.errorFrom)",
		`from === "defaults"`,
		"error !== sd.staleError",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %s", want)
		}
	}
	app := page(t, "app.js")
	for _, want := range []string{
		"app.noticeStale = m.error === app.noticeShown ? null : m.error;",
		"error !== app.noticeStale",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
}

// TestDefaultsPageTexts keeps the sentences of the Defaults tab as the design
// has them.
func TestDefaultsPageTexts(t *testing.T) {
	js := page(t, "defaults.js")
	for _, want := range []string{
		`section("Defaults")`,
		"Keyboard defaults: the keyboard as it was before using Commander.",
		`parts.push("Saved " + date);`,
		"factory layout",
		"the keyboard as Commander found it",
		"Commander did not see this keyboard before it changed it. The defaults are the factory layout.",
		"Commander saves the defaults the first time it puts buttons on the KB7.",
		"Restore keyboard defaults",
		"Commander leaves the KB7 alone until you put your Commander profiles back.",
		"Restore the keyboard defaults? The buttons, names and stored lighting of the KB7 go back to what they were before using Commander. Pictures and backgrounds stay as they are. Commander then leaves the KB7 alone until you put your Commander profiles back.",
		"Do not restore",
		"The KB7 is on its defaults. Commander is not using it.",
		"Commander is not using the KB7.",
		"Put Commander profiles back",
		"Your buttons, names, lighting and pictures go back on the KB7.",
		"Pictures and backgrounds are not part of the defaults.",
		"Save the keyboard as it is now as the defaults",
		"Save the keyboard as it is now as the defaults? What is on the KB7 now becomes the keyboard defaults. The defaults saved before are kept in the configuration folder.",
		"Save as the defaults",
		"Keep the defaults",
		"The KB7 has your Commander profiles now.",
		"Working on the KB7",
		"Could not restore the keyboard defaults",
		"Could not put the Commander profiles back",
		"Could not save the keyboard defaults",
		"Could not read the keyboard defaults",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %q", want)
		}
	}
}

// TestDefaultsWords keeps the words of the code for Commander leaving the
// keyboard alone out of what a player reads in the window: the texts say
// what is on the keyboard, its defaults or the Commander profiles.
func TestDefaultsWords(t *testing.T) {
	for _, name := range []string{"defaults.js", "app.js", "buttons.js", "lighting.js", "profile.js"} {
		text := page(t, name)
		for _, word := range []string{"at rest", "At rest", "Commander back on", "turned back on", "turn it back on", "paused", "resume", "standard"} {
			if strings.Contains(text, word) {
				t.Errorf("%s contains %q", name, word)
			}
		}
	}
}

// TestSaveLinesKnowTheRest keeps the Buttons, Lighting and Profile tabs from
// saying that something is put on the KB7 while Commander is at rest: where
// they set their lines after a save, they ask the window for the rest.
func TestSaveLinesKnowTheRest(t *testing.T) {
	app := page(t, "app.js")
	if got := strings.Count(app, "atRest: atRest"); got != 3 {
		t.Errorf("app.js hands atRest to %d pages, want 3", got)
	}
	for name, wants := range map[string][]string{
		"buttons.js":  {"ed.notes = saveNotes(res, atRest());"},
		"lighting.js": {"ed.notes = saveNotes(res, atRest());"},
		"profile.js": {
			"ed.notes = nameNotes(res, atRest());",
			"ed.notes = duplicateNotes(from, res, atRest());",
			"ed.notes = deleteNotes(name, res, atRest());",
		},
	} {
		text := page(t, name)
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
		// The line about the keyboard is left out at rest, in one place.
		if got := strings.Count(text, `res.change === "apply" && !rest`); got != 1 {
			t.Errorf("%s decides on the keyboard line with the rest %d times, want 1", name, got)
		}
		if strings.Contains(text, "Saved. It goes on the keyboard") {
			t.Errorf("%s repeats the window's line about a save at rest", name)
		}
	}
}

func TestPagesHaveSPDX(t *testing.T) {
	want := map[string]string{
		"index.html":  "<!-- SPDX-License-Identifier: GPL-2.0-or-later -->",
		"app.css":     "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"app.js":      "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"keys.js":     "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"buttons.js":  "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"lightadv.js": "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"lighting.js": "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"games.js":    "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"profile.js":  "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"defaults.js": "/* SPDX-License-Identifier: GPL-2.0-or-later */",
	}
	for name, line := range want {
		first, _, _ := strings.Cut(page(t, name), "\n")
		if strings.TrimRight(first, "\r") != line {
			t.Errorf("%s: first line is %q, want %q", name, first, line)
		}
	}
}

// TestWindowGrowsToFitThePage keeps the page's side of the automatic
// height: it measures what does not fit and posts it to the window.
func TestWindowGrowsToFitThePage(t *testing.T) {
	app := page(t, "app.js")
	for _, want := range []string{
		`call: "__height"`,
		"new ResizeObserver(",
		"main.scrollHeight - main.clientHeight",
		"nav.scrollHeight - nav.clientHeight",
		"window.innerHeight + over",
		"setTimeout(postHeight, 100)",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
}

// TestScrollBars keeps the scroll bars in Commander's look, with their room
// always kept so that a page does not move sideways when one appears.
func TestScrollBars(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".nav,\n.main { scrollbar-gutter: stable; }",
		"::-webkit-scrollbar {",
		"width: var(--scroll);",
		"::-webkit-scrollbar-track { background: transparent; }",
		"::-webkit-scrollbar-thumb {",
		"::-webkit-scrollbar-thumb:hover {",
		"::-webkit-scrollbar-corner { background: transparent; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %q", want)
		}
	}
	// The standard properties would switch the styled bar off.
	for _, bad := range []string{"scrollbar-width", "scrollbar-color"} {
		if strings.Contains(css, bad) {
			t.Errorf("app.css uses %s", bad)
		}
	}
	thumb := regexp.MustCompile(`(?s)::-webkit-scrollbar-thumb \{.*?\}`).FindString(css)
	if !strings.Contains(thumb, "var(--line)") {
		t.Errorf("the scroll bar's thumb %q is not in the line colour", thumb)
	}
}

// TestSidebarSubLineWraps keeps the line beside a sidebar item whole: it
// goes under the name when it does not fit, and is never cut.
func TestSidebarSubLineWraps(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	item := regexp.MustCompile(`(?s)\n\.nav-item \{.*?\}`).FindString(css)
	if !strings.Contains(item, "flex-wrap: wrap;") {
		t.Errorf(".nav-item %q does not wrap", item)
	}
	sub := regexp.MustCompile(`(?s)\n\.nav-item \.sub \{.*?\}`).FindString(css)
	for _, bad := range []string{"nowrap", "ellipsis", "55%"} {
		if strings.Contains(sub, bad) {
			t.Errorf(".nav-item .sub %q still has %s", sub, bad)
		}
	}
	if !strings.Contains(sub, "white-space: normal;") {
		t.Errorf(".nav-item .sub %q does not wrap", sub)
	}
}

// TestDefaultsHintHasRoom keeps the hint beside a button of the Defaults tab
// on a comfortable measure instead of the narrow rest of the text column.
func TestDefaultsHintHasRoom(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	hint := regexp.MustCompile(`(?s)\n\.shint \{.*?\}`).FindString(css)
	for _, want := range []string{"flex: 1 1 240px;", "max-width: 60ch;"} {
		if !strings.Contains(hint, want) {
			t.Errorf(".shint %q lacks %s", hint, want)
		}
	}
	if !strings.Contains(css, ".sedit > .sact,\n.srest > .sact { max-width: none; }") {
		t.Errorf("app.css keeps the button rows of the Defaults tab in the text column")
	}
}

func TestPagesUseNoUnsafeDOM(t *testing.T) {
	for _, name := range []string{"app.js", "keys.js", "buttons.js", "lightadv.js", "lighting.js", "games.js", "profile.js", "defaults.js"} {
		js := page(t, name)
		for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "window.open", "eval(", "new Function", "_blank", "alert(", "confirm(", "prompt("} {
			if strings.Contains(js, bad) {
				t.Errorf("%s uses %s", name, bad)
			}
		}
	}
}

// TestFactoryResetOnTheDefaultsPage keeps the factory reset of the Defaults
// tab as the owner worded it: a section under the others, a question that
// says what is lost before anything is asked of Commander, and the line for
// the keyboard after a reset.
func TestFactoryResetOnTheDefaultsPage(t *testing.T) {
	js := page(t, "defaults.js")
	for _, want := range []string{
		`section("Factory reset")`,
		"Erases everything on the KB7 and puts it back as it left the factory: buttons, names, lighting effects, pictures and backgrounds.",
		`btn("Factory reset the KB7", "btn danger", function () {`,
		"Factory reset the KB7? Everything stored on the keyboard is erased, also what other software put on it. This cannot be undone. Commander then leaves the KB7 alone until you put your Commander profiles back.",
		`question("Factory reset the KB7", "Factory reset", "Do not reset", function () {`,
		"The KB7 is reset to factory settings. Commander is not using it.",
		`request("factoryReset", "Could not factory reset the KB7", resetBtn);`,
		// The rest after a reset has a line of its own.
		`if (kind === "factory") {`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %q", want)
		}
	}
	// The call is made in one place only, from the question: the button of
	// the section opens the question and asks Commander for nothing.
	if got := strings.Count(js, `"factoryReset"`); got != 3 {
		t.Errorf("defaults.js names the factoryReset call %d times, want 3: the request and its two busy marks", got)
	}
	if !strings.Contains(js, `ask("reset");`) {
		t.Errorf("defaults.js: the Factory reset button does not open its question")
	}
	// The focus goes to the button that keeps things as they are.
	if !strings.Contains(js, "reset: resetAsk.keep") {
		t.Errorf("defaults.js does not put the focus on Do not reset")
	}
	// The section comes under everything else on the tab.
	if !strings.Contains(js, "foot, saveAsk.box, resetSec.node, resetAsk.box);") {
		t.Errorf("defaults.js does not add the Factory reset section after the foot of the tab")
	}
	// The button is held while Commander is busy, like the others, and the
	// guard against asking twice covers it: every request goes through
	// request(), which refuses while blocked.
	for _, want := range []string{
		"hold(resetBtn, off, false);",
		`hold(resetAsk.go, off && now !== "factoryReset", now === "factoryReset");`,
		"hold(resetAsk.keep, !!sd.running, false);",
		`resetAsk.box.hidden = sd.asking !== "reset";`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %q", want)
		}
	}
}

// TestDefaultsPageKeepsItsOtherTexts keeps the foot note of the Defaults tab
// as it was before the factory reset was added under it.
func TestDefaultsPageKeepsItsOtherTexts(t *testing.T) {
	js := page(t, "defaults.js")
	for _, want := range []string{
		`el("p", "pline", "Pictures and backgrounds are not part of the defaults.")`,
		`btn("Save the keyboard as it is now as the defaults", "linkbtn", function () {`,
		`return kind === "asis" ? NOT_IN_USE : ON_DEFAULTS;`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %q", want)
		}
	}
}

// TestProgressBarIsOnePiece keeps the progress of the work on the keyboard in
// one place: app.js draws the line Commander gives with the state and the bar
// under it, and hands that piece to the pages that show it. No page words a
// line of its own.
func TestProgressBarIsOnePiece(t *testing.T) {
	app := page(t, "app.js")
	for _, want := range []string{
		"function progressLine(idle) {",
		`var p = st && st.phase === "applying" ? st.progress : null;`,
		`bar.setAttribute("role", "progressbar");`,
		`bar.setAttribute("aria-labelledby", text.id);`,
		`bar.setAttribute("aria-valuemin", "0");`,
		`bar.setAttribute("aria-valuemax", String(total));`,
		`bar.setAttribute("aria-valuenow", String(done));`,
		// Without a total the bar says nothing about how far it is.
		`bar.removeAttribute("aria-valuenow");`,
		`bar.classList.toggle("indeterminate", !!p && total === 0);`,
		`fill.style.width = (100 * done / total) + "%";`,
		// The room of the line and the bar is kept while they are empty.
		`bar.classList.toggle("off", !p);`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	if got := strings.Count(app, "progressLine: progressLine"); got != 4 {
		t.Errorf("app.js hands progressLine to %d pages, want 4: Buttons, Lighting, Profile and Defaults", got)
	}
	// The lines are made in Go (control.ProgressText) and come with the
	// state: no page repeats them.
	for _, name := range []string{"app.js", "buttons.js", "lighting.js", "profile.js", "defaults.js", "games.js"} {
		text := page(t, name)
		for _, line := range []string{"Sending pictures to the KB7", "Writing buttons", "Writing lighting and names", "Restoring keyboard defaults:", "Finishing"} {
			if strings.Contains(text, line) {
				t.Errorf("%s words the progress line %q itself", name, line)
			}
		}
	}
}

// TestProgressBarOnThePages keeps the bar where the fixed lines were: on the
// Defaults tab in place of "Working on the KB7", which stays for work that
// does not say how far it is, and in the Buttons, Lighting and Profile tabs
// with their line after a save that goes on the keyboard.
func TestProgressBarOnThePages(t *testing.T) {
	js := page(t, "defaults.js")
	for _, want := range []string{
		`var WORKING = "Working on the KB7";`,
		"api.progressLine(WORKING)",
		"aboutSec.node, working.node, toRow,",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %s", want)
		}
	}
	// The tab no longer draws the line itself.
	if strings.Contains(js, "setText(working,") {
		t.Errorf("defaults.js still sets the busy line itself")
	}
	for name, lines := range map[string][2]string{
		"buttons.js":  {`var PUTTING = "Putting the buttons on the KB7";`, "lines.push(PUTTING);"},
		"lighting.js": {`var PUTTING = "Putting the lighting on the KB7";`, "lines.push(PUTTING);"},
		"profile.js":  {`var PUTTING = "Putting the profile on the KB7";`, `? PUTTING : "";`},
	} {
		text := page(t, name)
		for _, want := range []string{
			lines[0],
			// The line after a save is that one, so the bar can follow it.
			lines[1],
			`api.progressLine("")`,
			"bar.appendChild(putting.node);",
			// The bar shows with the line that says the save goes on the KB7.
			"putting.want(lines.indexOf(PUTTING) >= 0);",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %s", name, want)
			}
		}
	}
}

// TestProgressDoesNotReadThePagesAgain keeps a state that only tells how far
// the work is, up to ten a second, from making every tab ask Commander for
// its data again: the title and the progress lines are drawn, nothing else.
func TestProgressDoesNotReadThePagesAgain(t *testing.T) {
	app := page(t, "app.js")
	for _, want := range []string{
		"function withoutProgress(st) {",
		`if (k !== "progress" && k !== "status") {`,
		"if (before === withoutProgress(app.state)) {",
		"drawProgress();",
		// The status under the KB7 item of the sidebar follows too.
		"drawNavStatus();",
		`nav.querySelector('[data-key="nav:kb7"] .sub')`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	quiet := regexp.MustCompile(`(?s)if \(before === withoutProgress\(app\.state\)\) \{.*?\}`).FindString(strings.ReplaceAll(app, "\r\n", "\n"))
	for _, bad := range []string{"refresh", "render()"} {
		if strings.Contains(quiet, bad) {
			t.Errorf("a state that only carries progress still does %s: %q", bad, quiet)
		}
	}
}

// TestProgressBarLook keeps the bar in Commander's look in both themes (the
// accent colour on a track in the line colour, the cut corner of the
// buttons) and keeps its animation to players who have not asked Windows for
// less motion.
func TestProgressBarLook(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	rule := func(sel string) string {
		return regexp.MustCompile(`(?s)\n` + regexp.QuoteMeta(sel) + ` \{.*?\}`).FindString(css)
	}
	bar := rule(".progress-bar")
	for _, want := range []string{"background: var(--line);", "clip-path: polygon(", "height: 8px;"} {
		if !strings.Contains(bar, want) {
			t.Errorf(".progress-bar %q lacks %s", bar, want)
		}
	}
	if fill := rule(".progress-fill"); !strings.Contains(fill, "background: var(--accent);") {
		t.Errorf(".progress-fill %q is not in the accent colour", fill)
	}
	// The colours are the tokens both themes set: none of its own.
	for _, sel := range []string{".progress", ".progress-text", ".progress-bar", ".progress-fill"} {
		if strings.Contains(rule(sel), "#") {
			t.Errorf("%s has a colour of its own: %q", sel, rule(sel))
		}
	}
	// The room of the bar is kept while it does not show.
	if off := rule(".progress-bar.off"); !strings.Contains(off, "visibility: hidden;") {
		t.Errorf(".progress-bar.off %q does not keep the room of the bar", off)
	}
	if text := rule(".progress-text"); !strings.Contains(text, "min-height: 1.5em;") {
		t.Errorf(".progress-text %q does not keep the room of the line", text)
	}
	// Every animation of the page is the bar's, inside the media query.
	motion := regexp.MustCompile(`(?s)@media \(prefers-reduced-motion: no-preference\) \{\n  \.progress-fill \{.*?\n\}\n`).FindString(css)
	for _, want := range []string{"transition: width", ".progress-bar.indeterminate .progress-fill {", "animation: progress-slide"} {
		if !strings.Contains(motion, want) {
			t.Errorf("the motion of the progress bar %q lacks %s", motion, want)
		}
	}
	if got := strings.Count(css, "animation:"); got != 1 {
		t.Errorf("app.css has %d animations, want the one of the progress bar", got)
	}
	if !strings.Contains(css, "@keyframes progress-slide {") {
		t.Errorf("app.css lacks the keyframes of the progress bar")
	}
}
