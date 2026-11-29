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
	// Leaving the keyboard as it is belongs to the notice, not to the tab.
	if strings.Contains(js, `"keepAsIs"`) {
		t.Errorf("defaults.js calls keepAsIs")
	}

	app := page(t, "app.js")
	for _, want := range []string{
		`"keepAsIs"`,
		`"putProfilesBack"`,
		"window.CommanderDefaults",
		"The KB7 no longer holds Commander's layout.",
		"It was changed by other software or reset.",
		"Put my layout back",
		"Leave the keyboard as it is",
		"Saved. It goes on the keyboard when Commander is turned back on.",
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
		`var NOTICE = "The KB7 no longer holds Commander's layout.";`,
		`found: "It was changed by other software or reset."`,
		`unfinished: "Commander's last change to it did not finish."`,
		"noticeLine(str(kb.changedBy))",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	// The one sentence is not glued to a reason anywhere else.
	if strings.Contains(app, "Commander's layout. It was changed") {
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
		"The keyboard as it was before Commander.",
		"factory layout",
		"the keyboard as Commander found it",
		"Commander did not see this keyboard before it changed it. Defaults is the factory layout.",
		"Commander takes the defaults the first time it puts buttons on the KB7.",
		"Back to defaults",
		"Commander stops using the KB7 until you turn it back on.",
		"Put the KB7 back to defaults? Its buttons, names and stored lighting go back to what they were before Commander. Pictures and backgrounds stay as they are. Commander then leaves the KB7 alone until you turn it back on.",
		"Keep Commander on",
		"Commander is at rest for the KB7.",
		"Commander back on",
		"Puts your buttons, names, lighting and pictures back.",
		"Pictures and backgrounds are not part of the defaults.",
		"Take the defaults again from the keyboard as it is now",
		"Take the defaults again? What the KB7 holds now becomes the defaults. The defaults taken before is kept in the configuration folder.",
		"The KB7 holds Commander's layout now.",
		"Working on the KB7",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %q", want)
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
