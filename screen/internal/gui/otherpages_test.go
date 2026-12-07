// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestMixerCards keeps the Mixer tab as docs/design/window-redesign.md has
// it built in step 7: the line about the KB7's mixer page over two cards,
// System volume and Programs.
func TestMixerCards(t *testing.T) {
	js := page(t, "profile.js")
	for _, want := range []string{
		`var lead = el("p", "mixer-lead", "The KB7's mixer page follows Windows by itself while Commander runs.");`,
		"add(node, lead, problem, body);",
		`var sysSec = el("div", "msec");`,
		`var progSec = el("div", "msec");`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("profile.js lacks %s", want)
		}
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	if !strings.Contains(css, ".section,\n.card,\n.msec,\n") {
		t.Errorf("app.css does not draw each group of the mixer as a card")
	}
	if strings.Contains(css, ".card,\n.mixer,") {
		t.Errorf("app.css still draws the whole Mixer tab as one card")
	}
}

// TestProfileCardHoldsItsActions keeps Duplicate and Delete, their lines and
// the question before a delete in the Profile tab's card, in their order.
func TestProfileCardHoldsItsActions(t *testing.T) {
	js := strings.ReplaceAll(page(t, "profile.js"), "\r\n", "\n")
	for _, want := range []string{
		"add(aboutSec.card, slot, users);",
		`var acts = el("div", "row pacts");`,
		`var dupBtn = btn("Duplicate", "btn", function () {`,
		`var deleteBtn = btn("Delete", "bsmall danger", function () {`,
		"add(aboutSec.card, acts, dupNote, ask, deleteNote);",
		"add(form, aboutSec.node);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("profile.js lacks %s", want)
		}
	}
}
