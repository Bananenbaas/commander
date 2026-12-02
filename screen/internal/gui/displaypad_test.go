// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
	"unicode"
)

// padTexts are the DisplayPad's own texts, as the owner approved them in
// docs/design/displaypad.md.
var padTexts = []string{
	`"Mountain DisplayPad ` + jsDot + ` 12 buttons with a screen each"`,
	`"Base Camp is running and controls the DisplayPad. Close Base Camp to use the DisplayPad here."`,
	`"DisplayPad not connected."`,
	`"Brightness"`,
	`"The brightness of the twelve screens. This applies to all game profiles."`,
	`"Picture while the PC is locked"`,
	`"Shown over all twelve screens while Windows is locked. Without a picture they are black."`,
	`"Choose picture"`,
	`"Remove picture"`,
	`"No picture chosen yet."`,
	`"Saved. It goes to the DisplayPad when it is connected."`,
	`"Could not send the pictures to the DisplayPad. The reason is in the log."`,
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
		// Not shown: how the page tells an error line by its start.
		"Could not",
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

// isText tells a text a player reads from an id, a class, a key or a call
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
		"window.CommanderDisplayPad = { create: create };",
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

func TestSidebarListsTheDisplayPad(t *testing.T) {
	app := page(t, "app.js")
	for _, want := range []string{
		`navItem("displaypad", "DisplayPad", "connected", "ok")`,
		`navItem("displaypad", "DisplayPad", "not connected", "warm")`,
		`page === "displaypad" && padListed()`,
		"window.CommanderDisplayPad.create(",
		`label: "DisplayPad"`,
		"padPg.stopRecording()",
		"buttons: window.CommanderButtons || null",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	// Under the KB7 and the G703.
	if strings.Index(app, `navItem("displaypad"`) < strings.Index(app, `navItem("g703"`) {
		t.Errorf("app.js lists the DisplayPad before the G703")
	}
	html := page(t, "index.html")
	d := strings.Index(html, `src="displaypad.js"`)
	if d < strings.Index(html, `src="buttons.js"`) || d > strings.Index(html, `src="app.js"`) {
		t.Errorf("index.html does not load displaypad.js after buttons.js and before app.js")
	}
}
