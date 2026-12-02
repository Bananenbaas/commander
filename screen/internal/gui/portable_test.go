// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestPortableLine keeps the line Settings shows under the configuration
// folder of a portable Commander, as the owner approved it
// (docs/design/installer-portable.md), shown only when the settings say so.
func TestPortableLine(t *testing.T) {
	const text = "Portable: Commander keeps its settings and log in this folder."
	if got := literals(t, "app.js", text); got != 1 {
		t.Fatalf("app.js has the text %q %d times, want 1", text, got)
	}
	app := page(t, "app.js")
	for _, want := range []string{
		`if (s.portable === true) {`,
		`folder.appendChild(el("p", "note", PORTABLE_NOTE));`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	// Under the folder's row, before the note of Open folder.
	row := strings.Index(app, `folder.appendChild(row);`)
	line := strings.Index(app, `folder.appendChild(el("p", "note", PORTABLE_NOTE));`)
	note := strings.Index(app, `folder.appendChild(noteLine("openFolder"));`)
	if row < 0 || !(row < line && line < note) {
		t.Errorf("the portable line is not between the folder's row and its note: %d, %d, %d", row, line, note)
	}
}
