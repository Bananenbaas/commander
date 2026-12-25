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
	`"Brightness"`,
	`"The brightness of the 12 screens. This applies to all game profiles."`,
	`"Lock screen picture"`,
	`"Shown across all 12 screens while Windows is locked. Without a picture, the screens are black. This applies to all game profiles."`,
	`"Choose picture"`,
	`"Remove picture"`,
	`"No picture chosen yet."`,
}

// padNamed are the DisplayPad's texts that name it, as approved in
// docs/design/displaypad.md, each made where it shows with the name the
// DisplayPad has now (docs/UI-TEXT.md, "A device's name in a text"): the
// product's name with "the", a name the user gave bare. Their parts are
// the only literals around the name.
var padNamed = []string{
	`return names.inSentence(DEVICE);`,
	// The banner joins these two; the sidebar's popover shows them apart.
	`return ["Base Camp is controlling " + n.inSentence(DEVICE) + ".", "Close Base Camp to use " + n.inSentence(DEVICE) + " in Commander."];`,
	// The loop marks the pictures failed only when the DisplayPad did not
	// answer: the window's one sentence for that (noAnswerText) is the reason.
	`return "Could not send the pictures to " + the() + ". " + noAnswer(DEVICE);`,
	// Approved 2026-12-02: a game profile without buttons of its own; desk
	// is the default profile's name.
	`return "This profile has no buttons yet. Until you add one, " + names.inSentence(DEVICE) + " shows " + desk + "'s buttons.";`,
}

// TestPadServiceNotice keeps the DisplayPad's page on the notice every
// device shares (service.js, TestServiceNoticeForm): the page makes it with
// its device, shows it only while Commander or Base Camp has the
// DisplayPad, says the service has taken the DisplayPad while Base Camp has
// it, and puts it on top of every tab but Advanced, which has the card. The
// banner about Base Camp never shows beside a notice or a card that says the
// service runs, nor while a switch runs or settles. The page holds no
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
		`if (pad().baseCamp && notice && (notice.running() || notice.busy())) {`,
		`line = "";`,
		`var tabs = advanced.tabs(TABS);`,
		`pg.tab = TABS[0].id;`,
		`kids.push(api.tabBar(DEVICE, tabs, pg.tab, function (id) {`,
		`var box = notice && pg.tab !== advanced.id ? notice.node() : null;`,
		`parts.push(box);`,
		`var refusal = api.refusedNotice(DEVICE);`,
		`parts.push(refusal);`,
		`if (pg.tab === advanced.id) {`,
		`parts.push(advanced.node());`,
		`} else if (pg.tab === "screen") {`,
		`parts.push(screenPanel);`,
		`parts.push(chips);`,
		`parts.push(buttonsPanel);`,
		`replaceKeeping(panel, parts);`,
		`kids.push(panel);`,
	})
	// The banner's other uses stay.
	inOrder(t, "bannerLine", fnBody(t, js, "displaypad.js", "bannerLine", ""), []string{
		`if (p.baseCamp) {`, `return baseCampLines(names).join(" ");`, `if (api.refusedNotice(DEVICE)) {`, `if (p.picturesFailed) {`, `return picturesFailed();`, `return p.connected ? "" : api.notConnected(DEVICE);`,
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
// buttons in docs/design/switching-game-profiles.md): the device's name as
// it is now, a dot, and what the row says. What a row means, behind its
// "?" (approved 2026-12-08), names the device as docs/UI-TEXT.md says ("A
// device's name in a text").
var gameDeviceRows = []string{
	`var PAD_DESKTOP = "Uses Desktop's buttons";`,
	`var PAD_DESKTOP_NONE = "Uses Desktop's buttons (none yet)";`,
	`var PAD_OWN = "Uses this profile's buttons";`,
	`var G703_ROW = "Not affected";`,
	`return names.bare(row.id) + " ` + jsDot + ` " + namedDesktop(ROWS[row.kind], def);`,
	`return names.atStart("displaypad") + " shows this profile's buttons when the profile is active.";`,
	`return "This profile has no " + names.bare("displaypad") + " buttons, so " + names.inSentence("displaypad") + " shows " + def + "'s.";`,
	`return names.atStart("g703") + " keeps its current settings when this profile is active.";`,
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
		`var ROWS = { "own": PAD_OWN, "desktop": PAD_DESKTOP, "desktop-none": PAD_DESKTOP_NONE, "g703": G703_ROW };`,
		`var padRows = { "own": true, "desktop": true, "desktop-none": true };`,
		`var pad = desktop ? "own" : res && res.displaypad;`,
		`if (listed("displaypad") && padRows.hasOwnProperty(pad)) {`,
		`out.push({ id: "displaypad", kind: pad });`,
		`if (listed("g703")) {`,
		`out.push({ id: "g703", kind: "g703" });`,
		`return { name: names.bare(row.id), text: rowText(row, def), help: rowHelp(row, def) };`,
		`var row = el("div", "row gdevice");`,
		`row.appendChild(el("span", "gdevice-name", r.name));`,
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
	// No literal of games.js names one of these devices: their names come
	// from the naming functions.
	for _, lit := range jsStrings(t, "games.js", js) {
		if !isText(lit) {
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
		`return noneOwn(games()[0].name);`,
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
	for _, want := range append(append([]string{}, padTexts...), padNamed...) {
		if !strings.Contains(js, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
	// The sidebar's popover takes the two sentences about Base Camp as a
	// function of the naming functions.
	if !strings.Contains(js, "window.CommanderHeld[DEVICE] = baseCampLines;") {
		t.Error("displaypad.js does not give the sidebar its sentences about Base Camp")
	}
	// The reason of pictures that failed is the window's sentence for a
	// device that isn't responding, not a copy of it.
	if !strings.Contains(js, "noAnswer = api.noAnswer;") || strings.Contains(js, `isn't responding."`) || strings.Contains(js, "The reason is in the log.") {
		t.Error("displaypad.js does not take the reason of pictures that failed from api.noAnswer")
	}
	if !strings.Contains(page(t, "app.js"), "names: NAMES, noAnswer: noAnswerText,") {
		t.Error("app.js does not give a device page noAnswerText")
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
	// The parts around the DisplayPad's name in its texts.
	for _, s := range padNamed {
		for _, part := range jsStrings(t, "padNamed", s) {
			allowed[part] = true
		}
	}
	// The KB7's texts the page reuses, as the design says, and the words of
	// the sidebar and the game profiles.
	for _, s := range []string{
		"Buttons", "Screen", "Choosing", "Picture: ", "Could not use this file", "Could not save",
		"Could not save: ", "The reason is unknown",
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
		`var SHAPE = { id: DEVICE, columns: 6, rows: 2, ratio: 1, pages: [1], missing: [], can: { value: true } };`, `places: 12, gridClass: "pad",`,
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
		"buttons: window.CommanderOldButtons ? window.CommanderButtons : window.CommanderButtonPage",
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
