// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestSavedLineWiring: the outcome of a save to the KB7 that worked shows on
// the place of the line after a save at rest, in the words of the state
// (control.SavedTextFor), never together with that line or with unsaved
// changes; it goes on another page and with a new change, and a window that
// opens shows none. The window words none of it itself.
func TestSavedLineWiring(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		"savedOff: -1,",
		"var text = str(keyboard().saved);",
		"return text && savedCount() !== app.savedOff ? text : \"\";",
		"if (dirtyEditors().length === 0) {\n      text = app.savedAtRest ? restSavedText() : savedText();\n    }",
		"if (app.savedOff < 0) {\n      app.savedOff = savedCount();\n    }",
		"saveEnded();\n        savedState();",
		"saveEnded();\n      savedState();",
		"app.savedAtRest = false;\n        putSavedAway();\n        render();",
		"app.savedAtRest = false;\n      putSavedAway();\n    }",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	for _, lit := range jsStrings(t, "app.js", app) {
		if strings.HasPrefix(lit, "Saved to ") || strings.Contains(lit, " unchanged") {
			t.Errorf("app.js words the outcome of a save itself: %q", lit)
		}
	}
}
