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

// TestProfileCardHoldsItsActions keeps Duplicate and Delete and their lines in
// the Profile tab's card, in their order.
func TestProfileCardHoldsItsActions(t *testing.T) {
	js := strings.ReplaceAll(page(t, "profile.js"), "\r\n", "\n")
	for _, want := range []string{
		`var acts = el("div", "row pacts");`,
		`var dupBtn = btn("Duplicate", "btn", function () {`,
		`var deleteBtn = btn("Delete", "bsmall danger", function () {`,
		`var actCard = el("div", "card");`,
		"add(actCard, acts, dupNote, deleteNote);",
		"add(form, actCard);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("profile.js lacks %s", want)
		}
	}
}

// TestProfileCardLooksLikeTheOthers keeps the Profile tab's card as wide as
// every card of fields, with Duplicate and Delete at its top and nothing of
// the question that stood in the tab before the dialog.
func TestProfileCardLooksLikeTheOthers(t *testing.T) {
	css := page(t, "app.css")
	for _, want := range []string{".pform > .card { max-width: var(--measure); }", ".pacts { margin: 0; }"} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
	if strings.Contains(css, ".pedit .banner.ask") {
		t.Errorf("app.css still styles a question in the Profile tab")
	}
}

// TestGamePagesCards keeps the game profile pages and New as
// docs/design/window-redesign.md has them built in step 7: the cards Name,
// Switch to this when and What each device does in that order, the line
// under them, Make this the default profile with Delete as the small red
// text, the question under them, and on New the card of the kept game
// profiles; each device's row a label column, what it does, and the rest
// at its right end; the two dialogs in the work dialog's look.
func TestGamePagesCards(t *testing.T) {
	js := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		`var nameSec = section("Name");`,
		`var progSec = section("Switch to this when");`,
		`var devSec = section("What each device does");`,
		`var keptSec = section(LOAD_KEPT);`,
		`var endLine = el("p", "gline");`,
		`var acts = el("div", "row gacts");`,
		`var defaultBtn = btn(MAKE_DEFAULT, "bsmall", function () {`,
		`var deleteBtn = btn("Delete", "bsmall danger", function () {`,
		`var defaultAsk = el("div", "banner ask");`,
		`var defaultAskGo = btn(MAKE_DEFAULT, "btn primary", function () {`,
		"add(form, nameSec.node, progSec.node, devSec.node, endLine, acts, defaultAsk, deleteNote);",
		"add(node, bar, problem, form, keptSec.node);",
		`r.row = el("div", "row gdevice");`,
		"add(r.row, r.name, r.what, r.help, r.count, r.act, r.edit);",
		`r.what = el("span", "gdevice-what");`,
		`var what = el("span", "gdevice-what", r.text.slice(at + 1));`,
		`var keptRow = el("div", "row gkept");`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	for want, n := range map[string]int{
		`el("dialog", "work gdialog");`: 2,
		`el("h2", "work-title");`:       2,
		`el("div", "row bacts");`:       2,
	} {
		if got := strings.Count(js, want); got != n {
			t.Errorf("games.js has %s %d times, want %d", want, got, n)
		}
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".gdevice { min-height: 30px; }",
		".gdevice-what { flex: 0 1 auto; min-width: 0; }",
		".gplace .gfull { margin: var(--s1) 0 0 calc(var(--gname) + var(--s2)); }",
		".gacts { max-width: var(--measure); margin-top: var(--s4); }",
		".gdialog .note { margin: 0 0 0 21px; }",
		".bcheck input { margin: 0; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
	for _, gone := range []string{".gedit .banner.ask", ".gkept { gap"} {
		if strings.Contains(css, gone) {
			t.Errorf("app.css still has %s", gone)
		}
	}
}

// TestSecondChoiceLabel keeps the label of a second choice in a card ("Show
// it as" under the battery's choice) in the look of every label over a
// control.
func TestSecondChoiceLabel(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	want := ".card > .seg + .pline {\n  margin: var(--s3) 0 var(--s2);\n  font-weight: 600;\n  color: var(--text);\n}"
	if !strings.Contains(css, want) {
		t.Errorf("app.css lacks %s", want)
	}
}

// TestScreenLineInItsCard keeps the KB7's Screen tab one card: the choice,
// its explanation and the line after a save under each other.
func TestScreenLineInItsCard(t *testing.T) {
	js := strings.ReplaceAll(page(t, "screen.js"), "\r\n", "\n")
	want := "card.appendChild(pick);\n    card.appendChild(hint);\n    card.appendChild(line);"
	if !strings.Contains(js, want) {
		t.Errorf("screen.js does not put the choice, its explanation and the line in the card in that order")
	}
	if strings.Contains(js, "node.appendChild(line);") {
		t.Errorf("screen.js still puts the line under the card")
	}
}

// TestDefaultsCards keeps the KB7's Defaults tab two cards, each with its
// own buttons, lines and questions in their order, and the G703's Defaults
// tab one card with its button and question.
func TestDefaultsCards(t *testing.T) {
	js := page(t, "defaults.js")
	for _, want := range []string{
		"add(aboutSec.card, intro, status);",
		"add(aboutSec.card, toRow, toAsk.box, rest, failure, foot, saveAsk.box);",
		"add(resetSec.card, resetIntro, resetRow);",
		"add(resetSec.card, resetAsk.box);",
		"add(node, problem, aboutSec.node, resetSec.node);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("defaults.js lacks %s", want)
		}
	}
	mouse := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	for _, want := range []string{
		"      row.appendChild(go);\n      // The button and its question stand in the card, under its lines.\n      card.appendChild(row);",
		"        add(ask, text, acts);\n        card.appendChild(ask);",
	} {
		if !strings.Contains(mouse, want) {
			t.Errorf("mouse.js lacks %s", want)
		}
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{".srest,\n.sfoot {", "border-top: 1px solid var(--line);"} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestPointerCards keeps the G703's Pointer tab a card for each of its
// settings, in the order DPI levels, Default DPI, Report rate, with Remove
// of a DPI level as the small red text of an action that destroys.
func TestPointerCards(t *testing.T) {
	js := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	for _, want := range []string{
		"    function section(title) {\n      var sec = el(\"section\", \"section\");\n      sec.appendChild(el(\"h2\", \"\", title));",
		`var rm = btn("bsmall danger", "Remove", "mp:remove:" + n, function () {`,
		`var addBtn = btn("bsmall", "Add DPI level", "mp:add", function () {`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("mouse.js lacks %s", want)
		}
	}
	levels := strings.Index(js, "var levels = section(DPI_LEVELS);")
	def := strings.Index(js, "var def = section(DEFAULT_DPI);")
	rate := strings.Index(js, "var rate = section(REPORT_RATE);")
	if levels < 0 || def < 0 || rate < 0 || !(levels < def && def < rate) {
		t.Errorf("mouse.js does not make the cards DPI levels, Default DPI and Report rate in that order")
	}
	css := page(t, "app.css")
	for _, bad := range []string{".bsec", ".mppanel:not(.mpstaged)"} {
		if strings.Contains(css, bad) {
			t.Errorf("app.css still has %s", bad)
		}
	}
}

// TestDisplayPadScreenCards keeps the DisplayPad's Screen tab two cards,
// Brightness and the picture while the PC is locked, with the line after a
// save under them.
func TestDisplayPadScreenCards(t *testing.T) {
	js := page(t, "displaypad.js")
	for _, want := range []string{
		"screenPanel.appendChild(brightSec);",
		"screenPanel.appendChild(lockSec);",
		"screenPanel.appendChild(screenLine);",
		"lockCard.appendChild(lockHint);",
		"lockCard.appendChild(lockText);",
		"lockCard.appendChild(lockRow);",
		"lockCard.appendChild(cropBox);",
		"lockCard.appendChild(lockErr);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
	css := page(t, "app.css")
	for _, want := range []string{".pedit .card > .note + .row", ".pedit .card > .bcropbox"} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}
