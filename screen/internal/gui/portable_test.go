// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestPortableLine keeps the line Settings shows under the configuration
// folder of a portable Commander, as approved
// (docs/design/installer-portable.md), shown only when the settings say so.
func TestPortableLine(t *testing.T) {
	const text = "Portable: Commander keeps its settings in this folder."
	if got := literals(t, "settings/folders.js", text); got != 1 {
		t.Fatalf("settings/folders.js has the text %q %d times, want 1", text, got)
	}
	js := page(t, "settings/folders.js")
	for _, want := range []string{
		`if (s.portable === true) {`,
		`folder.appendChild(el("p", "note", PORTABLE_NOTE));`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("settings/folders.js lacks %s", want)
		}
	}
	// Under the folder's row, before the note of Open folder.
	row := strings.Index(js, `folder.appendChild(row);`)
	line := strings.Index(js, `folder.appendChild(el("p", "note", PORTABLE_NOTE));`)
	note := strings.Index(js, `folder.appendChild(noteLine("openFolder"));`)
	if row < 0 || !(row < line && line < note) {
		t.Errorf("the portable line is not between the folder's row and its note: %d, %d, %d", row, line, note)
	}
}
