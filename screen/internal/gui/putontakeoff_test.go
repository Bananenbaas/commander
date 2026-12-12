// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestPlaceTexts: texts 6 to 12 of docs/design/one-profile.md, as approved,
// each with {device} from the device's name as it is now, by the device's
// id through the naming functions (docs/UI-TEXT.md, "A device's name in a
// text"), and nothing naming a device by itself.
func TestPlaceTexts(t *testing.T) {
	js := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		`return names.bare(id) + " ` + jsDot + ` Uses this profile's settings";`,
		`return names.bare(id) + " ` + jsDot + ` Uses " + def + "'s settings";`,
		`return n + " of " + max + " profiles in use";`,
		`return "Take off " + names.inSentence(id);`,
		`return "Put on " + names.inSentence(id);`,
		`return names.atStart(id) + " holds " + max + " profiles and all " + max + " are in use. Take another game profile off " + names.inSentence(id) + " first.";`,
		`return "Take " + name + " off " + names.inSentence(id) + "? Its settings for " + names.inSentence(id) + " are kept in Commander. " + names.atStart(id) + " shows " + def + " while " + name + " is active.";`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	// The device is named by its id, the counts come from Commander's
	// answer, the default profile's name from the sidebar. The row's line
	// is cut after the name, which may hold a dot of its own.
	for _, want := range []string{
		"var text = on ? ownLine(p.id) : defaultLine(p.id, deskName());",
		"var name = names.bare(p.id);",
		"setText(r.what, text.slice(name.length + 1));",
		"setHelp(r.what, r.help, on ? ownHelp(p.id) : defaultHelp(p.id, deskName()));",
		"setText(r.count, inUseLine(inUse(p, on), p.max));",
		"var act = on ? takeOffText(p.id) : putOnText(p.id);",
		"setText(r.full, choose && !on && ed.fullAt === p.id ? fullLine(p.id, p.max) : \"\");",
		"askDlg.open(takeOffQuestion(savedName(), p.id, deskName()), takeOffText(p.id), r.act, function () {",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	for _, lit := range jsStrings(t, "games.js", js) {
		if strings.Contains(lit, "KB7") {
			t.Errorf("games.js names the KB7 in a text: %q", lit)
		}
	}
	// The KB7's page counts the same way.
	app := page(t, "app.js")
	if !strings.Contains(app, `out.push(el("p", "gcount kb7count", gamesLogic.inUseLine(inUse, places)));`) {
		t.Error("app.js does not show the count of the KB7's places")
	}
}

// TestPlaceRules: Put on takes the saved place while it is free, else the
// lowest free one, and with none free shows text 11 and changes nothing;
// Take off asks first and saves at once on yes, as Delete does; Put on is
// saved by Save as any change. The default profile and a new game profile have no button;
// a new game profile is on the device when a place is free.
func TestPlaceRules(t *testing.T) {
	js := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		"if (typeof back === \"number\" && back >= 0 && back < p.max && !taken[back]) {\n      return back;\n    }",
		"for (var n = 0; n < p.max; n++) {\n      if (!taken[n]) {\n        return n;\n      }\n    }\n    return null;",
		"var n = freePlace(p, placeOf(draftOf(ed.saved), p.id));\n      if (n === null) {\n        ed.fullAt = p.id;\n        draw();\n        return;\n      }\n      setPlace(ed.draft, p.id, n);\n      changed();",
		"setPlace(ed.draft, p.id, null);\n          changed();",
		`var choose = !ed.desktop && ed.id !== "";`,
		"r.act.hidden = !choose;",
		"setPlace(res, p.id, freePlace(p, null));",
		`r.edit.hidden = p.id !== "kb7" || !on || ed.id === "" || !made(n);`,
		// Saved as any change of the page, with the place in kb7.
		"id: ed.id, version: str(ed.saved.version), name: sent.name, shortName: sent.shortName, program: sent.program, kb7: sent.kb7",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	// The question is the confirmation: its Take off saves at once, through
	// the page's own save and with no call of its own.
	ask := js[strings.Index(js, "function askTakeOff(r) {"):]
	ask = ask[:strings.Index(ask, "\n    }\n")]
	if strings.Contains(ask, "api.call") {
		t.Errorf("Take off makes a call of its own: %s", ask)
	}
	if !strings.Contains(ask, "setPlace(ed.draft, p.id, null);\n          changed();\n          save();") {
		t.Errorf("Take off does not save at once: %s", ask)
	}
}

// TestTakeOffDialogWiring: the question before Take off is a modal dialog
// in the delete dialog's look, labeled by its question, with the action's
// wording and Cancel; the focus starts on Cancel, stays in the dialog, and
// goes back to the row's button when it closes, Escape included.
func TestTakeOffDialogWiring(t *testing.T) {
	js := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	dlg := js[strings.Index(js, "function createAskDialog(el) {"):]
	dlg = dlg[:strings.Index(dlg, "\n  }\n")]
	for _, want := range []string{
		`var dlg = el("dialog", "work gdialog");`,
		`dlg.setAttribute("role", "dialog");`,
		`dlg.setAttribute("aria-modal", "true");`,
		`dlg.setAttribute("aria-labelledby", question.id);`,
		`var cancelBtn = el("button", "btn", "Cancel");`,
		"goBtn.textContent = goText;\n      dlg.showModal();\n      cancelBtn.focus();",
		"cancelBtn.addEventListener(\"click\", function () {\n      dlg.close();\n    });",
		`if (e.key !== "Tab") {`,
		"if (a && a.back && a.back.isConnected) {\n        a.back.focus();\n      }",
	} {
		if !strings.Contains(dlg, want) {
			t.Errorf("the Take off dialog lacks %s", want)
		}
	}
	// Escape is the dialog's own cancel: nothing stops it.
	if strings.Contains(dlg, `"cancel"`) {
		t.Error("the Take off dialog handles Escape itself")
	}
	if !strings.Contains(js, "var askDlg = createAskDialog(el);") {
		t.Error("games.js does not make the Take off dialog")
	}
}

// TestPlaceTextsThatGo: the texts of "Texts that go" that this step
// replaces are nowhere in the window: the KB7's "(don't switch)" choice,
// the slot choices, and the KB7 Profile tab's slot and users. The G703's
// row says "Not affected" until the G703 is measured.
func TestPlaceTextsThatGo(t *testing.T) {
	games := page(t, "games.js")
	for _, gone := range []string{
		`label: "(don't switch)"`, `" (slot "`, `"New profile (slot "`, "profileChoices", `"gp-kb7"`,
	} {
		if strings.Contains(games, gone) {
			t.Errorf("games.js still has %s", gone)
		}
	}
	if strings.Contains(games, "(don't switch)") || !strings.Contains(games, `var G703_ROW = "Not affected";`) {
		t.Errorf("games.js still has \"(don't switch)\", or lacks the G703's row")
	}
	prof := page(t, "profile.js")
	for _, gone := range []string{"Used by: ", "No game profile uses this profile.", `"Slot "`, "usedBy", "slotLine"} {
		if strings.Contains(prof, gone) {
			t.Errorf("profile.js still has %q", gone)
		}
	}
	app := page(t, "app.js")
	for _, gone := range []string{`el("span", "slot", p.number + 1)`, "profiles().length < 5"} {
		if strings.Contains(app, gone) {
			t.Errorf("app.js still has %s", gone)
		}
	}
	for _, name := range []string{"games.js", "profile.js", "app.js", "buttons.js", "displaypad.js"} {
		for _, gone := range []string{"(slot ", "Used by:", "No game profile uses this profile."} {
			if strings.Contains(page(t, name), gone) {
				t.Errorf("%s still has %q", name, gone)
			}
		}
	}
}
