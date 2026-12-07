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
		`var shortHint = el("p", "note", "For devices with a small screen. Empty means: they show the name. A screen cuts off a name that is too wide.");`,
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

// TestTakenSlotsCannotBeChosen: a KB7 profile that another game profile is
// on shows in the KB7's choice, by that game profile's name, and cannot be
// chosen.
func TestTakenSlotsCannotBeChosen(t *testing.T) {
	js := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		"function profileChoices(profiles, desktop, taken) {",
		`label: (str(p.name) || "Profile " + (p.number + 1)) + " (slot " + (p.number + 1) + ")", disabled: !!held[p.number] });`,
		`label: "New profile (slot " + (n + 1) + ")", disabled: !!held[n] });`,
		"o.disabled = !!c.disabled;",
		"var choices = profileChoices(ed.saved.profiles, ed.desktop, ed.saved.taken);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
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
	for _, want := range []string{"add(form, aboutSec.node, acts, dupNote, ask, deleteNote);", "function isDirty() {\n      return false;\n    }"} {
		if !strings.Contains(strings.ReplaceAll(js, "\r\n", "\n"), want) {
			t.Errorf("profile.js lacks %s", want)
		}
	}
}
