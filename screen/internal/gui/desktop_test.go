// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestDesktopPageHasName: Desktop's page shows the card "Name" as every
// game profile's page does, saved and refused the same way, and is headed
// by Desktop's name; "Linked program" and Delete stay away, as nothing
// starts Desktop and it cannot be removed.
func TestDesktopPageHasName(t *testing.T) {
	js := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		`var nameSec = section("Name");`,
		"nameSec.node.hidden = false;",
		"progSec.node.hidden = ed.desktop;",
		`deleteBtn.hidden = ed.desktop || ed.id === "";`,
		// The refusal of a name shows at the name on every page, Desktop's too.
		"        setText(nameErr, ed.fieldErrors.name || \"\");\n        if (shortIn.value !== ed.draft.shortName) {",
		"        if (!ed.desktop) {\n          drawProgram();",
		`if (res.field === "name" || res.field === "shortName" || res.field === "program") {`,
		// The same call saves Desktop's name; only its program is kept empty.
		"id: ed.id, version: str(ed.saved.version), name: sent.name, shortName: sent.shortName, program: sent.program, kb7: sent.kb7",
		"if (ed.desktop) {\n        sent.program = \"\";\n      }",
		// The heading is the name being typed, else Desktop's name as the
		// sidebar shows it.
		`return (typeof api.desktopName === "function" && api.desktopName()) || "Desktop";`,
		// The default profile's page says what it is (text 3 of
		// docs/design/one-profile.md); another page names the default profile
		// where the program ends.
		`setText(endLine, !ends ? "" : ed.desktop ? DEFAULT_LINE : namedDesktop("When the linked program closes, Commander switches back to Desktop.", deskName()));`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	if strings.Contains(js, `return "Desktop";`) {
		t.Error("games.js still heads Desktop's page with a fixed name")
	}
	// The line that text 3 replaced is gone.
	if strings.Contains(js, "Shown when no game runs.") {
		t.Error("games.js still says \"Shown when no game runs.\"")
	}
	// The program's refusals stay with the program, which Desktop does not show.
	prog := js[strings.Index(js, "function drawProgram("):strings.Index(js, "function drawDevices(")]
	if strings.Contains(prog, "nameErr") {
		t.Error("the name's refusal is drawn only with the program")
	}

	app := page(t, "app.js")
	for _, want := range []string{
		"listed: listed, names: NAMES, devices: shownDevices,\n      // Desktop's name as the sidebar shows it, for its page's heading.\n      desktopName: function () {\n        return gameProfileNames()[0];",
	} {
		if !strings.Contains(strings.ReplaceAll(app, "\r\n", "\n"), want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	onceIn(t, "state.js", `var names = [str(desk.name) || "Desktop"];`)
}
