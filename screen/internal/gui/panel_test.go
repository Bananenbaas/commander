// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// foldTexts are the texts of folding the button settings away, as
// approved on 2026-12-02.
var foldTexts = []string{"Hide button settings", "Show button settings"}

// TestButtonSettingsFoldTexts: the toggle says the approved texts and
// nothing else.
func TestButtonSettingsFoldTexts(t *testing.T) {
	js := page(t, "buttons.js")
	for _, want := range foldTexts {
		if !strings.Contains(js, `"`+want+`"`) {
			t.Errorf("buttons.js lacks %q", want)
		}
	}
	allowed := map[string]bool{}
	for _, s := range foldTexts {
		allowed[s] = true
	}
	for _, part := range []struct{ from, to string }{
		{"// The toggle that folds the button settings away", "// settingsFolded holds for every editor"},
		{"// The panel's settings fold away", "// Title"},
	} {
		a, b := strings.Index(js, part.from), strings.Index(js, part.to)
		if a < 0 || b < a {
			t.Fatalf("buttons.js lacks %q before %q", part.from, part.to)
		}
		for _, lit := range jsStrings(t, "buttons.js", js[a:b]) {
			if isText(lit) && !allowed[lit] {
				t.Errorf("buttons.js says %q, which is not an approved text", lit)
			}
		}
	}
}

// TestButtonSettingsFold: the toggle controls the settings, says whether
// they show, is kept by the window and holds for every button picked.
func TestButtonSettingsFold(t *testing.T) {
	js := page(t, "buttons.js")
	for _, want := range []string{
		`var FOLDED_KEY = "commander.buttonSettingsCollapsed";`,
		"var settingsFolded = readFolded();",
		`panelToggle.setAttribute("aria-controls", panelBody.id);`,
		`panelToggle.setAttribute("aria-expanded", settingsFolded ? "false" : "true");`,
		"panelBody.hidden = settingsFolded;",
		"writeFolded(settingsFolded);",
		"tools.appendChild(panelToggle);",
		"add(panelBody, noneCard, selCard.node, stepsSec, optSec);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("buttons.js lacks %s", want)
		}
	}
	// Picking a button changes nothing about the fold.
	a, b := strings.Index(js, "function panelShow("), strings.Index(js, "function panelOpen(")
	if a < 0 || b < a {
		t.Fatal("buttons.js lacks panelShow before panelOpen")
	}
	if strings.Contains(js[a:b], "settingsFolded =") {
		t.Error("panelShow changes the fold")
	}
}

// TestDroppedButtonIsNotOpened: a button dragged to another place, or
// moved or copied to another game profile the page goes to, is not
// selected; its place is marked for a moment.
func TestDroppedButtonIsNotOpened(t *testing.T) {
	js := page(t, "buttons.js")
	for _, want := range []string{
		"markLanded(ed.page, position);",
		"markLanded(res.page, res.position);",
		`n.classList.toggle("landed", !!(landed && shown && landed.page === ed.page && landed.position === position));`,
		"var LANDED_MS = 1200;",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("buttons.js lacks %s", want)
		}
	}
	for _, gone := range []string{"ed.selected = res.position;"} {
		if strings.Contains(js, gone) {
			t.Errorf("buttons.js still has %s", gone)
		}
	}
	// The drop on a place selects nothing new.
	a := strings.Index(js, `b.addEventListener("drop", function (e) {`)
	b := strings.Index(js, "function markLanded(")
	if a < 0 || b < a {
		t.Fatal("buttons.js lacks the drop on a place before markLanded")
	}
	if strings.Contains(js[a:b], "ed.selected = position;\n        // The problems") {
		t.Error("a drop on a place selects the dropped button")
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".bplace.landed {",
		"@media (prefers-reduced-motion: no-preference) {\n  .bplace.landed { animation: place-landed 1.2s ease-out forwards; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}
