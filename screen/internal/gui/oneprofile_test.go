// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestShortNameField: the card "Name" of a game profile's page has a second
// field, the short name, with its line under it, kept to what the keyboard
// holds and refused at the field.
func TestShortNameField(t *testing.T) {
	js := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		"var MAX_SHORT = 19; // the longest name the keyboard keeps",
		`var shortLabel = el("label", "label-caps", "Short name");`,
		`shortLabel.htmlFor = "gp-short";`,
		"shortIn.maxLength = MAX_SHORT;",
		`var shortHint = el("p", "note", "Shown on devices with a small screen. Leave it empty to use the name. A name that's too wide gets cut off.");`,
		`shortIn.setAttribute("aria-describedby", "gp-short-hint");`,
		`setText(shortErr, ed.fieldErrors.shortName || "");`,
		`shortIn.setAttribute("aria-invalid", "true");`,
		`var shortField = el("div", "field lfld");`,
		"add(nameSec.card, nameField, shortField);",
		// The draft holds it, compares it and saves it without spaces.
		"shortName: str(res && res.shortName),",
		"a.shortName === b.shortName",
		"shortName: d.shortName.trim(),",
		"ed.saved.shortName = sent.shortName;",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
}

// TestDefaultProfileDialog: the question before a game profile becomes the
// default profile is the ask dialog over the window, not a box under the
// page's buttons: its first sentence is the title, the sentence after it
// the body. Make this the default profile saves unsaved changes first, as
// before, and only for the game profile it was asked for; the focus goes
// back to the page's button when the dialog closes. No page asks in a box
// any more, so the box's styles are gone.
func TestDefaultProfileDialog(t *testing.T) {
	js := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		"var gen = ed.gen;\n      askDlg.open(defaultQuestion(savedName()), MAKE_DEFAULT, defaultBtn, function () {\n        // Only for the game profile it was asked for.\n        if (gen === ed.gen) {\n          doDefault();\n        }\n      }, defaultQuestionMore(deskName()));",
		"var saved = isDirty() ? save() : Promise.resolve(true);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	for _, gone := range []string{"askingDefault", "defaultAskGo", "defaultAskText", "defaultAskCancel", `"banner ask"`} {
		if strings.Contains(js, gone) {
			t.Errorf("games.js still asks under the page's buttons: %s", gone)
		}
	}
	for _, name := range textPages {
		if strings.Contains(page(t, name), `"banner ask"`) {
			t.Errorf("%s still asks in a box in the page", name)
		}
	}
	if strings.Contains(page(t, "app.css"), ".banner.ask") {
		t.Error("app.css still styles the box of a question in the page")
	}
}

// TestDefaultProfileTexts: texts 3, 4 and 5 of docs/design/one-profile.md, as
// approved: the line on the default profile's page, the button on any other
// saved game profile's page that is on the KB7 (in the draft too), and the question before it
// in the ask dialog, with its Cancel. The question names the game profile and the
// default profile, and the call it makes is setDefaultProfile.
func TestDefaultProfileTexts(t *testing.T) {
	js := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		`var DEFAULT_LINE = "This is the default profile. It shows when no game runs, and a new game profile starts as a copy of it.";`,
		`var MAKE_DEFAULT = "Make this the default profile";`,
		`return "Make " + name + " the default profile?";`,
		`return "It shows when no game runs, and " + def + " becomes an ordinary game profile.";`,
		`var defaultBtn = btn(MAKE_DEFAULT, "bsmall", function () {`,
		`askDlg.open(defaultQuestion(savedName()), MAKE_DEFAULT, defaultBtn, function () {`,
		`}, defaultQuestionMore(deskName()));`,
		`return id !== "" && id !== "desktop" && !!res && typeof res.kb7 === "number";`,
		`defaultBtn.hidden = !canBeDefault(ed.saved, ed.id) || typeof ed.draft.kb7 !== "number";`,
		`api.call("setDefaultProfile", { id: ed.id, version: str(ed.saved.version) })`,
		`api.onSaved(oldId, "desktop");`,
		// The rows that fall back to the default profile name it.
		`var def = namedDesktop("Desktop", deskName());`,
		`return { name: names.bare(row.id), text: rowText(row, def), help: rowHelp(row, def) };`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	// No other new text: the question's buttons and the refusals reuse the
	// window's.
	for _, gone := range []string{"Making", "default profile.\"", "Could not make"} {
		if strings.Contains(js, gone) {
			t.Errorf("games.js has %q", gone)
		}
	}
}

// TestProfileTabHasNoName: the KB7's Profile tab has no name of its own any
// more; the name on the keyboard is the game profile's.
func TestProfileTabHasNoName(t *testing.T) {
	js := page(t, "profile.js")
	for _, gone := range []string{"Name on the KB7", "Empty means: leave the KB7's name as it is.", "saveProfileName", "nameNotes", "pf-name"} {
		if strings.Contains(js, gone) {
			t.Errorf("profile.js still has %q", gone)
		}
	}
	for _, want := range []string{"add(actCard, acts, dupNote, deleteNote);", "add(form, actCard);", "function isDirty() {\n      return false;\n    }"} {
		if !strings.Contains(strings.ReplaceAll(js, "\r\n", "\n"), want) {
			t.Errorf("profile.js lacks %s", want)
		}
	}
}
