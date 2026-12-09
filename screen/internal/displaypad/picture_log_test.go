// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// A key whose picture cannot be drawn is logged once while the same error
// repeats, again when the error changes, and again after it drew well.
func TestPictureErrorLoggedOnce(t *testing.T) {
	book := &logBook{}
	l := &loop{logf: book.logf, setup: &Setup{Pad: &layout.Pad{Buttons: map[string][]layout.Button{}}}}
	dir := t.TempDir()
	set := func(pic string) {
		l.setup.Pad.Buttons["f"] = []layout.Button{{Position: 3, Picture: pic}}
	}
	count := func() int {
		n := 0
		for _, s := range book.all() {
			if strings.Contains(s, "the picture cannot be drawn") {
				n++
			}
		}
		return n
	}
	set(dir + "/missing1.png")
	for i := 0; i < 20; i++ {
		l.keyImage("f", 3)
	}
	if count() != 1 {
		t.Fatalf("%d lines for a repeating error, want 1", count())
	}
	set(dir + "/missing2.png")
	l.keyImage("f", 3)
	l.keyImage("f", 3)
	if count() != 2 {
		t.Errorf("%d lines after the error changed, want 2", count())
	}
	l.setup.Pad.Buttons["f"] = []layout.Button{{Position: 3, Title: "ok"}}
	l.keyImage("f", 3)
	set(dir + "/missing2.png")
	l.keyImage("f", 3)
	if count() != 3 {
		t.Errorf("%d lines after it drew well in between, want 3", count())
	}
}
