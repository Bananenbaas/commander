// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"strings"
	"testing"
)

func TestDockCardsAreAsHighAsTheirContent(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	list := regexp.MustCompile(`(?s)\n\.bsteps \{.*?\}`).FindString(css)
	if list == "" {
		t.Fatal("app.css has no rule for .bsteps")
	}
	for _, not := range []string{"overflow", "max-height", "scrollbar-gutter"} {
		if strings.Contains(list, not) {
			t.Errorf(".bsteps %q has %s: the list of steps must not scroll inside its card", list, not)
		}
	}
	start := strings.Index(css, "/* One rule for the cards of the dock")
	end := strings.Index(css, "/* A card of the dock: its heading")
	if start < 0 || end < start {
		t.Fatal("app.css lacks the rules of the dock's cards")
	}
	dock := css[start:end]
	for _, want := range []string{
		".bedit > .bwork > .bbody {\n    flex: 1 0 auto;",
		".bdev-wide .bdock { flex: 1 0 auto; }",
		".bdock > .bselcard,\n  .bdock > .boptcard { flex: 0 0 auto; }",
		".bdock > .bstepcard {\n    flex: 1 0 auto;",
		".bdock > .bstepcard > .bsteps { flex: 0 0 auto; }",
	} {
		if !strings.Contains(dock, want) {
			t.Errorf("the dock's rules lack %q", want)
		}
	}
	for _, not := range []string{"overflow", "max-height", "min-height: 0", "minmax(0,", ":has(> .bmenu"} {
		if strings.Contains(dock, not) {
			t.Errorf("the dock's rules have %q: a card would shrink or scroll inside", not)
		}
	}
}
