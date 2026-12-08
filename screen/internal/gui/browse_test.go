// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestStepsHaveBrowse: "Start a program" has Browse beside its Program
// field, "Open" has Browse file and Browse folder beside its field. A
// chosen full path goes in the field as typing it would, a cancel changes
// nothing, and one dialog is open at a time.
func TestStepsHaveBrowse(t *testing.T) {
	js := page(t, "buttons.js")
	for _, want := range []string{
		`add(body, withBrowse(prog, "run", [["Browse", "__pickProgram"]]), args);`,
		`add(body, withBrowse(target, "open", [["Browse file", "__pickFile"], ["Browse folder", "__pickFolder"]]));`,
		// The small helper button, kept with its field.
		`var b = smallBtn(p[0]);`,
		`var group = el("span", "bstep-path");`,
		`var btns = el("span", "bstep-browse");`,
		// Clicked while its step is not selected, it still answers.
		`b.addEventListener("mousedown", function (e) {`,
		`b.focus();`,
		// Choosing, as Browse on the game profile page.
		`var shown = on ? "Choosing" : text;`,
		`b.setAttribute("aria-label", shown + ", step " + (i + 1));`,
		`b.setAttribute("aria-busy", "true");`,
		`b.setAttribute("aria-disabled", "true");`,
		`busy(x.node, !!stepPick && stepPick.step === i && stepPick.call === x.call, x.text, i);`,
		// One dialog at a time, shared with the pictures and the font.
		`pickBusy = "step";`,
		`stepPick = { step: i, call: call };`,
		`api.call(call).then(function (res) {`,
		// The full path, through the same edit as typing in the field.
		`var path = res && typeof res.path === "string" ? res.path : "";`,
		`edit("action", function (x) {`,
		`x.steps[i][field] = path;`,
		`stepPickError = { step: i, text: api.plainError("Could not open the file dialog", err) };`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("buttons.js lacks %s", want)
		}
	}
	// The game profile page keeps the program's name only.
	if games := page(t, "games.js"); !strings.Contains(games, `var name = fileName(res && res.path);`) {
		t.Error("games.js no longer keeps the program's name only")
	}
	css := page(t, "app.css")
	for _, want := range []string{
		".bstep-path > .binput.bwide { flex: 1 1 140px; }",
		".bstep-browse { display: flex; flex: 0 0 auto; gap: 8px; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}
