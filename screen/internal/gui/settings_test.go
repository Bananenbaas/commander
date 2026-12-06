// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestSettingsGrid keeps the Settings page as docs/design/window-redesign.md
// has it built: the cards in rows in the order of the page, General, Theme,
// the battery and Switching game profiles two beside each other, Devices,
// Plugins and Files over the full width.
func TestSettingsGrid(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		`var general = el("section", "section half");`,
		`var look = el("section", "section half");`,
		"return [title, settingsGrid(out)];",
		"function settingsGrid(cards) {",
		`if (!c.classList.contains("half")) {`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	if n := strings.Count(app, `el("section", "section half")`); n != 4 {
		t.Errorf("app.js has %d short cards, want 4: General, Theme, the battery, Switching game profiles", n)
	}
	if n := strings.Count(app, `el("section", "section cols")`); n != 2 {
		t.Errorf("app.js has %d cards with columns, want 2: Devices and Plugins", n)
	}
	css := page(t, "app.css")
	for _, want := range []string{
		".sgrid {",
		".sgrid .section {",
		"grid-template-columns: repeat(auto-fit, minmax(340px, 1fr));",
		".sgrid .cols > .card {",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}
