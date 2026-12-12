// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
	"unicode"
)

// padTexts are the DisplayPad's own texts, as approved in
// docs/design/displaypad.md.
var padTexts = []string{
	`"Mountain DisplayPad ` + jsDot + ` 12 buttons with a screen each"`,
	// The banner joins these two; the sidebar's popover shows them apart.
	`"Base Camp is running and controls the DisplayPad."`,
	`"Close Base Camp to use the DisplayPad here."`,
	`"DisplayPad not connected."`,
	`"Brightness"`,
	`"The brightness of the 12 screens. This applies to all game profiles."`,
	`"Lock screen picture"`,
	`"Shown over all 12 screens while Windows is locked. Without a picture they are black."`,
	`"Choose picture"`,
	`"Remove picture"`,
	`"No picture chosen yet."`,
	`"Saved. It goes to the DisplayPad when it is connected."`,
	`"Could not send the pictures to the DisplayPad. The reason is in the log."`,
	// Approved 2026-12-02: a game profile without buttons of its own.
	`"This profile has no buttons yet. The DisplayPad shows Desktop's buttons while it's active."`,
}

// TestPadServiceNotice keeps the DisplayPad's page on the notice every
// device shares (service.js, TestServiceNoticeForm): the page makes it with
// its device, shows it only while Commander or Base Camp has the
// DisplayPad, says the service has taken the DisplayPad while Base Camp has
// it, and puts it on top of every tab. The banner about Base Camp never
// shows beside it, in any case and while a switch runs. The page holds no
// text and no call about the service of its own.
func TestPadServiceNotice(t *testing.T) {
	js := strings.ReplaceAll(page(t, "displaypad.js"), "\r\n", "\n")
	inOrder(t, "displaypad.js", js, []string{
		`var notice = window.CommanderService ? window.CommanderService.create(api, {`,
		`device: DEVICE,`,
		`return !!(p.connected || p.baseCamp);`,
		`return !!pad().baseCamp;`,
	})
	inOrder(t, "draw", fnBody(t, js, "displaypad.js", "draw", ""), []string{
		`var line = bannerLine();`,
		`var box = notice ? notice.node() : null;`,
		`if (line === BASE_CAMP && (box || (notice && notice.switching()))) {`,
		`line = "";`,
		`kids.push(api.tabBar(DEVICE, TABS, pg.tab, function (id) {`,
		`var panel = el("div", "tabpanel");`,
		`panel.appendChild(box);`,
		`if (pg.tab === "screen") {`,
		`panel.appendChild(screenPanel);`,
		`panel.appendChild(chips);`,
		`kids.push(panel);`,
	})
	// The banner's other uses stay.
	inOrder(t, "bannerLine", fnBody(t, js, "displaypad.js", "bannerLine", ""), []string{
		`if (p.baseCamp) {`, `return BASE_CAMP;`, `if (p.picturesFailed) {`, `return PICTURES_FAILED;`, `return p.connected ? "" : NOT_CONNECTED;`,
	})
	// The service is read when the page is made and refreshed.
	if !strings.Contains(js, "    draw();\n    if (notice) {\n      notice.load();\n    }\n") {
		t.Error("displaypad.js does not read the service when the page is made")
	}
	fn := fnBody(t, js, "displaypad.js", "refresh", "")
	if !strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(fn), "function refresh() {")), "if (notice) {\n        notice.load();") {
		t.Errorf("refresh does not start with reading the service:\n%s", fn)
	}
	for _, bad := range []string{"switchService", `"service"`, "serviceHelp", "Mountain's", "Switch the service", "About this service", "BaseCampService", "BaseCamp.Service", "runas", "mpservice", "SERVICE_", "padNamed"} {
		if strings.Contains(js, bad) {
			t.Errorf("displaypad.js still has %s: a notice of its own", bad)
		}
	}
}

// gameDeviceRows are the rows under the places rows on a game profile's page, as
// approved on 2026-12-02 (the one for Desktop without
// buttons in docs/design/switching-game-profiles.md).
var gameDeviceRows = []string{
	`"DisplayPad ` + jsDot + ` Uses Desktop's buttons"`,
	`"DisplayPad ` + jsDot + ` Uses Desktop's buttons (none yet)"`,
	`"DisplayPad ` + jsDot + ` Uses this profile's buttons"`,
	`"G703 ` + jsDot + ` Not affected"`,
	// What a row means, behind its "?" (approved 2026-12-08).
	`"The DisplayPad shows this profile's buttons when the profile is active."`,
	`"This profile has no DisplayPad buttons, so the DisplayPad shows Desktop's."`,
	`"The G703 keeps its current settings when this profile is active."`,
}

// TestGameProfileDeviceRows: the DisplayPad's row for every game profile,
// Desktop's saying its own buttons (Desktop always shows its own), the
// G703's for every one, each only while the sidebar lists the device, as
// plain rows in the style of the rows above them.
func TestGameProfileDeviceRows(t *testing.T) {
	js := page(t, "games.js")
	for _, want := range gameDeviceRows {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	for _, want := range []string{
		`var padRows = { "own": PAD_OWN, "desktop": PAD_DESKTOP, "desktop-none": PAD_DESKTOP_NONE };`,
		`var pad = desktop ? "own" : res && res.displaypad;`,
		`if (listed("displaypad") && padRows.hasOwnProperty(pad)) {`,
		`if (listed("g703")) {`,
		`var row = el("div", "row gdevice");`,
		`row.appendChild(el("span", "gdevice-name", r.text.slice(0, at)));`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	// No new controls: the rows are text only.
	rows := js[strings.Index(js, "function deviceRows("):strings.Index(js, "function namedDesktop(")]
	for _, control := range []string{`"select"`, `"button"`, `"input"`} {
		if strings.Contains(rows, control) {
			t.Errorf("the device rows make a %s", control)
		}
	}
	app := page(t, "app.js")
	// The rows ask the sidebar: a device whose module is off is not in it.
	for _, want := range []string{"listed: listed", "function listed(id) {"} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %q", want)
		}
	}
	// Every literal of games.js that names one of these devices is one of
	// the approved rows.
	allowed := map[string]bool{}
	for _, s := range gameDeviceRows {
		allowed[strings.ReplaceAll(strings.Trim(s, `"`), jsDot, "u00b7")] = true
	}
	for _, lit := range jsStrings(t, "games.js", js) {
		if !isText(lit) || allowed[lit] {
			continue
		}
		if strings.Contains(lit, "DisplayPad") || strings.Contains(lit, "G703") {
			t.Errorf("games.js says %q, which is not an approved text", lit)
		}
	}
}

// TestDisplayPadNoteWithoutOwnButtons: the note shows under the grid of a
// game profile other than Desktop that has no buttons saved, through the
// editor's line for the device.
func TestDisplayPadNoteWithoutOwnButtons(t *testing.T) {
	js := page(t, "displaypad.js")
	for _, want := range []string{
		"line: function (res, profile) {",
		`if (profile === "desktop" || !none) {`,
		`return desk === "Desktop" ? NONE_OWN : NONE_OWN.split("Desktop").join(desk);`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
	buttons := page(t, "buttons.js")
	for _, want := range []string{
		`line: typeof d.line === "function" ? d.line : null`,
		"var line = ready && dev.line ? str(dev.line(ed.saved, ed.profile)) : \"\";",
		"toolsText.appendChild(devLine);",
	} {
		if !strings.Contains(buttons, want) {
			t.Errorf("buttons.js lacks %s", want)
		}
	}
}

func TestDisplayPadPageTexts(t *testing.T) {
	js := page(t, "displaypad.js")
	for _, want := range padTexts {
		if !strings.Contains(js, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
	for _, want := range []string{`{ id: "buttons", label: "Buttons" }`, `{ id: "screen", label: "Screen" }`} {
		if !strings.Contains(js, want) {
			t.Errorf("displaypad.js lacks the tab %s", want)
		}
	}
}

// TestDisplayPadSaysOnlyApprovedTexts keeps every sentence and label of the
// DisplayPad page to the design's table and the KB7 texts it reuses.
func TestDisplayPadSaysOnlyApprovedTexts(t *testing.T) {
	allowed := map[string]bool{}
	for _, s := range padTexts {
		// The reader of literals keeps an escape without its backslash.
		allowed[strings.ReplaceAll(strings.Trim(s, `"`), jsDot, "u00b7")] = true
	}
	// The KB7's texts the page reuses, as the design says, and the words of
	// the sidebar and the game profiles.
	for _, s := range []string{
		"Buttons", "Screen", "Choosing", "Picture: ", "Could not use this file", "Could not save",
		"Could not save: ", "Commander did not say why", "Could not read the configuration folder",
		"Desktop", "Game profile", "Game profiles", " %",
			// What joins the banner's two sentences.
			" ",
		// Not shown: how the page tells an error line by its start, and
		// the keys the lock picture's preview answers.
		"Could not",
		"ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown",
	} {
		allowed[s] = true
	}
	for _, lit := range jsStrings(t, "displaypad.js", page(t, "displaypad.js")) {
		if !isText(lit) || allowed[lit] {
			continue
		}
		t.Errorf("displaypad.js says %q, which is not an approved text", lit)
	}
}

// isText tells a text a user reads from an id, a class, a key or a call
// name: it starts with a capital or a space.
func isText(s string) bool {
	if s == "" || strings.ContainsAny(s, "\\/[]{}#=") {
		return false
	}
	r := []rune(s)[0]
	return unicode.IsUpper(r) || r == ' '
}

// TestDisplayPadUsesTheButtonsEditor keeps one button editor for both
// devices: the page makes the KB7's with the DisplayPad's one page of
// twelve places in two rows of six, and copies none of it.
func TestDisplayPadUsesTheButtonsEditor(t *testing.T) {
	js := page(t, "displaypad.js")
	for _, want := range []string{
		"api.buttons.create({",
		`id: DEVICE, columns: 6, places: 12, pages: [1], gridClass: "pad",`,
		`kind: "lock"`,
		`api.call("saveDisplayPad", sent)`,
		"window.CommanderPages[DEVICE] = { create: create };",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
	for _, copied := range []string{"Add step", "Record keys", "Hold while pressed", "renderButton"} {
		if strings.Contains(js, copied) {
			t.Errorf("displaypad.js copies %q of the Buttons tab", copied)
		}
	}
	buttons := page(t, "buttons.js")
	for _, want := range []string{
		"var dev = deviceOf(api.device);",
		`api.call("deviceProfile", { device: dev.id, profile: profile })`,
		"device: dev.id, profile: ed.profile, version: ed.saved.version, buttons: sent",
		`{ button: look, device: dev.id }`,
		"pageChips.hidden = dev.pages.length < 2;",
	} {
		if !strings.Contains(buttons, want) {
			t.Errorf("buttons.js lacks %s", want)
		}
	}
	css := page(t, "app.css")
	for _, want := range []string{".bgrid.pad { grid-template-columns: repeat(6, 88px); }", ".bgrid.pad .bplace { aspect-ratio: 1 / 1; }"} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestSidebarListsTheDisplayPad: the DisplayPad is a device module, so the
// sidebar draws it from the state like every module: its name and whether
// it is connected come with the state and decide its row and mark, and its
// page is the one displaypad.js registers.
func TestSidebarListsTheDisplayPad(t *testing.T) {
	app := page(t, "app.js")
	for _, want := range []string{
		`kids.push(deviceRow(str(d.id), deviceName(str(d.id)), moduleMark(d)));`,
		`} else if (moduleOf(page) && listed(page)) {`,
		"modulePgs[id] = pages[id].create(pageApi());",
		`label: m ? str(m.name) : id`,
		"pg.stopRecording();",
		"buttons: window.CommanderButtons || null",
		"var out = head(name, pg.lead());",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	// No device module is named in app.js.
	for _, named := range []string{`"displaypad"`, `"DisplayPad"`, "padListed", "padPg"} {
		if strings.Contains(app, named) {
			t.Errorf("app.js still names %s", named)
		}
	}
	// Under the KB7; the G703 is a module too and comes before it by its
	// order, which control pins.
	if strings.Index(app, `kids.push(deviceRow(str(d.id)`) < strings.Index(app, `kids.push(deviceRow("kb7"`) {
		t.Errorf("app.js lists the device modules before the KB7")
	}
	html := page(t, "index.html")
	d := strings.Index(html, `src="displaypad.js"`)
	if d < strings.Index(html, `src="buttons.js"`) || d > strings.Index(html, `src="app.js"`) {
		t.Errorf("index.html does not load displaypad.js after buttons.js and before app.js")
	}
}
