// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"strings"
	"testing"
	"unicode"

	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

// padTexts are the DisplayPad's own texts, as approved in
// docs/design/displaypad.md.
var padTexts = []string{
	`"Mountain DisplayPad ` + jsDot + ` 12 buttons with a screen each"`,
	`"Base Camp is running and controls the DisplayPad. Close Base Camp to use the DisplayPad here."`,
	`"DisplayPad not connected."`,
	`"Brightness"`,
	`"The brightness of the twelve screens. This applies to all game profiles."`,
	`"Lock screen picture"`,
	`"Shown over all twelve screens while Windows is locked. Without a picture they are black."`,
	`"Choose picture"`,
	`"Remove picture"`,
	`"No picture chosen yet."`,
	`"Saved. It goes to the DisplayPad when it is connected."`,
	`"Could not send the pictures to the DisplayPad. The reason is in the log."`,
	// Approved 2026-12-02: a game profile without buttons of its own.
	`"This profile has no buttons yet. The DisplayPad shows Desktop's buttons while it's active."`,
}

// padServiceTexts are the texts about the Base Camp service on the
// DisplayPad's page, as approved in docs/design/displaypad.md ("The Base
// Camp service"). "DisplayPad" in them is the device's name as Commander
// shows it, and {service} the service's name the service call answers,
// from the table of internal/winsvc (padServiceNamed).
var padServiceTexts = []string{
	"The Base Camp service ({service}) is running. It came with Mountain Base Camp and also talks to the DisplayPad, so buttons and pictures can fail.",
	"Switch the service off",
	"Windows asks for permission. The service stops and no longer starts with Windows. You need it only to use Base Camp.",
	"The Base Camp service is off. Commander has the DisplayPad to itself.",
	"The service could not be switched off. Nothing was changed.",
	"The Base Camp service ({service}) is switched off.",
	"Switch the service back on",
	"The Base Camp service is on again and starts with Windows.",
	"The service could not be switched back on. Nothing was changed.",
	"About this service",
	// The one notice while the service has the DisplayPad, and what the
	// "?" says on hover (2026-12-08).
	"The Base Camp service ({service}) is running and controls the DisplayPad. Switch it off to use the DisplayPad here.",
	"{note} Click to read more.",
}

// padServiceNamed are the two standing texts as approved, with the name of
// the service users find in services.msc.
var padServiceNamed = map[string]string{
	"The Base Camp service ({service}) is running. It came with Mountain Base Camp and also talks to the DisplayPad, so buttons and pictures can fail.": "The Base Camp service (BaseCampService) is running. It came with Mountain Base Camp and also talks to the DisplayPad, so buttons and pictures can fail.",
	"The Base Camp service ({service}) is switched off.": "The Base Camp service (BaseCampService) is switched off.",
}

// TestPadServiceTexts keeps the texts about the Base Camp service, each
// written once, and the two standing texts with the name the table gives:
// the service call answers the table's Display, which the page puts in
// place of {service}.
func TestPadServiceTexts(t *testing.T) {
	for _, text := range padServiceTexts {
		if got := literals(t, "displaypad.js", text); got != 1 {
			t.Errorf("displaypad.js has the text %q %d times, want 1", text, got)
		}
	}
	svc, ok := winsvc.ForDevice("displaypad")
	if !ok {
		t.Fatal("the DisplayPad has no service in the table")
	}
	for text, want := range padServiceNamed {
		if got := strings.ReplaceAll(text, "{service}", svc.Display); got != want {
			t.Errorf("%q with the table's name is %q, want %q", text, got, want)
		}
	}
	js := strings.ReplaceAll(page(t, "displaypad.js"), "\r\n", "\n")
	for _, want := range []string{
		`return name ? text.split("{service}").join(name) : text.split(" ({service})").join("");`,
		`var name = ok ? str(res.service) : "";`,
		`pg.serviceName = name;`,
		`box.appendChild(serviceText(serviceNamed(padNamed(taken ? SERVICE_CONTROLS : SERVICE_RUNNING))));`,
		`box.appendChild(serviceText(serviceNamed(SERVICE_IS_OFF)));`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
}

// TestPadServiceHelp keeps the "?" of the notice in both states: a small
// square button after the text and before the switch, named and titled
// "About this service", whose click makes only the serviceHelp call with
// the device. Commander opens the address of its table (internal/control,
// serviceHelp); the page names no address.
func TestPadServiceHelp(t *testing.T) {
	js := strings.ReplaceAll(page(t, "displaypad.js"), "\r\n", "\n")
	fn := regexp.MustCompile(`(?s)\n    function helpButton\(key, note\) \{\n.*?\n    \}\n`).FindString(js)
	if fn == "" {
		t.Fatal("displaypad.js has no function helpButton(key, note)")
	}
	for _, want := range []string{
		`var b = el("button", "bsmall bicon", "?");`,
		`b.type = "button";`,
		`b.title = note ? SERVICE_MORE.split("{note}").join(note) : SERVICE_HELP;`,
		`b.setAttribute("aria-label", SERVICE_HELP);`,
		`api.call("serviceHelp", { device: "displaypad" }).then(null, function () {});`,
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("helpButton lacks %s", want)
		}
	}
	for name, order := range map[string][]string{
		"serviceNote": {
			`var row = el("div", "row");`,
			`row.appendChild(helpButton("displaypad:service:help"`,
			`row.appendChild(serviceButton("bsmall", SERVICE_OFF, "displaypad:service:off", false));`,
			`box.appendChild(serviceText(serviceNamed(padNamed(taken ? SERVICE_CONTROLS : SERVICE_RUNNING))));`,
			`box.appendChild(row);`,
		},
		"serviceOffLine": {
			`var row = el("div", "row");`,
			`row.appendChild(helpButton("displaypad:service:help"`,
			`row.appendChild(serviceButton("bsmall", SERVICE_ON, "displaypad:service:on", true));`,
			`box.appendChild(serviceText(serviceNamed(SERVICE_IS_OFF)));`,
			`box.appendChild(row);`,
		},
	} {
		body := regexp.MustCompile(`(?s)\n    function ` + name + `\(\) \{\n.*?\n    \}\n`).FindString(js)
		at := 0
		for _, want := range order {
			i := strings.Index(body[at:], want)
			if i < 0 {
				t.Fatalf("%s lacks %s after the parts before it", name, want)
			}
			at += i + len(want)
		}
	}
	for want, n := range map[string]int{
		`api.call("serviceHelp", { device: "displaypad" })`: 1,
		`helpButton(`:  3, // the function and the two states
		`SERVICE_HELP`: 3,
	} {
		if got := strings.Count(js, want); got != n {
			t.Errorf("displaypad.js has %s %d times, want %d", want, got, n)
		}
	}
	for _, bad := range []string{"vendor-services", "github.com", "https://"} {
		if strings.Contains(js, bad) {
			t.Errorf("displaypad.js contains %s", bad)
		}
	}
}

// TestPadServiceOnThePage keeps where the service shows on the DisplayPad's
// page and what each state shows, as on the G703's Lighting tab: on top of
// every tab, before the tab's own content, the note with its button and
// the sentence under it while the service runs; in the same place one slim
// line with the way back while it is switched off; nothing otherwise, and
// nothing while the DisplayPad is not connected (unless Base Camp has it).
// The lines after a switch are the page's status line under the tabs.
func TestPadServiceOnThePage(t *testing.T) {
	js := strings.ReplaceAll(page(t, "displaypad.js"), "\r\n", "\n")
	fn := regexp.MustCompile(`(?s)\n    function draw\(\) \{\n.*?\n    \}\n`).FindString(js)
	if fn == "" {
		t.Fatal("displaypad.js has no function draw()")
	}
	order := []string{
		`kids.push(api.tabBar(DEVICE, TABS, pg.tab, function (id) {`,
		`var panel = el("div", "tabpanel");`,
		`var notice = serviceNotice();`,
		`panel.appendChild(notice);`,
		`if (pg.tab === "screen") {`,
		`panel.appendChild(screenPanel);`,
		`panel.appendChild(chips);`,
		`kids.push(panel);`,
		`status.textContent = pg.serviceLine;`,
		`status.classList.toggle("error", pg.serviceFailed);`,
		`kids.push(status);`,
	}
	at := 0
	for _, want := range order {
		i := strings.Index(fn[at:], want)
		if i < 0 {
			t.Fatalf("draw lacks %s after the parts before it", want)
		}
		at += i + len(want)
	}
	notice := regexp.MustCompile(`(?s)\n    function serviceNotice\(\) \{\n.*?\n    \}\n`).FindString(js)
	for _, want := range []string{
		`if (!p.connected && !p.baseCamp) {`,
		`if (pg.service === "running") {`,
		`return serviceNote();`,
		`} else if (pg.service === "off") {`,
		`return serviceOffLine();`,
	} {
		if !strings.Contains(notice, want) {
			t.Errorf("serviceNotice lacks %s", want)
		}
	}
	for _, want := range []string{
		// The note: the sentence, the button, the sentence under it, with the
		// G703's classes.
		`var box = el("div", taken ? "card mpservice mpservicewarn" : "card mpservice");`,
		`row.appendChild(serviceButton("bsmall", SERVICE_OFF, "displaypad:service:off", false));`,
		`box.appendChild(serviceText(serviceNamed(padNamed(taken ? SERVICE_CONTROLS : SERVICE_RUNNING))));`,
		`row.appendChild(helpButton("displaypad:service:help", SERVICE_OFF_NOTE));`,
		// Switched off: the line and a small button beside it.
		`var box = el("div", "card mpservice mpserviceoff");`,
		`box.appendChild(serviceText(serviceNamed(SERVICE_IS_OFF)));`,
		`row.appendChild(serviceButton("bsmall", SERVICE_ON, "displaypad:service:on", true));`,
		// The lines after a switch, with the device's name.
		`pg.serviceLine = padNamed(on ? SERVICE_ON_DONE : SERVICE_OFF_DONE);`,
		`pg.serviceLine = on ? SERVICE_ON_FAILED : SERVICE_OFF_FAILED;`,
		`var status = el("p", "note dpstatus");`,
		`status.setAttribute("aria-live", "polite");`,
		// The name the user gave the device.
		`if (m && m.id === DEVICE) {`,
		`return !name || name === "DisplayPad" ? text : text.split("DisplayPad").join(name);`,
		// A state the page does not know shows nothing.
		`return v === "running" || v === "off" ? v : "none";`,
		`service: "none",`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
	css := page(t, "app.css")
	for _, want := range []string{
		".mpwork > .mpservice,\n.dpage > .tabpanel > .mpservice {",
		".mpwork > .mpserviceoff,\n.dpage > .tabpanel > .mpserviceoff {",
	} {
		if !strings.Contains(strings.ReplaceAll(css, "\r\n", "\n"), want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestPadServiceCalls keeps the page's two calls about the service: the
// state is read when the page is made or refreshed and comes back with
// every switch, and the switch is made only by the two buttons. The page
// names the device, never a service.
func TestPadServiceCalls(t *testing.T) {
	js := strings.ReplaceAll(page(t, "displaypad.js"), "\r\n", "\n")
	for want, n := range map[string]int{
		`api.call("service", { device: "displaypad" })`:               1,
		`api.call("switchService", { device: "displaypad", on: on })`: 1,
		`switchService(on);`:                1,
		`switchService(`:                    2, // the function and its one caller
		`serviceButton(`:                    3, // the function and the two buttons
		`pg.service = serviceState(state);`: 1,
		`loadService();`:                    3, // made, refreshed, and after a switch without a state
	} {
		if got := strings.Count(js, want); got != n {
			t.Errorf("displaypad.js has %s %d times, want %d", want, got, n)
		}
	}
	fn := regexp.MustCompile(`(?s)\n    function refresh\(\) \{\n.*?\n    \}\n`).FindString(js)
	if !strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(fn), "function refresh() {")), "loadService();") {
		t.Errorf("refresh does not start with loadService():\n%s", fn)
	}
	for _, bad := range []string{"BaseCampService", "BaseCamp.Service", "setInterval", "runas"} {
		if strings.Contains(js, bad) {
			t.Errorf("displaypad.js contains %s", bad)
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
	for _, s := range padServiceTexts {
		allowed[s] = true
	}
	// The product's name, which a text with the device's name replaces.
	allowed["DisplayPad"] = true
	// The KB7's texts the page reuses, as the design says, and the words of
	// the sidebar and the game profiles.
	for _, s := range []string{
		"Buttons", "Screen", "Choosing", "Picture: ", "Could not use this file", "Could not save",
		"Could not save: ", "Commander did not say why", "Could not read the configuration folder",
		"Desktop", "Game profile", "Game profiles", " %",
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
	for _, copied := range []string{"Add step", "Record keys", "Hold while touched", "renderButton"} {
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
// sidebar draws it from the state like every module: its name, its line
// ("connected" or "not connected", which control pins) and its color come
// with the state, and its page is the one displaypad.js registers.
func TestSidebarListsTheDisplayPad(t *testing.T) {
	app := page(t, "app.js")
	for _, want := range []string{
		`kids.push(navItem(str(d.id), str(d.name), str(d.status), str(d.tone)));`,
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
	if strings.Index(app, `kids.push(navItem(str(d.id)`) < strings.Index(app, `navItem("kb7", "KB7", capital(str(st.status)) || "Not connected", "warm")`) {
		t.Errorf("app.js lists the device modules before the KB7")
	}
	html := page(t, "index.html")
	d := strings.Index(html, `src="displaypad.js"`)
	if d < strings.Index(html, `src="buttons.js"`) || d > strings.Index(html, `src="app.js"`) {
		t.Errorf("index.html does not load displaypad.js after buttons.js and before app.js")
	}
}
