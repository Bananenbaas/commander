// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestDeleteDialogTexts: texts 13 to 17 of docs/design/one-profile.md, as
// approved, and the words of the question that were there before (Delete,
// Keep, Deleting).
func TestDeleteDialogTexts(t *testing.T) {
	js := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		`return "Delete " + name + "? It's removed from Commander and from every device.";`,
		`var DELETE_FILES = "Also delete its files from the disk";`,
		`var DELETE_FILES_HINT = "If you leave this off, its files stay on the disk, and you can load the game profile again from New.";`,
		`var LOAD_KEPT = "Load a kept game profile";`,
		`var NO_KEPT = "No kept game profiles.";`,
		`var delBtn = el("button", "btn danger", "Delete");`,
		`var keepBtn = el("button", "btn", "Keep");`,
		`delBtn.textContent = on ? "Deleting" : "Delete";`,
		`var keptSec = section(LOAD_KEPT);`,
		`setText(keptNone, ed.kept !== null && list.length === 0 ? NO_KEPT : "");`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	// The old questions are gone.
	for _, gone := range []string{`"Delete " + savedName() + "?"`, `ask.setAttribute("aria-label", "Delete game profile");`} {
		if strings.Contains(js, gone) {
			t.Errorf("games.js still has %s", gone)
		}
	}
	prof := page(t, "profile.js")
	for _, gone := range []string{"Its file is moved to the backup folder, so it can be restored.", `"Delete profile"`, "askKeepBtn"} {
		if strings.Contains(prof, gone) {
			t.Errorf("profile.js still has %q", gone)
		}
	}
}

// TestDeleteDialogWiring: the question is a modal dialog in the work
// dialog's look, labeled by its question; the box starts unticked every
// time and the focus on Keep; Keep and Escape close it without a call, the
// focus back on Delete; Tab stays in it; Delete sends the box as "files".
// The KB7's page asks the same question.
func TestDeleteDialogWiring(t *testing.T) {
	js := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		`var dlg = el("dialog", "work gdialog");`,
		`dlg.setAttribute("role", "dialog");`,
		`dlg.setAttribute("aria-modal", "true");`,
		`dlg.setAttribute("aria-labelledby", question.id);`,
		`filesBox.setAttribute("aria-describedby", hint.id);`,
		"filesBox.checked = false;\n      setBusy(false);\n      dlg.showModal();\n      keepBtn.focus();",
		"keepBtn.addEventListener(\"click\", function () {\n      if (ask && !ask.busy) {\n        dlg.close();\n      }\n    });",
		"if (ask && ask.busy) {\n        e.preventDefault();\n      }",
		`if (e.key !== "Tab") {`,
		"if (a && !a.done && a.back && a.back.isConnected) {\n        a.back.focus();\n      }",
		"Promise.resolve(a.onDelete(!!filesBox.checked))",
		`deleteDlg.open(savedName(), deleteBtn, doDelete);`,
		`api.call("deleteGameProfile", { id: ed.id, version: str(ed.saved.version), files: !!files })`,
		`deleteDialog: createDeleteDialog`,
		// Load a kept game profile.
		`api.call("keptGameProfiles")`,
		`api.call("loadGameProfile", { id: id })`,
		`keptSec.node.hidden = ed.id !== "" || (ed.kept === null && !ed.keptError);`,
		`api.onSaved("", res.id);`,
		`api.plainError("Could not save", str(res.error) || "Commander did not say why")`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	// Keep makes no call: its handler only closes.
	keep := js[strings.Index(js, `keepBtn.addEventListener("click"`):]
	keep = keep[:strings.Index(keep, "});")]
	if strings.Contains(keep, "call") || strings.Contains(keep, "onDelete") {
		t.Errorf("Keep does more than close: %s", keep)
	}
	prof := strings.ReplaceAll(page(t, "profile.js"), "\r\n", "\n")
	for _, want := range []string{
		`window.CommanderGames.deleteDialog(el)`,
		`deleteDlg.open(label(), deleteBtn, doDelete);`,
		`api.call("deleteProfile", { profile: n, version: str(ed.saved.version), files: !!files })`,
	} {
		if !strings.Contains(prof, want) {
			t.Errorf("profile.js lacks %s", want)
		}
	}
	if app := page(t, "app.js"); !strings.Contains(app, "whenSaved: whenSaved, listed: listed,") {
		t.Error("app.js does not give the game page whenSaved")
	}
}
