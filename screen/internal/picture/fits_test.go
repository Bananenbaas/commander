// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"errors"
	"strings"
	"testing"
)

// TestTitleFitsAsRenderDraws: TitleFits says what Render does.
func TestTitleFitsAsRenderDraws(t *testing.T) {
	for _, s := range []Style{
		{Title: ""},
		{Title: "Shields 74"},
		{Title: strings.Repeat("W", 30)},
		{Title: strings.Repeat("W", 12), TitleSize: SizeSmall},
		{Title: strings.Repeat("W", 12), TitleSize: SizeLarge},
	} {
		fits, err := TitleFits(s)
		if err != nil {
			t.Fatal(err)
		}
		_, rerr := Render(s)
		if fits != (rerr == nil) || (rerr != nil && !errors.Is(rerr, ErrTitleTooLong)) {
			t.Errorf("%q at %q: fits %v, render %v", s.Title, s.TitleSize, fits, rerr)
		}
	}
}
