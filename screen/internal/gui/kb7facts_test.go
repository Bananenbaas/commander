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
	for name, wants := range map[string][]string{
		"app.js": {
			"saveEnded();\n    savedState();",
		},
		"pages.js": {"o.setAtRest(false);\n        o.putSavedAway();\n        o.render();"},
		"kb7saved.js": {
			"savedOff: -1 // the state's savedCount",
			"var text = str(keyboard().saved);",
			"return text && savedCount() !== line.savedOff ? text : \"\";",
			"if (dirtyEditors().length === 0) {\n        text = line.savedAtRest ? restSavedText() : savedText();\n      }",
			"if (line.savedOff < 0) {\n        line.savedOff = savedCount();\n      }",
		},
		"unsaved.js": {"setAtRest(false);\n        putSavedAway();\n      }"},
	} {
		js := strings.ReplaceAll(page(t, name), "\r\n", "\n")
		for _, want := range wants {
			if !strings.Contains(js, want) {
				t.Errorf("%s lacks %s", name, want)
			}
		}
		for _, lit := range jsStrings(t, name, js) {
			if strings.HasPrefix(lit, "Saved to ") || strings.Contains(lit, " unchanged") {
				t.Errorf("%s words the outcome of a save itself: %q", name, lit)
			}
		}
	}
}
