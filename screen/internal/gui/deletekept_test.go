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
		`return "Delete " + name + "?";`,
		`var DELETE_MORE = "This removes it from Commander and from every device.";`,
		`var DELETE_FILES = "Also delete its files";`,
		`var DELETE_FILES_HINT = "If you don't, its files stay on this PC, and you can restore the game profile under New.";`,
		`var delBtn = el("button", "btn danger", "Delete");`,
		`var keepBtn = el("button", "btn", "Keep");`,
		`delBtn.textContent = on ? "Deleting" : "Delete";`,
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
	kept := page(t, "kept.js")
	for _, want := range []string{
		`var LOAD_KEPT = "Restore a deleted game profile";`,
		`var NO_KEPT = "No deleted game profiles to restore.";`,
		`var sec = page.section(LOAD_KEPT);`,
		`page.setText(none, list !== null && list.length === 0 ? NO_KEPT : "");`,
	} {
		if !strings.Contains(kept, want) {
			t.Errorf("kept.js lacks %s", want)
		}
	}
}

// TestDeleteDialogWiring: the question is a modal dialog in the work
// dialog's look, labeled by its question; the box starts unticked every
// time and the focus on Keep; Keep and Escape close it without a call, the
// focus back on Delete; Tab stays in it; Delete sends the box as "files".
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
		"if (a && a.done) {\n        onDone();\n      } else if (a && a.back && a.back.isConnected) {\n        a.back.focus();\n      }",
		"Promise.resolve(a.onDelete(!!filesBox.checked))",
		`deleteDlg.open(savedName(), deleteBtn, doDelete);`,
		`api.call("deleteGameProfile", { id: ed.id, version: str(ed.saved.version), files: !!files })`,
		`api.onSaved("", id);`,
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
	kept := page(t, "kept.js")
	for _, want := range []string{
		`api.call("keptGameProfiles")`,
		`api.call("loadGameProfile", { id: id })`,
		`sec.node.hidden = !page.isNew() || (list === null && !notRead && !notRestored);`,
		`var NOT_RESTORED = "Could not restore";`,
		`api.plainError(NOT_RESTORED, res && res.error || "The reason is unknown")`,
	} {
		if !strings.Contains(kept, want) {
			t.Errorf("kept.js lacks %s", want)
		}
	}
	if made := page(t, "gamepage.js"); !strings.Contains(made, "whenSaved: o.whenSaved, listed: o.listed,") {
		t.Error("gamepage.js does not give the game page whenSaved")
	}
}
