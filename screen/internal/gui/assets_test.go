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
	"dock.css",
	"app.js",
	"common.js", "frame.js", "marks.js", "devicemarks.js", "sidebar.js", "sidefoot.js", "status.js", "work.js", "unsaved.js", "kb7saved.js", "kb7notices.js", "missingfile.js", "pagenotices.js", "kb7tabs.js", "kb7page.js", "gamepage.js", "modulepages.js", "mousepage.js", "pages.js", "drawing.js", "state.js", "settingsstate.js", "updatestate.js", "tabs.js", "wording.js",
	"calls.js", "pagesave.js", "requests.js",
	"keys.js",
	"service.js",
	"displaypad.js",
	"lightadv.js",
	"lighting.js",
	"games.js",
	"duplicate.js",
	"kept.js",
	"mixer.js",
	"screen.js",
	"defaults.js",
	"mousepic.js",
	"boardmodel.js",
	"boardpic.js", "keyboardpic.js", "devicepic.js", "controllerpic.js", "controllerpic.css",
	"lightparts.js", "lightpage.js",
	"mouse.js",
	"motherboard.js",
	"everestpic.js",
	"everestdockpic.js",
	"everestdock.js",
	"everest.js", "devicedraft.js", "devicestage.js", "devicepage.js",
	"rename.css", "pluginupdates.css",
	"rename.js", "closing.js", "notices.js", "rowtips.js", "roworder.js", "roworder.css", "gamedevices.css", "sidewidth.js", "sidebardevices.js", "attention.js", "savebar.js", "savebar.css", "tips.js", "tips.css",
	"buttons/page.css",
	"buttons/popup.css",
	"buttons/loupe.css",
	"buttons/look.css",
	"buttons/picture.css",
	"buttons/does.css",
	"buttons/menu.css",
	"buttons/words.js",
	"buttons/draft.js",
	"buttons/crop.js",
	"buttons/work.js",
	"buttons/saves.js",
	"buttons/landing.js",
	"buttons/history.js",
	"buttons/edits.js",
	"buttons/sending.js",
	"buttons/store.js",
	"buttons/drawn.js",
	"buttons/signs.js",
	"buttons/fields.js",
	"buttons/sizes.js",
	"buttons/selection.js",
	"buttons/drag.js",
	"buttons/grid.js",
	"buttons/together.js",
	"buttons/cardlines.js",
	"buttons/cards.js",
	"buttons/offers.js",
	"buttons/search.js",
	"buttons/menuparts.js",
	"buttons/menulines.js",
	"buttons/menulist.js",
	"buttons/menu.js",
	"buttons/danger.js",
	"buttons/live.js",
	"buttons/fill.js",
	"buttons/value.js",
	"buttons/valuewords.js",
	"buttons/shows.js",
	"buttons/picture.js",
	"buttons/flips.js",
	"buttons/stage.js",
	"buttons/icons.js",
	"buttons/iconmenu.js",
	"buttons/mixed.js",
	"buttons/colors.js",
	"buttons/iconsize.js",
	"buttons/look.js",
	"buttons/severallook.js",
	"buttons/loupe.js",
	"buttons/record.js",
	"buttons/steps.js",
	"buttons/does.js",
	"buttons/goals.js",
	"buttons/place.js",
	"buttons/popupframe.js", "buttons/popupsave.js", "buttons/popupone.js", "buttons/popupseveral.js", "buttons/popup.js",
	"buttons/spotmenu.js",
	"buttons/commands.js",
	"buttons/page.js",
	"settings/folders.js", "settings/log.js", "settings/plugins.js", "settings/devices.js", "settings/switch.js", "settings/general.js", "settings/switching.js", "settings/page.js",
	"kb7buttons.js",
	"BarlowCondensed-SemiBold.ttf",
	"OFL.txt",
	"helmet-256.png",
}

// textPages are the pages written by hand, checked for their content.
var textPages = []string{"index.html", "app.css", "dock.css", "rename.css", "pluginupdates.css", "app.js", "frame.js", "marks.js", "devicemarks.js", "sidebar.js", "sidefoot.js", "status.js", "work.js", "unsaved.js", "kb7saved.js", "kb7notices.js", "missingfile.js", "pagenotices.js", "kb7tabs.js", "kb7page.js", "gamepage.js", "modulepages.js", "mousepage.js", "pages.js", "drawing.js", "state.js", "settingsstate.js", "updatestate.js", "tabs.js", "wording.js", "calls.js", "pagesave.js", "requests.js", "common.js", "keys.js", "service.js", "displaypad.js", "lightadv.js", "lighting.js", "duplicate.js", "kept.js", "games.js", "mixer.js", "screen.js", "defaults.js", "mousepic.js", "boardmodel.js", "boardpic.js", "keyboardpic.js", "devicepic.js", "controllerpic.js", "controllerpic.css", "lightparts.js", "lightpage.js", "mouse.js", "motherboard.js", "everestpic.js", "everestdockpic.js", "everestdock.js", "everest.js", "devicedraft.js", "devicestage.js", "devicepage.js", "rename.js", "closing.js", "notices.js", "rowtips.js", "roworder.js", "roworder.css", "gamedevices.css", "sidewidth.js", "sidebardevices.js", "attention.js", "savebar.js", "savebar.css", "tips.js", "tips.css", "buttons/page.css", "buttons/popup.css", "buttons/loupe.css", "buttons/look.css", "buttons/picture.css", "buttons/does.css", "buttons/menu.css", "buttons/words.js", "buttons/draft.js", "buttons/crop.js", "buttons/work.js", "buttons/saves.js", "buttons/landing.js", "buttons/history.js", "buttons/edits.js", "buttons/sending.js", "buttons/store.js", "buttons/drawn.js", "buttons/signs.js", "buttons/fields.js", "buttons/sizes.js", "buttons/selection.js", "buttons/drag.js", "buttons/grid.js", "buttons/together.js", "buttons/cardlines.js", "buttons/cards.js", "buttons/offers.js", "buttons/search.js", "buttons/menuparts.js", "buttons/menulines.js", "buttons/menulist.js", "buttons/menu.js", "buttons/danger.js", "buttons/live.js", "buttons/fill.js", "buttons/value.js", "buttons/valuewords.js", "buttons/shows.js", "buttons/picture.js", "buttons/flips.js", "buttons/stage.js", "buttons/icons.js", "buttons/iconmenu.js", "buttons/mixed.js", "buttons/colors.js", "buttons/iconsize.js", "buttons/look.js", "buttons/severallook.js", "buttons/loupe.js", "buttons/record.js", "buttons/steps.js", "buttons/does.js", "buttons/goals.js", "buttons/place.js", "buttons/popupframe.js", "buttons/popupsave.js", "buttons/popupone.js", "buttons/popupseveral.js", "buttons/popup.js", "buttons/spotmenu.js", "buttons/commands.js", "buttons/page.js", "kb7buttons.js", "settings/folders.js", "settings/log.js", "settings/plugins.js", "settings/devices.js", "settings/switch.js", "settings/general.js", "settings/switching.js", "settings/page.js"}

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
			// The name of SVG's namespace, which the picture of the mouse and
			// the power symbol of the service notice and the sidebar's marks draw
			// in: nothing is loaded from it.
			if u == "http://www.w3.org/2000/svg" && (name == "buttons/signs.js" || name == "mousepic.js" || name == "service.js" || name == "marks.js") {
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
	for _, want := range []string{`<link rel="stylesheet" href="app.css">`, `<link rel="stylesheet" href="dock.css">`, `<link rel="stylesheet" href="rename.css">`, `<script src="common.js" defer>`, `<script src="calls.js" defer>`, `<script src="pagesave.js" defer>`, `<script src="requests.js" defer>`, `<script src="keys.js" defer>`, `<script src="service.js" defer>`, `<script src="displaypad.js" defer>`, `<script src="lightadv.js" defer>`, `<script src="lighting.js" defer>`, `<script src="duplicate.js" defer>`, `<script src="kept.js" defer>`, `<script src="games.js" defer>`, `<script src="mixer.js" defer>`, `<script src="screen.js" defer>`, `<script src="defaults.js" defer>`, `<script src="mousepic.js" defer>`, `<script src="boardmodel.js" defer>`, `<script src="boardpic.js" defer>`, `<script src="keyboardpic.js" defer>`, `<script src="devicepic.js" defer>`, `<link rel="stylesheet" href="controllerpic.css">`, `<script src="controllerpic.js" defer>`, `<script src="lightparts.js" defer>`, `<script src="lightpage.js" defer>`, `<script src="mouse.js" defer>`, `<script src="motherboard.js" defer>`, `<script src="everestpic.js" defer>`, `<script src="everestdockpic.js" defer>`, `<script src="everestdock.js" defer>`, `<script src="everest.js" defer>`, `<script src="devicedraft.js" defer>`, `<script src="devicestage.js" defer>`, `<script src="devicepage.js" defer>`, `<script src="rename.js" defer>`, `<script src="roworder.js" defer>`, `<script src="sidewidth.js" defer>`, `<script src="sidebardevices.js" defer>`, `<link rel="stylesheet" href="roworder.css">`, `<link rel="stylesheet" href="gamedevices.css">`, `<script src="closing.js" defer>`, `<script src="state.js" defer>`, `<script src="settingsstate.js" defer>`, `<script src="updatestate.js" defer>`, `<script src="wording.js" defer>`, `<script src="frame.js" defer>`, `<script src="marks.js" defer>`, `<script src="devicemarks.js" defer>`, `<script src="sidebar.js" defer>`, `<script src="sidefoot.js" defer>`, `<script src="status.js" defer>`, `<script src="work.js" defer>`, `<script src="unsaved.js" defer>`, `<script src="kb7saved.js" defer>`, `<script src="kb7notices.js" defer>`, `<script src="missingfile.js" defer>`, `<script src="pagenotices.js" defer>`, `<script src="kb7tabs.js" defer>`, `<script src="kb7page.js" defer>`, `<script src="gamepage.js" defer>`, `<script src="modulepages.js" defer>`, `<script src="mousepage.js" defer>`, `<script src="pages.js" defer>`, `<script src="drawing.js" defer>`, `<script src="tabs.js" defer>`, `<script src="app.js" defer>`, `<link rel="stylesheet" href="buttons/page.css">`, `<link rel="stylesheet" href="buttons/popup.css">`, `<link rel="stylesheet" href="buttons/loupe.css">`, `<link rel="stylesheet" href="buttons/look.css">`, `<link rel="stylesheet" href="buttons/picture.css">`, `<link rel="stylesheet" href="buttons/does.css">`, `<link rel="stylesheet" href="buttons/menu.css">`, `<script src="buttons/words.js" defer>`, `<script src="buttons/draft.js" defer>`, `<script src="buttons/crop.js" defer>`, `<script src="buttons/work.js" defer>`, `<script src="buttons/saves.js" defer>`, `<script src="buttons/landing.js" defer>`, `<script src="buttons/history.js" defer>`, `<script src="buttons/edits.js" defer>`, `<script src="buttons/sending.js" defer>`, `<script src="buttons/store.js" defer>`, `<script src="buttons/drawn.js" defer>`, `<script src="buttons/signs.js" defer>`, `<script src="buttons/fields.js" defer>`, `<script src="buttons/sizes.js" defer>`, `<script src="buttons/selection.js" defer>`, `<script src="buttons/drag.js" defer>`, `<script src="buttons/grid.js" defer>`, `<script src="buttons/together.js" defer>`, `<script src="buttons/cardlines.js" defer>`, `<script src="buttons/cards.js" defer>`, `<script src="buttons/offers.js" defer>`, `<script src="buttons/search.js" defer>`, `<script src="buttons/menuparts.js" defer>`, `<script src="buttons/menulines.js" defer>`, `<script src="buttons/menulist.js" defer>`, `<script src="buttons/menu.js" defer>`, `<script src="buttons/danger.js" defer>`, `<script src="buttons/live.js" defer>`, `<script src="buttons/fill.js" defer>`, `<script src="buttons/value.js" defer>`, `<script src="buttons/valuewords.js" defer>`, `<script src="buttons/shows.js" defer>`, `<script src="buttons/picture.js" defer>`, `<script src="buttons/flips.js" defer>`, `<script src="buttons/stage.js" defer>`, `<script src="buttons/icons.js" defer>`, `<script src="buttons/iconmenu.js" defer>`, `<script src="buttons/mixed.js" defer>`, `<script src="buttons/colors.js" defer>`, `<script src="buttons/iconsize.js" defer>`, `<script src="buttons/look.js" defer>`, `<script src="buttons/severallook.js" defer>`, `<script src="buttons/loupe.js" defer>`, `<script src="buttons/record.js" defer>`, `<script src="buttons/steps.js" defer>`, `<script src="buttons/does.js" defer>`, `<script src="buttons/goals.js" defer>`, `<script src="buttons/place.js" defer>`, `<script src="buttons/popupframe.js" defer>`, `<script src="buttons/popupsave.js" defer>`, `<script src="buttons/popupone.js" defer>`, `<script src="buttons/popupseveral.js" defer>`, `<script src="buttons/popup.js" defer>`, `<script src="buttons/spotmenu.js" defer>`, `<script src="buttons/commands.js" defer>`, `<script src="buttons/page.js" defer>`, `<script src="kb7buttons.js" defer>`, `<script src="settings/folders.js" defer>`, `<script src="settings/log.js" defer>`, `<script src="settings/plugins.js" defer>`, `<script src="settings/devices.js" defer>`, `<script src="settings/switch.js" defer>`, `<script src="settings/general.js" defer>`, `<script src="settings/switching.js" defer>`, `<script src="settings/page.js" defer>`} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html lacks %s", want)
		}
	}
	// The mouse page records keys with keys.js, and app.js makes it as it
	// loads.
	if m := strings.Index(html, `src="mouse.js"`); m < strings.Index(html, `src="keys.js"`) || m > strings.Index(html, `src="app.js"`) {
		t.Errorf("index.html does not load mouse.js after keys.js and before app.js")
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

	app := page(t, "app.js") + page(t, "kb7notices.js") + page(t, "kb7saved.js") + page(t, "kb7tabs.js")
	for _, want := range []string{
		`"keepAsIs"`,
		`"putProfilesBack"`,
		"window.CommanderDefaults",
		`return deviceAtStart("kb7") + " no longer has your Commander settings.";`,
		"Other software changed it, or it was reset.",
		"Restore Commander settings",
		`return "Keep " + deviceInSentence("kb7") + " as it is";`,
		`return "Saved. " + deviceAtStart("kb7") + " will get your changes when you restore your Commander settings.";`,
		"ADVANCED: tabRow.ADVANCED,",
		`"Could not load the Advanced tab."`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js, kb7notices.js, kb7saved.js, and kb7tabs.js lack %s", want)
		}
	}
	mixer, defaults := strings.Index(app, `id: "mixer"`), strings.Index(app, "    ADVANCED")
	if mixer < 0 || defaults < mixer {
		t.Errorf(`kb7tabs.js: ADVANCED at %d, want it after id: "mixer" at %d`, defaults, mixer)
	}
}

// TestNoticeSaysWhyItIsUp keeps the two reasons of the notice of a changed
// keyboard: the second sentence follows the state's changedBy, and is left
// out when Commander gives no reason.
func TestNoticeSaysWhyItIsUp(t *testing.T) {
	app := inCreate(t, "kb7notices.js")
	for _, want := range []string{
		`return deviceAtStart("kb7") + " no longer has your Commander settings.";`,
		`found: "Other software changed it, or it was reset."`,
		`unfinished: "Commander's last change to it didn't finish."`,
		"noticeLine(str(kb.changedBy))",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("kb7notices.js lacks %s", want)
		}
	}
	// The one sentence is not glued to a reason anywhere else.
	if strings.Contains(app, "Commander settings. Other software") {
		t.Errorf("kb7notices.js says that the keyboard was changed by other software whatever the reason")
	}
}

// TestRequestsStayBusyUntilTheStateShowsThem keeps the notice and the
// Advanced tab from sending a request twice: after Commander took one, their
// buttons wait for the state to show it, for at most 15 seconds.
func TestRequestsStayBusyUntilTheStateShowsThem(t *testing.T) {
	app := page(t, "app.js") + inCreate(t, "kb7notices.js") + inCreate(t, "kb7tabs.js")
	for _, want := range []string{
		"var SETTLE_MS = 15000;",
		"choices.noticeWait = m;",
		"if (choices.noticeRunning || choices.noticeWait || working()) {",
		"var off = !!choices.noticeRunning || !!choices.noticeWait || working();",
		"mark: mark,",
		"moved: moved,",
		"settleMs: SETTLE_MS",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js, kb7notices.js, and kb7tabs.js lack %s", want)
		}
	}
	onceIn(t, "state.js", "function mark() {", "function moved(m) {")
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
// the failure of a request: the Advanced tab asks the state whose error it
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
	app := inCreate(t, "kb7notices.js")
	for _, want := range []string{
		"choices.noticeStale = m.error === choices.noticeShown ? null : m.error;",
		"error !== choices.noticeStale",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("kb7notices.js lacks %s", want)
		}
	}
}

// TestDefaultsPageTexts keeps the sentences of the Advanced tab as the design
// has them.
func TestDefaultsPageTexts(t *testing.T) {
	js := page(t, "defaults.js")
	for _, want := range []string{
		`section("Defaults")`,
		// The sentences name the KB7 by the name it has now (docs/UI-TEXT.md,
		// "A device's name in a text"): the() inside a sentence, The() at
		// its start.
		`return names.inSentence(DEVICE);`,
		`return names.atStart(DEVICE);`,
		`setText(intro, "Default settings: what Restore default settings puts back on " + the() + ".");`,
		`parts.push("Saved " + date);`,
		`return start ? "Factory settings" : "factory settings";`,
		`return (start ? "The" : "the") + " settings Commander found on " + the();`,
		`return "Commander has no copy of " + names.possessive(DEVICE) + " settings from before its first change, so the factory settings are the default settings.";`,
		`return "Commander saves the default settings right before its first change to " + the() + ".";`,
		`return "Commander has saved the default settings of " + the() + ".";`,
		"Reading the default settings",
		"Restore default settings",
		`setText(toHint, "Commander stops using " + the() + " until you restore your Commander settings.");`,
		`return "Restore the default settings of " + the() + "?";`,
		`return "This replaces the buttons, names, and stored lighting on " + the() + " with its default settings. Pictures and backgrounds stay as they are. Commander then stops using " + the() + " until you restore your Commander settings.";`,
		`askOver(askRestore(), askRestoreMore(), "Restore default settings", toBtn, function () {`,
		`return The() + " is on its default settings. Commander is not using it.";`,
		`return "Commander is not using " + the() + ".";`,
		"Restore Commander settings",
		`setText(onHint, "Restores your buttons, names, lighting, and pictures on " + the() + ".");`,
		"Pictures and backgrounds aren't part of the default settings.",
		// The link says what it does; the question names the KB7.
		`btn("Save as default settings", "linkbtn", function () {`,
		`return "Save " + names.possessive(DEVICE) + " current settings as its default settings?";`,
		`"Your previous default settings are kept in the configuration folder."`,
		`"Save as default settings", saveBtn, function () {`,
		`return The() + " has your Commander settings now.";`,
		"Could not restore the default settings",
		"Could not restore the Commander settings",
		"Could not save the default settings",
		"Could not read the default settings",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %q", want)
		}
	}
}

// TestDefaultsRestoreDialog: the question before the KB7's default settings
// are restored is the ask dialog over the window, not a block in the
// Defaults card: its first sentence is the title, the sentences after it
// the body. Nothing is asked of Commander until Restore default settings,
// and the focus goes back to the tab's button when the dialog closes.
func TestDefaultsRestoreDialog(t *testing.T) {
	js := strings.ReplaceAll(page(t, "defaults.js"), "\r\n", "\n")
	for _, want := range []string{
		"askOver(askRestore(), askRestoreMore(), \"Restore default settings\", toBtn, function () {\n        request(\"restoreDefaults\", \"Could not restore the default settings\");\n      });",
		"askDlg = window.CommanderGames.askDialog(el);",
		"askDlg.open(text, goText, opener, onGo, more",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %s", want)
		}
	}
	for _, gone := range []string{"toAsk", `ask("restore")`} {
		if strings.Contains(js, gone) {
			t.Errorf("defaults.js still asks in the Defaults card: %s", gone)
		}
	}
	if got := strings.Count(js, `"restoreDefaults"`); got != 3 {
		t.Errorf("defaults.js names the restoreDefaults call %d times, want 3: the request from the question and the busy mark of its button", got)
	}
}

// TestDefaultsSaveDialog: the question before the KB7 as it is now is saved
// as its default settings is the ask dialog over the window, not a block
// under the card's foot: its first sentence is the title, the sentence
// after it the body, with the sentence that the KB7 has the Commander
// settings only when that is so. The focus goes back to the link when the
// dialog closes.
func TestDefaultsSaveDialog(t *testing.T) {
	js := strings.ReplaceAll(page(t, "defaults.js"), "\r\n", "\n")
	for _, want := range []string{
		"askOver(askSave(), saveMore(), \"Save as default settings\", saveBtn, function () {\n        request(\"saveDefaultsAgain\", \"Could not save the default settings\");\n      });",
		"var has = !flag(\"rest\") && !flag(\"changed\") && !!(sd.info && sd.info.exists);\n      return ASK_SAVE_MORE + (has ? \" \" + hasProfiles() : \"\");",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %s", want)
		}
	}
	for _, gone := range []string{"saveAsk", `ask("save")`} {
		if strings.Contains(js, gone) {
			t.Errorf("defaults.js still asks under the card's foot: %s", gone)
		}
	}
	if got := strings.Count(js, `"saveDefaultsAgain"`); got != 3 {
		t.Errorf("defaults.js names the saveDefaultsAgain call %d times, want 3: the request from the question and the busy mark of its link", got)
	}
}

// TestDefaultsWords keeps the words of the code for Commander leaving the
// keyboard alone out of what a user reads in the window: the texts say
// what is on the keyboard, its default settings or your Commander settings.
func TestDefaultsWords(t *testing.T) {
	for _, name := range append([]string{"defaults.js", "app.js", "buttons/words.js", "displaypad.js", "lighting.js", "mixer.js", "screen.js", "mouse.js"}, takenOut...) {
		text := page(t, name)
		for _, word := range []string{"at rest", "At rest", "Commander back on", "turned back on", "turn it back on", "paused", "resume", "standard"} {
			if strings.Contains(text, word) {
				t.Errorf("%s contains %q", name, word)
			}
		}
	}
}

// TestSaveLinesKnowTheRest keeps the Lighting tab from saying that
// something is put on the KB7 while Commander is at rest: where it sets its
// lines after a save, it asks the window for the rest.
func TestSaveLinesKnowTheRest(t *testing.T) {
	tabs := page(t, "kb7tabs.js")
	if got := strings.Count(tabs, "atRest: atRest"); got != 2 {
		t.Errorf("kb7tabs.js hands atRest to %d pages, want 2", got)
	}
	for name, wants := range map[string][]string{
		"lighting.js": {"ed.notes = saveNotes(res, atRest());"},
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
		if strings.Contains(text, "will get your changes") {
			t.Errorf("%s repeats the window's line about a save at rest", name)
		}
	}
}

func TestPagesHaveSPDX(t *testing.T) {
	want := map[string]string{
		"index.html":        "<!-- SPDX-License-Identifier: GPL-2.0-or-later -->",
		"app.css":           "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"dock.css":          "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"frame.js":          "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"marks.js":          "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"state.js":          "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"settingsstate.js":  "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"updatestate.js":    "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"tabs.js":           "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"wording.js":        "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"app.js":            "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"calls.js":          "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"requests.js":       "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"common.js":         "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"keys.js":           "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"service.js":        "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"displaypad.js":     "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"lightadv.js":       "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"lighting.js":       "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"games.js":          "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"duplicate.js":      "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"kept.js":           "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"mixer.js":          "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"screen.js":         "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"defaults.js":       "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"mousepic.js":       "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"boardmodel.js":     "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"boardpic.js":       "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"keyboardpic.js":    "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"devicepic.js":      "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"mouse.js":          "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"lightparts.js":     "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"lightpage.js":      "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"motherboard.js":    "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"everestpic.js":     "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"everestdockpic.js": "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"everestdock.js":    "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"everest.js":        "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"devicepage.js":     "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"rename.css":        "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"pluginupdates.css": "/* SPDX-License-Identifier: GPL-2.0-or-later */",
		"rename.js":         "/* SPDX-License-Identifier: GPL-2.0-or-later */",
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
	frame := page(t, "frame.js")
	for _, want := range []string{
		`tellWindow("__height", Math.ceil(`,
		"new ResizeObserver(",
		"main.scrollHeight - main.clientHeight",
		"nav.scrollHeight - nav.clientHeight",
		"window.innerHeight + over",
		"setTimeout(postHeight, 100)",
	} {
		if !strings.Contains(frame, want) {
			t.Errorf("frame.js lacks %s", want)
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
		t.Errorf("the scroll bar's thumb %q is not in the line color", thumb)
	}
}

// TestSidebarRowsAreOneLine keeps every row of the sidebar on one line and
// the sidebar's width its own: a name or a word that does not fit is cut
// with an ellipsis, and no text makes the sidebar wider. What tells a cut
// name whole is in TestNamesThatAreCut of the browser tests.
func TestSidebarRowsAreOneLine(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	side := regexp.MustCompile(`(?s)\n\.side \{.*?\}`).FindString(css)
	for _, want := range []string{"flex: 0 0 var(--side-w, 232px);", "min-width: 0;"} {
		if !strings.Contains(side, want) {
			t.Errorf(".side %q lacks %s", side, want)
		}
	}
	item := regexp.MustCompile(`(?s)\n\.nav-item \{.*?\}`).FindString(css)
	if strings.Contains(item, "flex-wrap: wrap;") {
		t.Errorf(".nav-item %q still wraps", item)
	}
	for _, rule := range []string{`\.nav-item \.label`, `\.runstate #status`} {
		r := regexp.MustCompile(`(?s)\n` + rule + ` \{.*?\}`).FindString(css)
		for _, want := range []string{"overflow: hidden;", "text-overflow: ellipsis;", "white-space: nowrap;"} {
			if !strings.Contains(r, want) {
				t.Errorf("%s %q lacks %s", rule, r, want)
			}
		}
	}
	onceIn(t, "status.js", "statusText.title = text;")
}

// TestDefaultsHintHasRoom keeps the hint beside a button of the Advanced tab
// on a comfortable measure instead of the narrow rest of the text column.
func TestDefaultsHintHasRoom(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	hint := regexp.MustCompile(`(?s)\n\.shint \{.*?\}`).FindString(css)
	for _, want := range []string{"flex: 1 1 240px;", "max-width: 60ch;"} {
		if !strings.Contains(hint, want) {
			t.Errorf(".shint %q lacks %s", hint, want)
		}
	}
	// The rows of a button with its hint stand in the card, which gives them
	// its whole width: no rule narrows them to a column of their own.
	for _, bad := range []string{".sedit > *,", ".srest > * {"} {
		if strings.Contains(css, bad) {
			t.Errorf("app.css keeps the button rows of the Advanced tab in the text column: %s", bad)
		}
	}
}

// TestDangerButtonTextColor pins red text, used by the buttons that destroy:
// the dark theme keeps the error color, and both light blocks (Windows light
// and the chosen light theme) give the same, slightly darker red.
func TestDangerButtonTextColor(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	decl := regexp.MustCompile(`--bad-text: ([^;]+);`).FindAllStringSubmatch(css, -1)
	if len(decl) != 3 {
		t.Fatalf("app.css defines --bad-text %d times, want 3 (dark, and two light blocks)", len(decl))
	}
	if decl[0][1] != "var(--bad)" {
		t.Errorf("dark --bad-text = %q, want var(--bad)", decl[0][1])
	}
	if decl[1][1] != decl[2][1] || !strings.HasPrefix(decl[1][1], "#") {
		t.Errorf("light --bad-text differs between the two light blocks: %q and %q", decl[1][1], decl[2][1])
	}
	for _, want := range []string{
		".btn.danger { --ink-rest: var(--bad-text); }",
		"  color: var(--bad-text);\n  font-size: var(--t-note);",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestErrorTextIsRedText gives red error text the red of the buttons that
// destroy, which reaches 4.5:1 in the light theme too. Dots, borders, marks
// and fills keep the error color.
func TestErrorTextIsRedText(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".note.error { color: var(--bad-text); }",
		".bbar-text.error { color: var(--bad-text); }",
		".bcard .note.error { color: var(--bad-text); }",
		".llayer.flagged .llayer-state { color: var(--bad-text); }",
		".mpservice > .pline.error { color: var(--bad-text); }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
	// The only text left in --bad is the large mark on a broken button place.
	text := regexp.MustCompile(`(?m)^.*[{;\s]color: var\(--bad\);.*$`).FindAllString(css, -1)
	if len(text) != 1 || !strings.HasPrefix(text[0], ".bplace.broken .bmark {") {
		t.Errorf("app.css colors text with --bad in %q, want only the mark of a broken place", text)
	}
	for _, want := range []string{
		".dot.bad {\n  background: var(--bad);",
		".bplace.flagged {\n  --edge-rest: var(--bad);\n  --edge-hover: var(--bad);\n}",
		".lpart.flagged,\n.lstate-item.flagged {\n  --edge-rest: var(--bad);\n  --edge-hover: var(--bad);\n}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestSmallButtonBorder keeps the small button's border at 3:1 at rest, in
// the muted text color, with hover in the text color so that it still
// differs from rest. A disabled one does not change on hover, and the small
// red text button keeps its transparent border.
func TestSmallButtonBorder(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	rule := regexp.MustCompile(`(?s)\n\.bsmall \{.*?\}`).FindString(css)
	if !strings.Contains(rule, "border: 1px solid var(--text-muted);") {
		t.Errorf(".bsmall %q does not draw its border in --text-muted", rule)
	}
	for _, want := range []string{
		".bsmall:hover { border-color: var(--text); }",
		`.bsmall[aria-disabled="true"]:hover { border-color: var(--text-muted); }`,
		"  border-color: transparent;\n  background: none;\n  color: var(--bad-text);",
		".bsmall.danger:hover { border-color: transparent; color: var(--text); }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestDangerButtonHover keeps the hover of the red answer button readable:
// the fill turns red and the text takes the page's color, never red text on
// the generic gray hover fill; pressed, the red is one step darker. A
// disabled or busy button keeps its look, and the small red text button
// keeps its own hover unchanged.
func TestDangerButtonHover(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".btn.danger:not(:disabled, [aria-disabled=\"true\"], [aria-busy=\"true\"]):hover {\n  --edge: var(--bad-text);\n  --fill: var(--bad-text);\n  color: var(--bg);\n}",
		".btn.danger:not(:disabled, [aria-disabled=\"true\"], [aria-busy=\"true\"]):active {\n  --edge: var(--fill);\n  --fill: color-mix(in srgb, var(--bad-text), var(--accent-ink) var(--step-hover));\n  color: var(--bg);\n}",
		".bsmall.danger:hover { border-color: transparent; color: var(--text); }",
		`.bsmall.danger[aria-disabled="true"]:hover { border-color: transparent; color: var(--bad-text); }`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}
func TestPagesUseNoUnsafeDOM(t *testing.T) {
	for _, name := range textPages {
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		js := page(t, name)
		for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "window.open", "eval(", "new Function", "_blank", "alert(", "confirm(", "prompt("} {
			if strings.Contains(js, bad) {
				t.Errorf("%s uses %s", name, bad)
			}
		}
	}
}

// TestFactoryResetOnTheDefaultsPage keeps the factory reset of the Defaults
// tab as approved in docs/design/defaults.md: a section under the others, a
// question that says what is lost before anything is asked of Commander, and
// the line for the keyboard after a reset.
func TestFactoryResetOnTheDefaultsPage(t *testing.T) {
	js := page(t, "defaults.js")
	for _, want := range []string{
		`section("Factory reset")`,
		`setText(resetIntro, "Erases everything on " + the() + ", including buttons, names, lighting effects, pictures, and backgrounds, and restores its factory settings.");`,
		`return "Factory reset " + the();`,
		`btn("", "bsmall danger", function () {`,
		`setText(resetBtn, resetButton());`,
		`return "Factory reset " + the() + "?";`,
		`return "This erases everything stored on " + the() + ", including what other software put on it. This can't be undone. Commander then stops using " + the() + " until you restore your Commander settings.";`,
		`askOver(askReset(), askResetMore(), resetButton(), resetBtn, function () {`,
		`return The() + " is on factory settings. Commander is not using it.";`,
		`request("factoryReset", "Could not factory reset " + the(), { confirmed: true });`,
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
		t.Errorf("defaults.js names the factoryReset call %d times, want 3: the request from the question and the busy mark of its button", got)
	}
	// The section comes under everything else on the tab.
	for _, want := range []string{
		"failure, foot);",
		"add(resetSec.card, resetIntro, resetRow);",
		"add(node, problem, aboutSec.node, resetSec.node);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js does not add the Factory reset section after the foot of the tab: lacks %s", want)
		}
	}
	// The button is held while Commander is busy, like the others, and the
	// guard against asking twice covers it: the question is not opened
	// while blocked, and every request goes through request(), which
	// refuses while blocked.
	lf := strings.ReplaceAll(js, "\r\n", "\n")
	for _, want := range []string{
		`hold(resetBtn, off && now !== "factoryReset", now === "factoryReset");`,
		"function askOver(text, more, goText, opener, onGo, danger) {\n      if (blocked()) {",
		"function request(name, lead, extra) {\n      if (blocked()) {",
	} {
		if !strings.Contains(lf, want) {
			t.Errorf("defaults.js lacks %q", want)
		}
	}
}

// TestFactoryResetDialog: the question before the factory reset is the ask
// dialog over the window, not a block in the Factory reset card: its first
// sentence is the title, the sentences after it the body, and its button
// that goes on is red as Delete in the delete dialog. The focus starts on
// Cancel and goes back to the card's button when the dialog closes.
func TestFactoryResetDialog(t *testing.T) {
	js := strings.ReplaceAll(page(t, "defaults.js"), "\r\n", "\n")
	for _, want := range []string{
		"askOver(askReset(), askResetMore(), resetButton(), resetBtn, function () {\n        request(\"factoryReset\", \"Could not factory reset \" + the(), { confirmed: true });\n      }, true);",
		"askDlg.open(text, goText, opener, onGo, more, danger);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %s", want)
		}
	}
	for _, gone := range []string{"resetAsk", "sd.asking", "function question(", "function keep(", `"banner ask"`} {
		if strings.Contains(js, gone) {
			t.Errorf("defaults.js still asks in a card: %s", gone)
		}
	}
	games := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		"function open(text, goText, back, onGo, more, danger) {",
		`goBtn.className = danger ? "btn danger" : "btn primary";`,
		`var delBtn = el("button", "btn danger", "Delete");`,
	} {
		if !strings.Contains(games, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	css := page(t, "app.css")
	for _, gone := range []string{".sedit .banner.ask", ".sedit .card > .banner"} {
		if strings.Contains(css, gone) {
			t.Errorf("app.css still styles the questions in the Defaults cards: %s", gone)
		}
	}
}

// TestDefaultsPageKeepsItsOtherTexts keeps the foot note of the Advanced tab
// as it was before the factory reset was added under it.
func TestDefaultsPageKeepsItsOtherTexts(t *testing.T) {
	js := page(t, "defaults.js")
	for _, want := range []string{
		`el("p", "pline", "Pictures and backgrounds aren't part of the default settings.")`,
		`btn("Save as default settings", "linkbtn", function () {`,
		`return kind === "asis" ? notInUse() : onDefaults();`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %q", want)
		}
	}
}

// TestProgressBarIsOnePiece keeps the progress of the work on the keyboard in
// one place: app.js draws the line Commander gives with the state and the bar
// under it, for its dialog. No page draws a bar or words a line of its own.
func TestProgressBarIsOnePiece(t *testing.T) {
	app := page(t, "app.js") + inCreate(t, "work.js")
	for _, want := range []string{
		"function progressLine(idle) {",
		`bar.setAttribute("role", "progressbar");`,
		`bar.setAttribute("aria-labelledby", text.id);`,
		`bar.setAttribute("aria-valuemin", "0");`,
		`bar.setAttribute("aria-valuemax", String(total));`,
		`bar.setAttribute("aria-valuenow", String(done));`,
		// Without a total the bar says nothing about how far it is.
		`bar.removeAttribute("aria-valuenow");`,
		// Work that has not said how far it is gets the bar that only moves.
		`bar.classList.toggle("indeterminate", total === 0);`,
		`fill.style.width = (100 * done / total) + "%";`,
		// The one line with its bar is the dialog's.
		"var workLine = progressLine(WORK_IDLE);",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js and work.js lack %s", want)
		}
	}
	onceIn(t, "state.js", `var p = st && st.phase === "applying" ? st.progress : null;`)
	if got := strings.Count(app, "progressLine("); got != 2 {
		t.Errorf("app.js and work.js name progressLine( %d times, want 2: the function and the dialog", got)
	}
	// The pages no longer get the piece, and none draws a bar itself.
	if strings.Contains(app, "progressLine: progressLine") {
		t.Errorf("app.js and work.js still hand progressLine to a page")
	}
	for _, name := range []string{"buttons/spotmenu.js", "buttons/commands.js", "buttons/page.js", "displaypad.js", "lighting.js", "mixer.js", "screen.js", "defaults.js", "games.js", "lightadv.js", "lightparts.js", "lightpage.js", "mouse.js", "motherboard.js", "everestpic.js", "everestdockpic.js", "everestdock.js", "everest.js", "devicepage.js", "rename.js", "closing.js"} {
		text := page(t, name)
		for _, bad := range []string{"progressLine", "progressbar", `"progress`} {
			if strings.Contains(text, bad) {
				t.Errorf("%s still draws the progress bar: it has %s", name, bad)
			}
		}
	}
	// The lines are made in Go (control.ProgressText) and come with the
	// state: no page repeats them.
	for _, name := range append([]string{"app.js", "buttons/words.js", "displaypad.js", "lighting.js", "mixer.js", "screen.js", "defaults.js", "games.js"}, takenOut...) {
		text := page(t, name)
		for _, line := range []string{"Sending pictures to the KB7", "Saving buttons", "Saving lighting and names", "Restoring default settings:", "Finishing"} {
			if strings.Contains(text, line) {
				t.Errorf("%s words the progress line %q itself", name, line)
			}
		}
	}
}

// TestWorkDialogTexts keeps the texts of the dialog that shows while
// Commander works on the keyboard as approved in docs/design/commander-gui.md.
func TestWorkDialogTexts(t *testing.T) {
	app := page(t, "app.js") + inCreate(t, "work.js")
	for _, want := range []string{
		`return "Working on " + deviceInSentence(id);`,
		`var title = workTitleText(mouse ? activity.mouseWork : "kb7");`,
		`var WORK_IDLE = "One moment";`,
		`var WORK_NOTE = "Keep the keyboard plugged in. This closes when it's done.";`,
		`var WORK_SILENT = "Commander isn't responding.";`,
		`return id ? WORK_SILENT + " It was working on " + deviceInSentence(id) + "." : WORK_SILENT;`,
		// The line with the bar is the one Commander sends, unchanged.
		"var label = p ? p.text : str(idle);",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js and work.js lack %s", want)
		}
	}
	for _, text := range []string{"Working on ", "One moment", "Keep the keyboard plugged in. This closes when it's done.", "Commander isn't responding.", " It was working on "} {
		if got := strings.Count(app, text); got != 1 {
			t.Errorf("app.js and work.js have %q %d times, want 1", text, got)
		}
	}
	// The sentence before it is gone from every page.
	for _, name := range textPages {
		if strings.Contains(page(t, name), "did not report back") {
			t.Errorf("%s still says Commander did not report back", name)
		}
	}
}

// TestWorkDialogHoldsTheWindow keeps the dialog a real modal one: the page
// behind it cannot be clicked or reached with the keyboard, Escape does not
// close it, and it has no button while it shows the work.
func TestWorkDialogHoldsTheWindow(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "work.js")
	for _, want := range []string{
		`var workBox = el("dialog", "work");`,
		"workBox.showModal();",
		"workBox.close();",
		// Escape asks a dialog to close: this one does not listen.
		"workBox.addEventListener(\"cancel\", function (e) {\n    e.preventDefault();\n  });",
		`workBox.setAttribute("closedby", "none");`,
		// Named by its heading, described by the line with the bar.
		`workBox.setAttribute("aria-labelledby", workTitle.id);`,
		`workBox.setAttribute("aria-describedby", workLine.text.id);`,
		`text.setAttribute("aria-live", "polite");`,
		// It has no button, so the focus goes to the dialog itself.
		"workBox.tabIndex = -1;",
		"workBox.focus();",
		// And back to where it was, else to the selected tab.
		"work.back = document.activeElement;",
		`document.getElementById("tab-" + o.tab())`,
		// Ctrl+S does not save behind it.
		"if (workDialog.up()) {\n        return;\n      }\n      saveAll();",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js and work.js lack %s", want)
		}
	}
	box := regexp.MustCompile(`(?s)\n  // The work dialog\n.*?\n  function onAsk`).FindString(app)
	if box == "" {
		t.Fatalf("app.js and work.js have no section for the work dialog")
	}
	// Its only buttons are those of a save that did not reach the KB7,
	// hidden while it shows the work.
	if got := strings.Count(box, `el("button"`); got != 2 {
		t.Errorf("the work dialog has %d buttons, want 2: Try again and Close", got)
	}
	for _, want := range []string{"workActs.hidden = true;", "workActs.hidden = !fail;"} {
		if !strings.Contains(box, want) {
			t.Errorf("the work dialog lacks %s", want)
		}
	}
}

// TestWorkDialogFollowsTheState keeps the dialog from blinking and from
// holding the window for ever: it shows once the work has lasted a moment,
// stays long enough to be seen, goes when the connection to Commander is
// lost, and asks Commander when nothing of it arrives for 20 s.
func TestWorkDialogFollowsTheState(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "work.js")
	for _, want := range []string{
		"var WORK_SHOW_MS = 150;",
		"var WORK_MIN_MS = 400;",
		"var WORK_SILENT_MS = 20000;",
		"var WORK_ALIVE_MS = 5000;",
		"return (working() || reloading() || mouseWorking()) && !work.gaveUp && !activity.lost;",
		"}, WORK_SHOW_MS);",
		"var left = WORK_MIN_MS - (Date.now() - work.shownAt);",
		"waitSilence(WORK_SILENT_MS);",
		"activity.workSilent = workSilentText(workDevice());",
		// A call that fails because the connection is gone lets go of it.
		"if (lostConnection(m.error)) {\n        workDialog.lost();\n      }",
		"activity.lost = true;\n    syncWork();",
		`"bridge: connection closed"`,
		// Every event, also a state that only tells how far the work is.
		"      heard();\n      if (m.event === \"state\"",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js and work.js lack %s", want)
		}
	}
	if got := strings.Count(app, "syncWork();"); got < 5 {
		t.Errorf("app.js and work.js brings the dialog up to date in %d places, want the two kinds of state, the start, a lost connection and the timers", got)
	}
}

// TestWorkDialogWhileReloading keeps the dialog over the page while the KB7
// is away because Commander reloaded its configuration: the state says so
// (control's "reloading"), so the window guesses nothing from a save or from
// a keyboard that is not connected. The dialog has the KB7's title and note,
// and "One moment" for its line: a reload says nothing about how far it is.
// The notice's buttons still follow only the work that is an Apply or for
// the defaults.
func TestWorkDialogWhileReloading(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "work.js") + inCreate(t, "kb7notices.js")
	for _, want := range []string{
		"return (working() || reloading() || mouseWorking()) && !work.gaveUp && !activity.lost;",
		"var off = !!choices.noticeRunning || !!choices.noticeWait || working();",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js and work.js lack %s", want)
		}
	}
	if got := strings.Count(app, "reloading()"); got != 2 {
		t.Errorf("app.js and work.js have reloading() %d times, want 2: the dialog and workDevice", got)
	}
	// The line has a progress only while Applying.
	onceIn(t, "state.js", "return !!state() && state().reloading === true;", `var p = st && st.phase === "applying" ? st.progress : null;`)
}

// TestSidebarListsTheMouse keeps the G703 in the sidebar, from the devices of
// the state and in their order. The G703 is a device module: its name and
// whether it is connected come with the state, and the sidebar draws it as
// every module.
func TestSidebarListsTheMouse(t *testing.T) {
	onceIn(t, "sidebar.js", `return deviceRow(id, deviceName(id), markOf(id));`, `rowOrder.movable("devices", devices.map(function (id) {`)
	if !strings.Contains(page(t, "state.js"), "state().devices") {
		t.Error("state.js lacks state().devices")
	}
	if strings.Contains(page(t, "sidebar.js"), `navItem("g703"`) {
		t.Errorf("sidebar.js makes the G703's sidebar item by hand")
	}
}

// TestMousePageIsRouted keeps the G703's page reachable: its page, its
// editor among the window's editors, and no key recording while it does not
// show.
func TestMousePageIsRouted(t *testing.T) {
	app := page(t, "app.js") + inCreate(t, "mousepage.js")
	for _, want := range []string{
		`page === "g703"`,
		"window.CommanderMouse.create(",
		`"Could not load " + deviceInSentence("g703") + " page."`,
		// The mouse's name: the one given to it, else the product's.
		`label: deviceName(mousePg.id)`,
		`var out = head(deviceName("g703"), mousePg ? mousePg.lead() : "");`,
		"mousePg.stopRecording()",
		"mousePg.refresh()",
		"setWork: setMouseWork",
		"tabBar: tabBar",
		"keys: window.CommanderKeys",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js and mousepage.js lack %s", want)
		}
	}
}

// TestTabBarHelper keeps the tab row the pages are given in step with the
// KB7's: one tab stop, the arrow keys, Home and End.
func TestTabBarHelper(t *testing.T) {
	fn := fnBody(t, inCreate(t, "tabs.js"), "tabs.js", "tabBar", "name, list, selected, onSelect")
	for _, want := range []string{
		`"tab-" + name + "-"`,
		`"tab:" + name + ":"`,
		`setAttribute("role", "tablist")`,
		`setAttribute("role", "tab")`,
		`setAttribute("aria-label", name)`,
		`"aria-selected"`,
		"tabIndex",
		`"ArrowRight"`,
		`"ArrowLeft"`,
		`"Home"`,
		`"End"`,
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("tabBar lacks %s", want)
		}
	}
}

// TestWorkDialogKnowsTheMouse keeps the dialog over the page while a call of
// the mouse page writes to the mouse, with the mouse's two sentences.
func TestWorkDialogKnowsTheMouse(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "work.js")
	for _, want := range []string{
		`var WORK_NOTE_MOUSE = "Keep the mouse turned on. This closes when it's done.";`,
		"return (working() || reloading() || mouseWorking()) && !work.gaveUp && !activity.lost;",
		"function setMouseWork(on, id) {",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js and work.js lack %s", want)
		}
	}
	for _, text := range []string{"Keep the mouse turned on. This closes when it's done."} {
		if got := strings.Count(app, text); got != 1 {
			t.Errorf("app.js and work.js have %q %d times, want 1", text, got)
		}
	}
	box := regexp.MustCompile(`(?s)\n  // The work dialog\n.*?\n  function onAsk`).FindString(app)
	if box == "" {
		t.Fatalf("app.js and work.js have no section for the work dialog")
	}
	// Its buttons are those of a save to the KB7 only (TestOwedSaveDialogWiring).
	if got := strings.Count(box, `el("button"`); got != 2 {
		t.Errorf("the work dialog has %d buttons, want Try again and Close only", got)
	}
	if !strings.Contains(box, `workTitleText(mouse ? activity.mouseWork : "kb7")`) || !strings.Contains(box, "WORK_NOTE_MOUSE") {
		t.Errorf("the work dialog does not use the mouse's texts")
	}
}

// TestMousePageCalls keeps the G703's page on its own three calls, through
// the window's work dialog, and off the KB7's.
func TestMousePageCalls(t *testing.T) {
	js := page(t, "mouse.js")
	for _, want := range []string{
		`"mouse"`,
		`"saveMouse"`,
		`"restoreMouseDefaults"`,
		`device: "g703"`,
		"window.CommanderMouse",
		"oneChord: true",
		"api.setWork(true, DEVICE)",
		"api.setWork(false)",
		"api.tabBar(",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("mouse.js lacks %s", want)
		}
	}
	for _, bad := range []string{`"saveDeviceProfile"`, `"restoreDefaults"`, `"factoryReset"`, `"deviceProfile"`} {
		if strings.Contains(js, bad) {
			t.Errorf("mouse.js calls %s", bad)
		}
	}
}

// jsDot is the middle dot as the pages write it in a script: a backslash,
// then u00b7.
var jsDot = string([]byte{'\\', 'u', '0', '0', 'b', '7'})

// literals counts the string literals of a page that are exactly text.
func literals(t *testing.T, name, text string) int {
	t.Helper()
	n := 0
	for _, lit := range jsStrings(t, name, page(t, name)) {
		if lit == text {
			n++
		}
	}
	return n
}

// onceIn checks that the source of the page name holds each of want once:
// a text that names a device is made where it shows, from its parts and
// the name the device has now (docs/UI-TEXT.md, "A device's name in a
// text"), so the source line that makes it is what is pinned.
func onceIn(t *testing.T, name string, want ...string) {
	t.Helper()
	js := page(t, name)
	for _, w := range want {
		if got := strings.Count(js, w); got != 1 {
			t.Errorf("%s has %s %d times, want 1", name, w, got)
		}
	}
}

// TestMousePageTexts keeps the texts of the G703's page as decided in
// docs/design/g703.md (decision 18), each written once.
func TestMousePageTexts(t *testing.T) {
	js := page(t, "mouse.js")
	// The line under the heading, with the middle dot as the source writes
	// it: as an escape, like app.js.
	for _, want := range []string{
		`"Logitech G703 LIGHTSPEED ` + jsDot + ` wireless mouse"`,
		`" ` + jsDot + ` battery "`,
	} {
		if got := strings.Count(js, want); got != 1 {
			t.Errorf("mouse.js has %s %d times, want 1", want, got)
		}
	}
	for _, text := range []string{
		"Buttons", "Lighting", "Sensitivity", "Defaults",
		"Left click", "Right click", "Wheel click", "Back", "Forward", "DPI button",
		"Mouse button", "Key", "DPI function", "Nothing",
		"DPI up", "DPI down", "Cycle DPI",
		"Record", "Stop", "Press the key or combination",
		"Choose one key. You can combine it with Ctrl, Shift, Alt, or Win.",
		"Set outside Commander",
		"DPI levels", "Default DPI", "Report rate",
		"Restore default settings",
	} {
		if got := literals(t, "mouse.js", text); got != 1 {
			t.Errorf("mouse.js has the text %q %d times, want 1", text, got)
		}
	}
	// The sentences that name the mouse: the() inside a sentence, The() at
	// its start.
	onceIn(t, "mouse.js",
		"return names.inSentence(DEVICE);",
		"return names.atStart(DEVICE);",
		`return The() + " can't store this key.";`,
		`return "Saved to " + the() + ". Your settings work on any PC, even without Commander.";`,
		`return "G HUB is controlling " + the() + ". Close G HUB to use " + the() + " in Commander.";`,
		`return names.bare(DEVICE) + " not connected. " + FIND_IT;`,
		`return "Default settings: what Restore default settings puts back on " + the() + ".";`,
	)
}

// TestMousePageOtherTexts keeps the sentences of the G703's page for what
// goes wrong and for the default settings.
func TestMousePageOtherTexts(t *testing.T) {
	if got := literals(t, "mouse.js", "This replaces the buttons, lighting, and sensitivity settings on "); got != 1 {
		t.Errorf("mouse.js has the question's body %d times, want 1", got)
	}
	onceIn(t, "mouse.js",
		`return "Could not read the profile stored on " + the() + ". Restore the default settings to use " + the() + " in Commander.";`,
		`return The() + " was changed outside Commander since you opened this page. You now see its current settings.";`,
		`return "Could not save. " + The() + " didn't accept the changes. Nothing has been changed.";`,
		`return "Commander saves the default settings right before its first change to " + the() + ".";`,
		// The causes Commander names for a save or a restore that failed
		// (control.mouseRefusals and restoreRefusals say the same).
		`return "Could not save. Commander can't store " + names.possessive(DEVICE) + " default settings. Nothing has been changed.";`,
		`return "The changes are saved on " + the() + ", but " + the() + " isn't using them.";`,
		`return "The default settings are saved on " + the() + ", but " + the() + " isn't using them.";`,
		`return "Could not restore the default settings. Commander can't read " + names.possessive(DEVICE) + " saved default settings.";`,
		// refusalLine, by the codes of control.refusalCode.
		`case "defaultsNotSaved":`, `return defaultsNotSaved();`,
		`case "defaultsUnreadable":`, `return defaultsUnreadable();`,
		`case "notLoaded":`, `return lead === LEAD_RESTORE ? restoreNotLoaded() : notLoaded();`,
		`return "Restore the default settings of " + the() + "?";`,
		`return The() + " has been restored to its default settings.";`,
		`return "Could not read " + the();`,
	)
	js := page(t, "mouse.js")
	// "Saved 30 Nov 2026"
	for _, want := range []string{`"Saved " + `, `"Nov"`} {
		if !strings.Contains(js, want) {
			t.Errorf("mouse.js lacks %s", want)
		}
	}
	// The words the text guide gives for the mouse, not others.
	for _, bad := range []string{"mouse defaults", "Mouse defaults", "DPI steps", "Default step", "polling", "Do not restore", "not found"} {
		for _, lit := range jsStrings(t, "mouse.js", js) {
			if strings.Contains(lit, bad) {
				t.Errorf("mouse.js: %q holds %q", lit, bad)
			}
		}
	}
}

// TestMouseRestoreDialog: the question before the G703's default settings
// are restored is the ask dialog over the window, not a block in the
// Defaults card: its first sentence is the title, the one after it the
// body. Nothing is restored until Restore default settings, the question
// goes when the mouse can no longer be restored, its first button waits
// while Commander writes to the mouse, and the focus goes back to the
// button when the dialog closes, also after a redraw.
func TestMouseRestoreDialog(t *testing.T) {
	js := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	for _, want := range []string{
		`return "Restore the default settings of " + the() + "?";`,
		`return "This replaces the buttons, lighting, and sensitivity settings on " + the() + " with its default settings.";`,
		"if (!off) {\n          askRestore(go);\n        }",
		"askDlg = window.CommanderGames.askDialog(el);",
		"askDlg.node.addEventListener(\"close\", function () {\n          focusKey(\"mp:restore\");\n        });",
		"askDlg.open(askText(), RESTORE, back, function () {\n        restore();\n      }, askMoreText());",
		"if (!pg.info || !found() || pg.away || ghub() || pg.tab !== advanced.id) {\n        askDlg.close();\n        return;\n      }\n      askDlg.hold(writing());",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("mouse.js lacks %s", want)
		}
	}
	for _, gone := range []string{"pg.asking", "mp:ask:", `"banner ask"`, "CANCEL"} {
		if strings.Contains(js, gone) {
			t.Errorf("mouse.js still asks in the Defaults card: %s", gone)
		}
	}
}

// TestMouseLeftAndRightHaveNoChoice keeps Left click and Right click out of
// reach on the page: their row makes no control.
func TestMouseLeftAndRightHaveNoChoice(t *testing.T) {
	js := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	const comment = "// Left click and Right click keep their function: no control is made for them."
	fn := regexp.MustCompile(`(?s)\n    function buttonRow\(i\) \{\n.*?\n    \}\n`).FindString(js)
	if fn == "" {
		t.Fatalf("mouse.js has no function buttonRow(i)")
	}
	at := strings.Index(fn, comment)
	if at < 0 {
		t.Fatalf("buttonRow lacks the comment %q", comment)
	}
	test := regexp.MustCompile(`if \([^\n]*fixed[^\n]*\) \{\n[^}]*return row;`).FindStringIndex(fn[at:])
	if test == nil || test[0] > len(comment)+10 {
		t.Fatalf("buttonRow does not test fixed right after the comment and return the row")
	}
	for _, control := range []string{`"seg"`, `"select"`, `"button"`, `"input"`} {
		if i := strings.Index(fn, control); i >= 0 && i < at+test[1] {
			t.Errorf("buttonRow makes a %s before the test on fixed", control)
		}
	}
}

// TestMousePageHoldsNoDeviceCode keeps the page on plain data: it does not
// know the mouse's memory.
func TestMousePageHoldsNoDeviceCode(t *testing.T) {
	js := page(t, "mouse.js")
	for _, bad := range []string{"crc", "CRC", "feature", "Feature", "HID", "0x81", "0x80", "0x90"} {
		if strings.Contains(js, bad) {
			t.Errorf("mouse.js contains %s", bad)
		}
	}
}

// TestMouseLightingTab keeps the G703's Lighting tab as designed in
// docs/design/g703-lighting.md: between Buttons and Sensitivity, its texts as
// approved and each written once, Breathing included since its write test
// on our mouse.
func TestMouseLightingTab(t *testing.T) {
	js := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	tabs := regexp.MustCompile(`(?s)var TABS = \[(.*?)\];`).FindStringSubmatch(js)
	if tabs == nil {
		t.Fatal("mouse.js has no TABS")
	}
	ids := regexp.MustCompile(`id: "(\w+)"`).FindAllStringSubmatch(tabs[1], -1)
	var got []string
	for _, m := range ids {
		got = append(got, m[1])
	}
	if strings.Join(got, " ") != "buttons lighting pointer" {
		t.Errorf("tabs %v, want buttons lighting pointer", got)
	}
	for _, text := range []string{
		"Logo", "Scroll wheel",
		"Effect", "Off", "One color", "Color cycle", "Breathing",
		"Color", "Speed", "Slow", "Fast", "Brightness",
		"Same as the logo",
		"One cycle every second", "One breath every second",
	} {
		if got := literals(t, "mouse.js", text); got != 1 {
			t.Errorf("mouse.js has the text %q %d times, want 1", text, got)
		}
	}
	onceIn(t, "mouse.js", `return "If Dynamic Lighting is on in Windows, it controls " + names.possessive(DEVICE) + " lighting instead. To turn it off, go to Windows Settings > Personalization > Dynamic Lighting.";`)
	// "One cycle every 8 seconds", "One cycle every second", "One breath
	// every 4 seconds", "One breath every second" and "80%".
	for _, want := range []string{`"One cycle every " + s + " seconds"`, `"One breath every " + s + " seconds"`, `n + "%"`} {
		if !strings.Contains(js, want) {
			t.Errorf("mouse.js lacks %s", want)
		}
	}
	// The speed: whole seconds, a color cycle from 20 to 1 and a breathing
	// from 10 to 1; the brightness 1 to 100, 0 being the effect Off.
	for _, want := range []string{"var CYCLE_SLOW = 20;", "var CYCLE_FAST = 1;", "var BREATH_SLOW = 10;", "var BREATH_FAST = 1;", `slider(pre + "bright:" + i, brightLabel.id, 1, 100,`} {
		if !strings.Contains(js, want) {
			t.Errorf("mouse.js lacks %s", want)
		}
	}
}

// TestMouseLightingWhileStill keeps the two parts of the G703's Lighting tab
// as approved in docs/design/g703-lighting.md ("The lighting right after a
// save, and while lying still"): Mouse in use over the zones, then Mouse
// idle with its explanation, the choices Dimmed, Different lighting and
// Off, Dimmed with a brightness of 1 to 100, and a lighting of its own with
// the zones of the first part and "Same as the logo".
func TestMouseLightingWhileStill(t *testing.T) {
	js := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	for _, text := range []string{
		"Mouse in use", "Mouse idle",
		"Dimmed", "Different lighting",
	} {
		if got := literals(t, "mouse.js", text); got != 1 {
			t.Errorf("mouse.js has the text %q %d times, want 1", text, got)
		}
	}
	onceIn(t, "mouse.js", `return "When " + the() + " is idle, it uses the lighting under " + STILL + ". When you move it, the lighting under " + IN_USE + " comes back. " + The() + " stores both times, so they work without Commander.";`)
	for _, want := range []string{
		`{ kind: "dimmed", label: "Dimmed" }`,
		`{ kind: "own", label: "Different lighting" }`,
		`{ kind: "off", label: EFFECTS[0].label }`,
		`slider("mp:still:dim", lab.id, 1, 100, st.brightness,`,
		`sameLighting(a.lighting, b.lighting) && sameStill(a.still, b.still)`,
		// Since the redesign (docs/design/window-redesign.md, step 4) the two
		// parts are the situation switch of the tools, Mouse in use first, with
		// the three choices beside it while Mouse idle is chosen. A
		// lighting of its own sets the zones of the second part with the
		// cards of the first; Dimmed has a card of its own.
		`[{ id: "use", text: IN_USE }, { id: "still", text: STILL }]`,
		`tools.appendChild(stillKinds());`,
		`return stillOf().kind === "own" && zones("still") ? "still" : "";`,
		`var own = ownCard(part, i);`,
		`var eff = effectCard(part, i);`,
		`dock.appendChild(dimmedCard());`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("mouse.js lacks %s", want)
		}
	}
}

// TestMouseIdleTimes keeps the block about the two idle times on the G703's
// Lighting tab as approved in docs/design/g703-lighting.md ("Idle times"):
// its texts, each written once; the four times and no other; a time the
// mouse holds outside them said in whole minutes or else in seconds and
// offered beside the four; the block right after Mouse idle; and
// the times in the draft, so the tab's Save carries them.
func TestMouseIdleTimes(t *testing.T) {
	js := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	for _, text := range []string{
		"Use idle lighting after",
		"Then turn the lighting off after another",
		"1 minute", "2 minutes", "5 minutes", "10 minutes",
	} {
		if got := literals(t, "mouse.js", text); got != 1 {
			t.Errorf("mouse.js has the text %q %d times, want 1", text, got)
		}
	}
	times := regexp.MustCompile(`(?s)var IDLE_TIMES = \[\n(.*?)\n  \];`).FindStringSubmatch(js)
	if times == nil {
		t.Fatal("mouse.js has no IDLE_TIMES")
	}
	const four = `    { seconds: 60, label: "1 minute" },
    { seconds: 120, label: "2 minutes" },
    { seconds: 300, label: "5 minutes" },
    { seconds: 600, label: "10 minutes" }`
	if times[1] != four {
		t.Errorf("IDLE_TIMES is\n%s\nwant\n%s", times[1], four)
	}
	for _, want := range []string{
		// "4 minutes" for whole minutes, "90 seconds" otherwise.
		`return s / 60 + " minutes";`,
		`return s === 1 ? "1 second" : s + " seconds";`,
		// The time the mouse holds and the one in the draft are choices too.
		`idleChoices(held[c.field], times[c.field])`,
		`{ field: "dimAfter", text: IDLE_DIM, key: "mp:idle:dim" },`,
		`{ field: "offAfter", text: IDLE_OFF, key: "mp:idle:off" }`,
		// A changed time makes the draft differ, so Save is offered.
		`lighting: sameIdle(a.idle, b.idle) && sameLighting(a.lighting, b.lighting) && sameStill(a.still, b.still),`,
		`return a.dimAfter === b.dimAfter && a.offAfter === b.offAfter;`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("mouse.js lacks %s", want)
		}
	}
	// Since the redesign (docs/design/window-redesign.md, step 4) the times
	// are the third card of the dock, "Idle times", the two times over
	// their explanation, in every situation.
	if got := literals(t, "mouse.js", "Idle times"); got != 1 {
		t.Errorf("mouse.js has the text %q %d times, want 1", "Idle times", got)
	}
	fn := regexp.MustCompile(`(?s)\n    function idleCard\(\) \{\n.*?\n    \}\n`).FindString(js)
	h, i, n := strings.Index(fn, `card("mpidle", IDLE_HEAD)`), strings.Index(fn, `idleChoices(`), strings.Index(fn, `ctl.appendChild(el("p", "note", stillNote()));`)
	if h < 0 || i < h || n < i {
		t.Errorf("idleCard is not the heading, the two times, then their explanation")
	}
	if !strings.Contains(js, "dock.appendChild(idleCard());") {
		t.Errorf("the dock of the Lighting tab has no Idle times")
	}
	if strings.Contains(js, "When the mouse lies still") {
		t.Errorf("the idle times have a heading of their own again")
	}
	// The page saves the times with the rest of the draft: it has no call
	// of its own for them.
	if got := strings.Count(js, `saves.send("saveMouse", { device: "g703", profile: sent }, `); got != 1 {
		t.Errorf("mouse.js saves the draft %d times, want 1", got)
	}
}

// TestMouseServiceNotice keeps the G703's page on the notice every device
// shares (service.js, TestServiceNoticeForm): the page makes it with its
// device and puts it on top of the Lighting tab, above the tools, and its
// card on the Advanced tab, under the defaults. A switch
// writes no line into the page's status line, and the page holds no text
// and no call about the service of its own.
func TestMouseServiceNotice(t *testing.T) {
	js := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	inOrder(t, "mouse.js", js, []string{
		`var notice = window.CommanderService ? window.CommanderService.create(api, {`,
		`device: DEVICE,`,
		`var advanced = api.advancedTab(DEVICE, notice, function () {`,
		`return [defaultsCard()];`,
		`if (pg.tab === advanced.id) {`,
		`parts = [advanced.node()];`,
	})
	inOrder(t, "lightingTab", fnBody(t, js, "mouse.js", "lightingTab", ""), []string{
		`var box = notice ? notice.node() : null;`,
		`out.push(box);`,
		// Since the redesign (docs/design/window-redesign.md, step 4): the
		// notice strip above the tools, the stage, the dock, and the line
		// about Windows Dynamic Lighting under the dock.
		`tools.appendChild(sit);`,
		`out.push(picStage(`,
		`out.push(dock);`,
		`out.push(el("p", "note", dynamicLighting()));`,
	})
	fn := fnBody(t, js, "mouse.js", "refresh", "")
	if !strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(fn), "function refresh() {")), "if (notice) {\n        notice.load();") {
		t.Errorf("refresh does not start with reading the service:\n%s", fn)
	}
	for _, bad := range []string{"switchService", `"service"`, "serviceHelp", "LampArray", "Switch the service", "About this service", "logi_lamparray_service", "setTimeout", "mpservice", "SERVICE_", "pg.switching"} {
		if strings.Contains(js, bad) {
			t.Errorf("mouse.js still has %s: a notice of its own", bad)
		}
	}
	// The page gets the naming functions and the state, for the name the user gave the G703.
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	if !strings.Contains(app, "tabBar: tabBar, advancedTab: advancedTab, setWork: setMouseWork, keys: window.CommanderKeys,\n      names: NAMES, problemNotice: notices.problem, refusedNotice: refusedNotice, awayNotice: awayNotice,\n      state: stateNow\n") {
		t.Error("app.js does not hand the G703's page the state")
	}
}

// TestMousePicture keeps the picture of the mouse as built in step 4 of
// docs/design/window-redesign.md: its own file, loaded before the page that
// uses it; a table per model that holds places and no names, so the names
// stay the page's; the G703's six buttons and two lamps; and no markup.
func TestMousePicture(t *testing.T) {
	html := page(t, "index.html")
	if p, m := strings.Index(html, `src="mousepic.js"`), strings.Index(html, `src="mouse.js"`); p < 0 || p > m {
		t.Errorf("index.html does not load mousepic.js before mouse.js")
	}
	pic := strings.ReplaceAll(page(t, "mousepic.js"), "\r\n", "\n")
	table := regexp.MustCompile(`(?s)\n    g703: \{\n.*?\n    \}\n`).FindString(pic)
	if table == "" {
		t.Fatal("mousepic.js has no table for the G703")
	}
	buttons := regexp.MustCompile(`(?s)\n  var SHAPE = \{\n.*?buttons: \[(.*?)\n    \]\n  \};`).FindStringSubmatch(pic)
	lamps := regexp.MustCompile(`(?s)lamps: \[(.*?)\n      \]`).FindStringSubmatch(table)
	if buttons == nil || lamps == nil {
		t.Fatalf("the G703's table has no buttons or no lamps:\n%s", table)
	}
	if n := strings.Count(buttons[1], "\n      {"); n != 6 || !strings.Contains(table, "buttons: SHAPE.buttons,") {
		t.Errorf("the G703's table has %d buttons, want 6", n)
	}
	if n := strings.Count(lamps[1], "\n        {"); n != 2 {
		t.Errorf("the G703's table has %d lamps, want 2", n)
	}
	// The names are the page's: the picture holds none of them.
	for _, lit := range jsStrings(t, "mousepic.js", pic) {
		for _, name := range []string{"Left click", "Right click", "Wheel click", "Back", "Forward", "DPI button", "Logo", "Scroll wheel"} {
			if strings.Contains(lit, name) {
				t.Errorf("mousepic.js: %q holds the name %q", lit, name)
			}
		}
	}
	for _, bad := range []string{`setAttribute("style"`, "cssText", "innerHTML"} {
		if strings.Contains(pic, bad) {
			t.Errorf("mousepic.js contains %s", bad)
		}
	}
	js := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	for _, want := range []string{
		"var MODEL = PIC ? PIC.MODELS[DEVICE] : null;",
		// The effects as tiles in the order of the KB7's: One color first,
		// Off last.
		`var TILE_ORDER = ["color", "cycle", "breathing", "off"];`,
		// Every part on the picture is a button of its summary, which the
		// keyboard reaches.
		`return kit.part({ key: "mp:part:" + key,`,
		`var row = partRow("b" + i, BUTTON_NAMES[i],`,
		`node: partRow("l" + n, name, lampSummary(n),`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("mouse.js lacks %s", want)
		}
	}
}

// TestBreathingSpeedText keeps the KB7's breathing speed said in words: "One
// breath every 4 seconds", and "One breath every second" for 1.
func TestBreathingSpeedText(t *testing.T) {
	js := page(t, "lighting.js")
	for _, want := range []string{`"One breath every second"`, `"One breath every " + s.period + " seconds"`} {
		if !strings.Contains(js, want) {
			t.Errorf("lighting.js lacks %s", want)
		}
	}
}

// TestStatusLightIsSwitched keeps the glossary's verb for a status light: a
// key or a button switches it on or off, it never "flips".
func TestStatusLightIsSwitched(t *testing.T) {
	for file, want := range map[string]string{
		"buttons/words.js": `name: "Turn a status light on or off"`,
		"lighting.js":      `el("p", "note", "Press the key or keys that should turn this status light on and off.")`,
	} {
		js := page(t, file)
		if !strings.Contains(js, want) {
			t.Errorf("%s lacks %s", file, want)
		}
		if strings.Contains(js, `"Flips`) || strings.Contains(js, " flip this") {
			t.Errorf("%s still says the status light flips", file)
		}
	}
	js := page(t, "lighting.js")
	if strings.Contains(js, "only a screen button flips it") {
		t.Error("lighting.js still says a screen button flips a status light")
	}
	if got := strings.Count(js, "None. Only a screen button can turn it on or off."); got != 2 {
		t.Errorf("lighting.js has the no-key line %d times, want 2", got)
	}
}

// TestSettingsTabShowsItsProblem keeps the problem mark on a Settings tab
// whose cards hold an error note: the sidebar's triangle in its class, the
// note's own words for hover and a screen reader, and no new sentence.
func TestSettingsTabShowsItsProblem(t *testing.T) {
	js := inCreate(t, "tabs.js")
	for _, want := range []string{
		`var mark = el("span", "nav-mark alert tab-mark");`,
		`mark.appendChild(triangleMark("tab-" + name + "-" + t.id));`,
		"mark.setAttribute(\"aria-hidden\", \"true\");\n        mark.appendChild(triangleMark(\"tab-\" + name + \"-\" + t.id));\n        mark.title = t.problem;",
		`b.appendChild(el("span", "sr-only", " " + t.problem));`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("tabs.js lacks %s", want)
		}
	}
	onceIn(t, "settings/page.js", "return { id: t.id, label: t.label, problem: api.requests.problemIn(blocks[t.id]) };")
	requests := page(t, "requests.js")
	for _, want := range []string{
		"if (line && c.contains(line)) {",
		"if (found || !n || !n.error || !n.text) {",
	} {
		if !strings.Contains(requests, want) {
			t.Errorf("requests.js lacks %s", want)
		}
	}
	if !strings.Contains(page(t, "app.css"), ".tab .nav-mark.tab-mark {") {
		t.Error("app.css lacks the tab's problem mark")
	}
}

// TestAskDialogFocusNameAndBackdrop keeps the question dialog's focus ring
// after a mouse click opened it, a plugin's name wrapped and
// whole on hover, and a click on the backdrop that is Cancel.
func TestAskDialogFocusNameAndBackdrop(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".gdialog .btn:focus {\n  outline: none;\n  --ring: var(--focus);\n}",
		".field.plugin > .row:has(> .plugin-name) { flex-wrap: nowrap; }",
		".field.plugin > .row > .plugin-name {\n  flex: 0 1 auto;\n  min-width: 0;\n  overflow-wrap: anywhere;\n}",
		".field.plugin > .row:has(> .plugin-name) > .toggle { flex: none; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
	js := inCreate(t, "settings/plugins.js")
	if !strings.Contains(js, "var pname = el(\"span\", \"plugin-name\", name);\n      pname.title = name;") {
		t.Error("settings/plugins.js: a plugin's name has no title with its full name")
	}
	games := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		"downOnBackdrop = onBackdrop(e);",
		"if (downOnBackdrop && onBackdrop(e)) {\n        dlg.close();\n      }",
	} {
		if !strings.Contains(games, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
}

// TestRemoveStatusLightSaysWhatOnHover keeps the name of the status light's
// Remove button on hover too, as the service notice's buttons have it.
func TestRemoveStatusLightSaysWhatOnHover(t *testing.T) {
	js := strings.ReplaceAll(page(t, "lighting.js"), "\r\n", "\n")
	want := "    removeStateBtn.setAttribute(\"aria-label\", \"Remove this status light\");\n    removeStateBtn.title = \"Remove this status light\";"
	if !strings.Contains(js, want) {
		t.Errorf("lighting.js lacks %s", want)
	}
}

// TestControlEdgesReach3To1 keeps the edge of every control and state mark
// at the muted text color at rest (3:1 in both themes, as measured), and the
// text color on hover where the control has one.
func TestControlEdgesReach3To1(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".chip {\n  --cut: 9px;\n  --fill-rest: var(--bg-raised);\n  --edge-rest: var(--text-muted);",
		// The hover edge of every control without a state of its own.
		".bplace {\n  --edge-hover: var(--text);\n  --ink-hover: var(--text);\n  --layer: var(--text);\n  --fill: var(--fill-rest);\n  --edge: var(--edge-rest);",
		"  --edge: var(--edge-hover);\n  color: var(--ink-hover);",
		"  height: 24px;\n  border: 1px solid var(--text-muted);\n  border-radius: 12px;",
		".toggle:hover .track { border-color: var(--text); }",
		"  flex-wrap: wrap;\n  border: 1px solid var(--text-muted);",
		".seg button + button { border-left: 1px solid var(--text-muted); }",
		".btn {\n  --cut: 11px;\n  --fill-rest: var(--line);\n  --edge-rest: var(--text-muted);",
		"  justify-content: center;\n  --fill-rest: var(--bg-sunk);\n  --edge-rest: var(--text-muted);\n  --ink-rest: var(--text);\n  border: 1px solid var(--edge);",
		".binput:hover { border-color: var(--text); }",
		".bcap {\n  --cut: 7px;\n  --edge: var(--text-muted);",
		"  padding-right: var(--s2);\n  --fill-rest: var(--bg-sunk);\n  --edge-rest: var(--text-muted);\n  --ink-rest: var(--text);\n  border: 1px solid var(--edge);",
		"  height: 10px;\n  border: 1px solid var(--text-muted);\n  border-radius: 50%;",
		"  padding: var(--s2) var(--s2) var(--s3);\n  --fill-rest: var(--bg-sunk);\n  --edge-rest: var(--text-muted);\n  --ink-rest: var(--text-muted);\n  border: 1px solid var(--edge);",
		".lcolor:hover { border-color: var(--text); }",
		"  padding: var(--s1) var(--s3);\n  --fill-rest: var(--bg-sunk);\n  --edge-rest: var(--text-muted);\n  --ink-rest: var(--text);\n  border: 1px solid var(--edge);",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestSelectedControlKeepsItsEdgeOnHover keeps the selected edge of a
// selected chip while the pointer is over it: the hover edge is for the
// others. Its fill takes the hover and pressed steps toward its ink.
func TestSelectedControlKeepsItsEdgeOnHover(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	want := ".chip[aria-pressed=\"true\"] {\n  --fill-rest: var(--accent);\n  --edge-rest: var(--link-on-glow);\n  --edge-hover: var(--link-on-glow);\n  --ink-rest: var(--accent-ink);\n  --ink-hover: var(--accent-ink);\n  --layer: var(--accent-ink);\n  --edge-n: 2;\n}"
	if !strings.Contains(css, want) {
		t.Errorf("app.css lacks %s", want)
	}
	if strings.Contains(css, "button.chip[aria-pressed=\"true\"]:hover") {
		t.Error("app.css keeps a hover rule of its own for the selected chip")
	}
}

// TestOneSetOfStateRules keeps one set of state rules for the controls:
// hover and pressed mix the layer color into the fill by one step and a
// further step in the same direction, a disabled or busy control does not
// react, a disabled control is faded unless it is selected, and the
// selected tint has its own, larger steps on the light theme.
func TestOneSetOfStateRules(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		"  --step-hover: 8%;\n  --step-press: 14%;\n  --step-hover-on: 8%;\n  --step-press-on: 14%;\n  --dim: 0.45;",
		"  --fill: color-mix(in srgb, var(--fill-rest), var(--layer) var(--step-hover));",
		"  --fill: color-mix(in srgb, var(--fill-rest), var(--layer) var(--step-press));",
		":is(button.chip, .btn, .ltile, .lstate-item, .bplace):not(:disabled, [aria-disabled=\"true\"], [aria-busy=\"true\"]):active,",
		".lpart:has(> button.lpart-name:not(:disabled):hover) {",
		"  --layer: var(--accent);\n  --step-hover: var(--step-hover-on);\n  --step-press: var(--step-press-on);",
		".btn.primary {\n  --fill-rest: var(--accent);\n  --edge-rest: var(--link-on-glow);\n  --edge-hover: color-mix(in srgb, var(--link-on-glow), var(--layer) var(--step-hover));\n  --ink-rest: var(--accent-ink);\n  --ink-hover: var(--accent-ink);\n  --layer: var(--accent-ink);\n}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
	if n := strings.Count(css, "--step-hover-on: 14%;\n"); n != 2 {
		t.Errorf("app.css sets the light selected tint's hover step %d times, want 2 (both light blocks)", n)
	}
	// No hover look of its own for a disabled control any more.
	for _, bad := range []string{
		"[aria-disabled=\"true\"]:not([aria-busy=\"true\"]):hover { --edge",
		".btn[aria-busy=\"true\"]:hover",
		".ltile:disabled:not(.on):hover",
		".btn.primary:hover",
	} {
		if strings.Contains(css, bad) {
			t.Errorf("app.css keeps %s", bad)
		}
	}
	// A picture on a button place is never faded or tinted; the place
	// shows a line inside its edge instead.
	if !strings.Contains(css, ".bplace:not(.empty, [aria-pressed=\"true\"], .here):is(:hover, :active)::after {\n  content: \"\";\n  position: absolute;\n  inset: 0;\n  box-shadow: inset 0 0 0 1px var(--bg-raised);") {
		t.Error("app.css lacks the line inside the edge of a place with a picture")
	}
	if regexp.MustCompile(`\.bplace[^{]*img[^{]*\{[^}]*(opacity|filter)`).MatchString(css) {
		t.Error("app.css fades or tints the picture on a button place")
	}
}

// TestCutCornerEdgeAndSelectedEdge keeps the one method of the cut corner
// (an edge closed along the diagonal, drawn by borders and gradients, never
// a clip-path, with the focus ring in its shape) on every element that has
// one, and the selected edge as one 2px edge in the link color on the
// chips, the effect tiles and the key states.
func TestCutCornerEdgeAndSelectedEdge(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".chip,\n.btn,\n.bcap,\n.work {\n  --edge-n: 1;",
		".chip::before,\n.btn::before,\n.bcap::before,\n.work::before,\n.chip::after,\n.btn::after {",
		"  border-image: linear-gradient(315deg,",
		".chip:focus-visible,\n.btn:focus-visible {\n  outline: none;\n  --ring: var(--focus);\n}",
		".chip[aria-pressed=\"true\"] {\n  --fill-rest: var(--accent);\n  --edge-rest: var(--link-on-glow);",
		".ltile.on::after,\n.lstate-item.on::after,\n.lpart.on::after {",
		".lstate-item.on.flagged::after,\n.lpart.on.flagged::after { border-color: var(--bad); }",
		// Windows high contrast keeps the edge, the diagonal, the selected
		// edge and the focus ring, in the system's colors.
		"@media (forced-colors: active) {\n  .chip,\n  .btn,\n  .bcap,\n  .work { --edge: CanvasText !important; }",
		"  .chip[aria-pressed=\"true\"] { --edge: Highlight !important; }",
		"  .gdialog .btn:focus { --ring: Highlight !important; }",
		"  .btn::after { forced-color-adjust: none; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
	if n := strings.Count(css, "  border: 2px solid var(--link-on-glow);"); n != 1 {
		t.Errorf("app.css draws %d selected edges of 2px in the link color, want 1 (one rule for tiles, key states and lighting parts)", n)
	}
	// The old accent outline of a selected place is gone, also on an
	// empty place or one with an error.
	if strings.Contains(css, ".bplace[aria-pressed=\"true\"] {\n  outline:") {
		t.Error("app.css keeps the old outline of a selected place")
	}
	// The only cut corner left to a clip-path is the progress bar's fill,
	// which has no edge.
	if n := strings.Count(css, "clip-path: polygon("); n != 1 {
		t.Errorf("app.css has %d clip-path polygons, want 1 (the progress bar)", n)
	}
	// The dialog keeps the position the browser gives it in the top layer.
	shared := regexp.MustCompile(`(?s)\n\.chip,\n\.btn,\n\.bcap,\n\.work \{.*?\n\}`).FindString(css)
	if strings.Contains(shared, "position:") {
		t.Errorf("the cut corner's rule %q sets a position, which the dialog must not get", shared)
	}
}

// TestDisabledControlEdgeStaysOnHover keeps the edge of a disabled field
// or color box at rest while the pointer is over it.
func TestDisabledControlEdgeStaysOnHover(t *testing.T) {
	css := page(t, "app.css")
	for _, sel := range []string{".binput", ".lcolor"} {
		want := sel + ":disabled:hover { border-color: var(--text-muted); }"
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestTabFocusRingOutside keeps the tabs' focus ring outside the label, so
// it cuts no letter of the first or the last tab.
func TestTabFocusRingOutside(t *testing.T) {
	css := page(t, "app.css")
	if !strings.Contains(css, ".tab:focus-visible { outline-offset: 2px; }") {
		t.Error("app.css: the tab's focus ring is not outside its label")
	}
}

// TestSaveErrorClearOfTheSaveBar keeps a failed save's first error line in
// view above the save bar on every page, as all of them save through the bar:
// scrolled to, with a margin measured from the bar, after the page is drawn.
func TestSaveErrorClearOfTheSaveBar(t *testing.T) {
	js := inCreate(t, "unsaved.js")
	for _, want := range []string{
		"      render();\n      if (failed) {\n        showErrorLine(failed.panel || failed.ed.node || main);\n      }",
		`var line = firstShownError(within) || shownNotice(within);`,
		`within.querySelectorAll(".mpproblem, .banner")`,
		`within.querySelectorAll(".note.error:not([hidden])")`,
		`return n.getClientRects().length > 0;`,
		`return inPanel[0] || shown[0] || null;`,
		"measureBar();\n    line.scrollIntoView({ block: \"nearest\" });",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("unsaved.js lacks %s", want)
		}
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	if !strings.Contains(page(t, "savebar.css"), ".main > :not([hidden]):not(.savebar):has(~ .savebar:not([hidden])):not(:has(~ :not([hidden]):not(.savebar))) { margin-bottom: var(--s4); }") {
		t.Error("savebar.css lacks the room between every page and the save bar")
	}
	if strings.Contains(css, "/* Room between the dock and the save bar") {
		t.Error("app.css keeps a room of its own for one page")
	}
	light := page(t, "lighting.js")
	if strings.Contains(light, "showFirstErrorLine") {
		t.Error("lighting.js keeps a scroll of its own")
	}
	if strings.Contains(light, "list of key states") {
		t.Error("lighting.js still calls status lights key states")
	}
	if !strings.Contains(css, ".mpproblem,\n.banner { scroll-margin-top: var(--s4); }") {
		t.Error("app.css lacks the room above a notice that is scrolled to")
	}
}

func TestTileNamesStayInside(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	if !strings.Contains(css, ".ltile-name {\n  overflow: hidden;\n  text-overflow: ellipsis;\n}") {
		t.Error("app.css: the name of a tile can run out of it")
	}
	for _, name := range []string{"lightparts.js", "lighting.js", "lightadv.js"} {
		if js := page(t, name); strings.Count(js, `"ltile-name"`) != 1 || !strings.Contains(js, "name.title = ") {
			t.Errorf("%s: a tile's name is not in its title", name)
		}
	}
}

func TestMotherboardPageAfterAChangeOfState(t *testing.T) {
	js := strings.ReplaceAll(page(t, "motherboard.js"), "\r\n", "\n")
	for _, want := range []string{
		"if (held() || (pg.waits && connected && !pg.connected)) {\n        pg.note = \"\";",
		"function draw() {\n      renewNote();",
		"if (again && again.disabled) {\n        again = node.querySelector('[data-key=\"' + DEVICE + \":zone:\" + selected().id + '\"]');",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("motherboard.js lacks %s", want)
		}
	}
}

// TestLightingStageAndDock keeps the KB7's Lighting tab as built in step 2 of
// docs/design/window-redesign.md: the tools, the stage and the dock in that
// order, the advanced view in the dock's place, the texts of the design, and
// a dock that fills the page's height only where the window has the room.
func TestLightingStageAndDock(t *testing.T) {
	js := strings.ReplaceAll(page(t, "lighting.js"), "\r\n", "\n")
	for _, want := range []string{
		// The order of the page, which is also the order of the focus.
		"add(tools, sitSeg, pickNote, noSimple, viewSeg);",
		"add(strip, brightHead, brightRow, keepRow);",
		"add(stage, board, strip);",
		"add(simpleBox, partsCard.node, effectCard.node, ownCard.node, statesCard.node, stateCard);",
		"add(dock, notSet, simpleBox, advBox, storedCard.node);",
		"add(work, tools, stage, advReason, previewNote, wholeErr, storedErr, dock);",
		// The texts the design adds.
		`segBtn("Commander running", function () {`,
		`segBtn("Commander closed", function () {`,
		`card("lparts", "Lighting")`,
		`card("lshows", "Lighting")`,
		`n === 1 ? "1 color" : n + " colors"`,
		`s.states.length > 3 ? s.states.length + " status lights" : stNames.join(", ")`,
		`hlAll ? "Everywhere" : (hlKeys.length === 0 ? "No keys yet" : "")`,
		// The extras keep their names, on a switch.
		`makePart("ripple", "Ripple when a key is pressed", function () {`,
		`makePart("highlight", "Highlight keys", function () {`,
		`makePart("states", "Status lights", function () {`,
		// What destroys is the small red text.
		`smallBtn("Remove lighting", "danger")`,
		`smallBtn("Remove", "danger")`,
		// A failed save shows the part its line is about.
		"showFirstError();",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("lighting.js lacks %s", want)
		}
	}
	// The page shows a situation and a part; neither is saved.
	for _, bad := range []string{"situation: ed.situation", "part: ed.part", "args.situation", "args.part"} {
		if strings.Contains(js, bad) {
			t.Errorf("lighting.js sends %s to Commander", bad)
		}
	}
	css := strings.ReplaceAll(page(t, "app.css")+page(t, "dock.css"), "\r\n", "\n")
	for _, want := range []string{
		".main > .tabpanel:has(> .ledit),\n.ledit,\n.ledit > .lwork {\n  flex: 1 0 auto;",
		"@media (min-height: 950px) {\n  @container dock (width >= 55em) {\n    .ldock.lfill {\n      flex: 1 1 0;",
		".lsimple { display: contents; }",
		"@container dock (width < 55em) {\n  .ldock { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css and dock.css lack %q", want)
		}
	}
	// The list of status lights scrolls inside its card.
	list := regexp.MustCompile(`(?s)\n\.lstates \{.*?\}`).FindString(css)
	for _, want := range []string{"overflow-y: auto;", "max-height: 300px;"} {
		if !strings.Contains(list, want) {
			t.Errorf(".lstates %q lacks %s", list, want)
		}
	}
	// Tiles and rows have the corner of the scale; no button is a pill.
	for _, sel := range []string{".lpart", ".ltile", ".lstate-item"} {
		rule := regexp.MustCompile(`(?s)\n` + regexp.QuoteMeta(sel) + ` \{.*?\}`).FindString(css)
		if !strings.Contains(rule, "border-radius: var(--r-tile);") {
			t.Errorf("%s %q does not take its corner from the scale", sel, rule)
		}
	}
}

// TestLightingAdvancedStageAndDock keeps the Advanced view of the KB7's
// Lighting tab as built in step 3 of docs/design/window-redesign.md: three
// cards of the dock in the simple view's places, the texts of the design,
// none of the removed marks, and the layer list scrolling inside its card.
func TestLightingAdvancedStageAndDock(t *testing.T) {
	js := strings.ReplaceAll(page(t, "lightadv.js"), "\r\n", "\n")
	for _, want := range []string{
		// The cards, in the order of the focus.
		"add(node, listSec, effSec, detail);",
		"add(listSec, listHeadRow, list, listFoot);",
		"add(listFoot, addBtn, clearBtn);",
		"add(effSec, effHead, tiles, whereSlot);",
		"add(detailHeadRow, detailHead, detailRemove);",
		// The texts the design adds or changes.
		`el("span", "note ltop", "Top first")`,
		`topFirst.title = "The top layer covers the ones below it. Drag a layer, or select it and use its arrows, to change the order.";`,
		`fixed: "Highlight keys"`,
		`var SETTING_LABELS = { color: "Color", colors: "Colors", toggle: "Key" };`,
		`var SLIDER_ENDS = { speed: ["Slow", "Fast"], length: ["Short", "Long"] };`,
		`var COLOR_NAMES = { state: "Color while the status light is on" };`,
		`(flagged ? "Needs a fix" : "")`,
		`(spec && spec.needsKeys ? "No keys yet" : "Everywhere")`,
		// A new layer's kind is chosen on the tiles.
		`tiles.setAttribute("aria-label", "Effect of the new layer");`,
		// What destroys is the small red text.
		`smallBtn("Remove lighting", "danger")`,
		`smallBtn("Remove", "danger")`,
		// Both ways of reordering stay.
		`li.draggable = true;`,
		`smallBtn(String.fromCharCode(0x2191), "bicon")`,
		`smallBtn(String.fromCharCode(0x2193), "bicon")`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("lightadv.js lacks %s", want)
		}
	}
	for _, bad := range []string{`"Use default"`, `"Required"`, `"Default"`, `"Keys in one color"`, `"Color while on."`, "str(st.help)", "addSel"} {
		if strings.Contains(js, bad) {
			t.Errorf("lightadv.js still has %s", bad)
		}
	}
	css := strings.ReplaceAll(page(t, "app.css")+page(t, "dock.css"), "\r\n", "\n")
	for _, want := range []string{
		".ladv,\n.ladv-stack { display: contents; }",
		"    .ldock.lfill .lstatelist,\n    .ldock.lfill .llist {",
		"    .ldock.lfill .lstates,\n    .ldock.lfill .llayers {",
		"  .lparts,\n  .llist,\n  .lsec.lwide { grid-column: 1 / -1; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css and dock.css lack %q", want)
		}
	}
	list := regexp.MustCompile(`(?s)\n\.llayers \{.*?\}`).FindString(css)
	for _, want := range []string{"overflow-y: auto;", "max-height: 300px;"} {
		if !strings.Contains(list, want) {
			t.Errorf(".llayers %q lacks %s", list, want)
		}
	}
	for _, bad := range []string{".lreq", ".ldef-tag", ".ladv { max-width"} {
		if strings.Contains(css, bad) {
			t.Errorf("app.css still has %s", bad)
		}
	}
}

// TestMouseLeadHasTheBattery keeps the battery in the line under the heading
// when Commander knows it, in Commander's words for the level
// (battery.LevelText), and the line without it otherwise. The window never
// words the level itself.
func TestMouseLeadHasTheBattery(t *testing.T) {
	js := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	fn := regexp.MustCompile(`(?s)\n  function leadLine\(info\) \{\n.*?\n  \}\n`).FindString(js)
	if fn == "" {
		t.Fatalf("mouse.js has no function leadLine(info)")
	}
	for _, want := range []string{`" ` + jsDot + ` battery " + info.batteryText;`, `typeof info.batteryText === "string" && info.batteryText`, "return LEAD;"} {
		if !strings.Contains(fn, want) {
			t.Errorf("leadLine lacks %s", want)
		}
	}
	for _, name := range textPages {
		if strings.Contains(page(t, name), "charging") {
			t.Errorf("%s words the charging itself", name)
		}
	}
}

// TestPagesLeaveTheProgressToTheDialog keeps a line from showing twice: the
// Advanced tab no longer has a busy line of its own, which would repeat the
// heading of the dialog, and the Lighting tab keeps the line after a save
// that says where it goes, without a bar.
func TestPagesLeaveTheProgressToTheDialog(t *testing.T) {
	js := page(t, "defaults.js")
	for _, bad := range []string{"Working on the KB7", "WORKING", "working.node", "sworking"} {
		if strings.Contains(js, bad) {
			t.Errorf("defaults.js still has %s", bad)
		}
	}
	if !strings.Contains(js, "add(aboutSec.card, toRow, rest,") {
		t.Errorf("defaults.js keeps room between the card and its first button")
	}
	for name, lines := range map[string][2]string{
		"lighting.js": {`lines.push("Saving to " + devNames.inSentence("kb7"));`, "bar.appendChild(barText);"},
	} {
		text := page(t, name)
		for _, want := range lines {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %s", name, want)
			}
		}
		for _, bad := range []string{"putting.node", "putting.want", "PUTTING"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s still has %s", name, bad)
			}
		}
	}
}

// TestProgressDoesNotReadThePagesAgain keeps a state that only tells how far
// the work is, up to ten a second, from making every tab ask Commander for
// its data again: the title, the sidebar's status and the dialog are drawn,
// nothing else.
func TestProgressDoesNotReadThePagesAgain(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		"if (!readAll && before === withoutProgress(stateNow())) {",
		"renderTop();\n      drawNavStatus();\n      syncWork();\n      return;",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	onceIn(t, "state.js", "function withoutProgress(st) {", `if (k !== "progress" && k !== "status") {`, `return k === "battery" ? undefined : v;`)
	quiet := regexp.MustCompile(`(?s)if \(!readAll && before === withoutProgress\(stateNow\(\)\)\) \{.*?\}`).FindString(app)
	for _, bad := range []string{"refresh", "render()"} {
		if strings.Contains(quiet, bad) {
			t.Errorf("a state that only carries progress still does %s: %q", bad, quiet)
		}
	}
}

// TestTitleBarStatusIsNotSelectable keeps the status in the title bar from
// being selected by dragging over it, and leaves the rest of the window as it
// is: the rule is on that element only.
func TestTitleBarStatusIsNotSelectable(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	rule := regexp.MustCompile(`(?s)\n\.runstate \{.*?\}`).FindString(css)
	if !strings.Contains(rule, "user-select: none;") {
		t.Errorf(".runstate %q can be selected", rule)
	}
	if n := strings.Count(css, "user-select:"); n != 1 {
		t.Errorf("app.css sets user-select %d times, want once, on .runstate", n)
	}
	if !strings.Contains(page(t, "index.html"), `<div class="runstate sr-only" role="status">`) {
		t.Error("index.html has no title bar status of class runstate")
	}
}

// TestProgressBarLook keeps the bar in Commander's look in both themes (the
// accent color on a track in the line color, the cut corner of the
// buttons) and keeps its animation to users who have not asked Windows for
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
		t.Errorf(".progress-fill %q is not in the accent color", fill)
	}
	// The colors are the tokens both themes set: none of its own.
	for _, sel := range []string{".progress", ".progress-text", ".progress-bar", ".progress-fill"} {
		if strings.Contains(rule(sel), "#") {
			t.Errorf("%s has a color of its own: %q", sel, rule(sel))
		}
	}
	// No room is kept for a bar that does not show: it is in the dialog only.
	for _, bad := range []string{".progress-bar.off", ".bbar .progress", ".sedit > .progress", "visibility: hidden;"} {
		if strings.Contains(css, bad) {
			t.Errorf("app.css still has %s", bad)
		}
	}
	if text := rule(".progress-text"); strings.Contains(text, "min-height") {
		t.Errorf(".progress-text %q keeps room for an empty line", text)
	}
	// Every animation of the page is the bar's or the dialog's, inside the
	// media query.
	motion := regexp.MustCompile(`(?s)@media \(prefers-reduced-motion: no-preference\) \{\n  \.progress-fill \{.*?\n\}\n`).FindString(css)
	for _, want := range []string{"transition: width", ".progress-bar.indeterminate .progress-fill {", "animation: progress-slide"} {
		if !strings.Contains(motion, want) {
			t.Errorf("the motion of the progress bar %q lacks %s", motion, want)
		}
	}
	if !strings.Contains(css, "@keyframes progress-slide {") {
		t.Errorf("app.css lacks the keyframes of the progress bar")
	}
}

// TestWorkDialogLook keeps the dialog in Commander's look in both themes: the
// page behind it dimmed and blurred, a small box with the cut corner and the
// heading in capitals in the heading font, and no fade for users who asked
// Windows for less motion.
func TestWorkDialogLook(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	rule := func(sel string) string {
		return regexp.MustCompile(`(?s)\n` + regexp.QuoteMeta(sel) + ` \{.*?\}`).FindString(css)
	}
	back := rule(".work::backdrop")
	for _, want := range []string{"backdrop-filter: blur(", "background: color-mix(in srgb, var(--bg) "} {
		if !strings.Contains(back, want) {
			t.Errorf(".work::backdrop %q lacks %s", back, want)
		}
	}
	// The dim does not lean on the blur: it is the background.
	if strings.Index(back, "background:") > strings.Index(back, "backdrop-filter:") {
		t.Errorf(".work::backdrop %q sets the blur before the dim", back)
	}
	box := regexp.MustCompile(`(?s)\n\.work \{\n  --cut: .*?\}`).FindString(css)
	for _, want := range []string{"width: min(", "color: var(--text);", "border: 0;", "--cut: 16px;", "--edge: var(--line);", "--fill: var(--bg-raised);"} {
		if !strings.Contains(box, want) {
			t.Errorf(".work %q lacks %s", box, want)
		}
	}
	if !strings.Contains(css, ".bcap,\n.work {\n  --edge-n: 1;") || !strings.Contains(css, ".work::before,\n.chip::after,") {
		t.Errorf("app.css does not give the dialog the cut corner")
	}
	// The heading is a card heading: the system face on the scale, in
	// ordinary letters.
	title := rule(".work-title")
	for _, want := range []string{"var(--t-head)", "var(--sans)"} {
		if !strings.Contains(title, want) {
			t.Errorf(".work-title %q lacks %s", title, want)
		}
	}
	for _, bad := range []string{"var(--display)", "text-transform"} {
		if strings.Contains(title, bad) {
			t.Errorf(".work-title %q still has %s", title, bad)
		}
	}
	if note := rule(".work-note"); !strings.Contains(note, "color: var(--text-muted);") {
		t.Errorf(".work-note %q is not muted", note)
	}
	if bar := rule(".work .progress"); !strings.Contains(bar, "max-width: none;") {
		t.Errorf(".work .progress %q does not give the bar the width of the dialog", bar)
	}
	// The colors are the tokens both themes set: none of its own.
	for _, sel := range []string{".work", ".work::backdrop", ".work::before", ".work::after", ".work-title", ".work-note"} {
		if strings.Contains(rule(sel), "#") {
			t.Errorf("%s has a color of its own: %q", sel, rule(sel))
		}
	}
	// The dialog fades in only where motion is welcome; with less motion it
	// is there at once and the bar that only moves stands still.
	motion := regexp.MustCompile(`(?s)@media \(prefers-reduced-motion: no-preference\) \{\n  \.progress-fill \{.*?\n\}\n`).FindString(css)
	if !strings.Contains(motion, "  .work[open],\n  .work[open]::backdrop { animation: work-in ") {
		t.Errorf("the motion rules %q lack the fade of the dialog", motion)
	}
	if got := strings.Count(css, "animation:"); got != 3 {
		t.Errorf("app.css has %d animations, want 3: the progress bar, the fade of the dialog and the pulse of a sidebar mark", got)
	}
	if got := strings.Count(motion, "animation:"); got != 2 {
		t.Errorf("%d animations are kept to users who want motion, want both", got)
	}
	if !strings.Contains(css, "@keyframes work-in {") {
		t.Errorf("app.css lacks the keyframes of the dialog")
	}
	if still := rule(".progress-bar.indeterminate .progress-fill"); !strings.Contains(still, "width: 100%;") {
		t.Errorf("the bar that only moves %q does not stand still without motion", still)
	}
}

// forbiddenWords are the words docs/UI-TEXT.md replaced: no text a user
// reads may use them again. The same list guards the Go side, in
// internal/control.
var forbiddenWords = []string{
	"Commander profiles",
	"keyboard defaults",
	"Keyboard defaults",
	"Put Commander profiles back",
	"Apply buttons",
	"Buttons applied",
	"Putting the",
	"factory layout",
	"Do not restore",
	"Do not reset",
	"Keep the defaults",
	"No newer version was found",
	"Writing buttons",
	"Writing lighting",
	"as it left the factory",
	"leave it alone",
	"leaves the KB7 alone",
	"the loop is not running",
	"go back on the KB7",
	// The third round of texts (2026-12-01).
	"loop ended unexpectedly",
	"uploaded",
	"Uploading",
	"never changed this keyboard",
	"saved as the defaults",
	"save the default settings. Nothing",
	"old Commander was put back",
	"mouse defaults could not be saved",
	"it is left alone",
	"already on the keyboard",
	"before using the keyboard",
	"way to put the layouts",
}

// forbiddenAllowed are string literals of the pages that hold a forbidden
// word and are not read by a user, by page. Each needs a reason. It is
// empty: no literal of the pages needs one today.
var forbiddenAllowed = map[string]map[string]string{}

// TestPagesAvoidTheOldWords keeps the words the text guide replaced out of
// the window: no string literal of a page holds one. Comments are not
// texts and are not looked at.
func TestPagesAvoidTheOldWords(t *testing.T) {
	for _, name := range textPages {
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		for _, lit := range jsStrings(t, name, page(t, name)) {
			for _, word := range forbiddenWords {
				if !strings.Contains(lit, word) {
					continue
				}
				if _, ok := forbiddenAllowed[name][lit]; ok {
					continue
				}
				t.Errorf("%s: %q holds %q, which docs/UI-TEXT.md replaced", name, lit, word)
			}
		}
	}
	html := regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(page(t, "index.html"), "")
	for _, word := range forbiddenWords {
		if strings.Contains(html, word) {
			t.Errorf("index.html holds %q, which docs/UI-TEXT.md replaced", word)
		}
	}
}

// TestJSStringsFindsTheTexts checks the reader of string literals on the
// pages: it finds texts that are known to be there, and none it does not
// know of in a comment or a regular expression.
func TestJSStringsFindsTheTexts(t *testing.T) {
	src := "var a = \"one\"; // \"not two\"\n" +
		"/* 'not three' */ var b = 'four\\'s';\n" +
		"var c = x / 2 + y / 3; var d = /\"[a-z]\"/.test(e);\n" +
		"function f() { return /'/.test(g) ? \"five\" : `six`; }\n"
	got := strings.Join(jsStrings(t, "sample", src), "|")
	if want := "one|four's|five|six"; got != want {
		t.Errorf("jsStrings = %q, want %q", got, want)
	}
	app := jsStrings(t, "kb7notices.js", page(t, "kb7notices.js"))
	found := false
	for _, lit := range app {
		if lit == "Restore Commander settings" {
			found = true
		}
	}
	if !found {
		t.Errorf("jsStrings does not find the button Restore Commander settings in kb7notices.js")
	}
}

// jsStrings returns the string literals of the script src, with their
// escapes taken away: quoted with ", ' or `. Comments and regular
// expression literals are skipped. A literal in quotes that runs over a
// line end means the reader lost its place, which fails the test.
func jsStrings(t *testing.T, name, src string) []string {
	t.Helper()
	var out []string
	prev := byte(0) // the last character outside spaces, comments and literals
	word := ""      // the word that ends at prev, when prev ends one
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			if j := strings.IndexByte(src[i:], '\n'); j >= 0 {
				i += j
			} else {
				i = len(src)
			}
			continue
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			if j := strings.Index(src[i+2:], "*/"); j >= 0 {
				i += j + 4
			} else {
				i = len(src)
			}
			continue
		case c == '"' || c == '\'' || c == '`':
			var b strings.Builder
			j := i + 1
			for j < len(src) && src[j] != c {
				if src[j] == '\\' && j+1 < len(src) {
					b.WriteByte(src[j+1])
					j += 2
					continue
				}
				b.WriteByte(src[j])
				j++
			}
			lit := b.String()
			if c != '`' && strings.ContainsAny(lit, "\r\n") {
				t.Fatalf("%s: a string literal runs over a line end near byte %d", name, i)
			}
			out = append(out, lit)
			i, prev, word = j+1, c, ""
			continue
		case c == '/' && regexStart(prev, word):
			j, class := i+1, false
		scan:
			for j < len(src) && src[j] != '\n' {
				switch {
				case src[j] == '\\':
					j++
				case src[j] == '[':
					class = true
				case src[j] == ']':
					class = false
				case src[j] == '/' && !class:
					break scan
				}
				j++
			}
			i, prev, word = j+1, '/', ""
			continue
		}
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
		case identByte(c):
			if i > 0 && identByte(src[i-1]) {
				word += string(c)
			} else {
				word = string(c)
			}
			prev = c
		default:
			prev, word = c, ""
		}
		i++
	}
	return out
}

// identByte says whether c can be part of a name or a number.
func identByte(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// regexStart says whether a / after prev, the word that ends there, starts
// a regular expression rather than a division.
func regexStart(prev byte, word string) bool {
	switch word {
	case "return", "typeof", "case", "in", "of", "delete", "void", "throw", "new", "else", "do":
		return true
	}
	if word != "" {
		return false
	}
	return prev == 0 || strings.IndexByte("(,=:[!&|?{};+-*%<>~^", prev) >= 0
}

// TestStepHelpTexts keeps the texts that say what each kind of step does,
// shown on hover over a step's name and over its choice in the menu of Add
// step, each written once.
func TestStepHelpTexts(t *testing.T) {
	for _, text := range []string{
		"Presses a key or a key combination, as if you typed it.",
		"Waits this long before the next step.",
		"Starts a program. Arguments are extra options for the program. You can leave them empty.",
		"Opens a website in your browser, a file in its usual program, or a folder in File Explorer.",
		"Switches your devices to another game profile.",
	} {
		if got := literals(t, "buttons/words.js", text); got != 1 {
			t.Errorf("buttons/words.js has the text %q %d times, want 1", text, got)
		}
	}
}
