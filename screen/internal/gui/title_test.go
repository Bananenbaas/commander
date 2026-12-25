// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

// TestFontsOfAButtonAreCommanders: a button offers the fonts built into
// Commander, in its order, the default first.
func TestFontsOfAButtonAreCommanders(t *testing.T) {
	quoted := make([]string, 0, len(picture.Fonts()))
	for _, f := range picture.Fonts() {
		quoted = append(quoted, fmt.Sprintf("%q", f))
	}
	want := "fonts: [" + strings.Join(quoted, ", ") + "]"
	if js := page(t, "buttons/words.js"); !strings.Contains(js, want) {
		t.Errorf("buttons/words.js lacks %s", want)
	}
}

func TestKeyOfTheDisplayPadIsCommanders(t *testing.T) {
	want := fmt.Sprintf("frame: { side: %d, margin: %d },", displaypad.Side, displaypad.Margin)
	if js := page(t, "displaypad.js"); !strings.Contains(js, want) {
		t.Errorf("displaypad.js lacks %s", want)
	}
}
