// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// moveTexts are the texts of moving and copying a button that the window
// writes, as approved in docs/design/move-and-copy-buttons.md.
// The two errors of a game profile without a free place are Commander's
// (internal/control).
var moveTexts = []string{
	"Copy to...", "Move to...",
	"Copy the button to", "Move the button to",
	"Device", "Game profile",
	"Copy", "Move", "Cancel",
	"Drag a button to another place, or onto a game profile to move it there. Hold Ctrl to copy.",
}

// labelLeft is the line after a button went from the KB7 to the DisplayPad
// without its label: both devices by the names they have now
// (docs/UI-TEXT.md, "A device's name in a text").
const labelLeft = `return names.possessiveAtStart("kb7") + " label is not shown on " + names.inSentence("displaypad") + ".";`

func TestMoveAndCopyTexts(t *testing.T) {
	js := page(t, "buttons.js")
	for _, want := range moveTexts {
		if !strings.Contains(js, `"`+want+`"`) {
			t.Errorf("buttons.js lacks %q", want)
		}
	}
	// The errors are written once, in Commander, which answers them.
	if strings.Contains(js, "All places of that game profile are taken.") {
		t.Error("buttons.js words the error of a full game profile itself")
	}
	// The part that moves and copies says the approved texts and the
	// editor's texts it reuses, nothing else.
	allowed := map[string]bool{
		"Could not read this profile": true,
		"Commander did not say why":   true,
	}
	for _, s := range moveTexts {
		allowed[s] = true
	}
	if got := strings.Count(js, labelLeft); got != 1 {
		t.Errorf("buttons.js has %s %d times, want 1", labelLeft, got)
	}
	from, to := "// Moving and copying to another game profile or device.", "// Loading and saving"
	a, b := strings.Index(js, from), strings.Index(js, to)
	if a < 0 || b < a {
		t.Fatalf("buttons.js lacks %q before %q", from, to)
	}
	for _, lit := range jsStrings(t, "buttons.js", js[a:b]) {
		if isText(lit) && !allowed[lit] {
			t.Errorf("buttons.js says %q, which is not an approved text", lit)
		}
	}
}

// TestMoveAndCopyIsWired: the editor asks Commander where a button goes,
// keeps the other game profiles as unsaved changes and saves them in one
// call; the tabs above both grids take a dragged button, with Ctrl a copy;
// and both pages hand the editor the devices it can send to.
func TestMoveAndCopyIsWired(t *testing.T) {
	js := page(t, "buttons.js")
	for _, want := range []string{
		`return api.call("placeButton", {`,
		`api.call("saveDeviceProfiles", { sides: sides })`,
		"if (ed.others.length > 0 || ed.held) {",
		"ed.others = keep;",
		"ed.draft = copy(held.buttons);",
		`e.dataTransfer.effectAllowed = "copyMove";`,
		`place(e.ctrlKey ? "copy" : "move", ed.page, from, dev.id, profile);`,
		`var flash = res.labelDropped ? labelLeft() : "";`,
		"api.onPlaced(profile)",
		"dropOn: dropOn,",
		"dlg.showModal();",
		"toolsText.appendChild(moveHint);",
		"add(panelActs, copyToBtn, moveToBtn, panelDelete);",
		// Discard and another profile drop what a move or copy changed.
		"ed.others = [];",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("buttons.js lacks %s", want)
		}
	}
	app := page(t, "app.js")
	for _, want := range []string{"editor.dropOn(c, p.number);", "function buttonTargets() {"} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	if got := strings.Count(app, "targets: buttonTargets"); got != 2 {
		t.Errorf("app.js hands the targets to %d pages, want 2: the KB7's editor and the DisplayPad page", got)
	}
	pad := page(t, "displaypad.js")
	for _, want := range []string{"buttons.dropOn(c, g.id);", "targets: api.targets,"} {
		if !strings.Contains(pad, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{".chip.drop {", ".bdialog .binput {"} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}
