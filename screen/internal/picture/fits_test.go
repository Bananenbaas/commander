// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"errors"
	"strings"
	"testing"
)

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

func TestCutTitleKeepsWhatFits(t *testing.T) {
	for _, font := range []string{"", DefaultFont, "Orbitron", "Rajdhani SemiBold", "Share Tech Mono"} {
		for _, size := range []string{"", SizeSmall, SizeMedium, SizeLarge} {
			for _, title := range []string{"", "Fuel", "AVeryLongNameWithout", "Ship lights: toggle", "Microsoft Flight", "Operator mode: guns", "Gravity compensation", strings.Repeat("W", 60)} {
				s := Style{Title: title, TitleSize: size, Font: font}
				cut, err := CutTitle(s)
				if err != nil {
					t.Fatal(err)
				}
				s.Title = cut
				if ok, err := TitleFits(s); !ok || err != nil || !strings.HasPrefix(title, cut) {
					t.Errorf("%q in %q at %q is cut to %q, which fits: %v, %v", title, font, size, cut, ok, err)
				}
				if cut == title {
					continue
				}
				s.Title = title[:len(cut)+1]
				if ok, _ := TitleFits(s); ok {
					t.Errorf("%q in %q at %q is cut to %q, though %q fits", title, font, size, cut, s.Title)
				}
			}
		}
	}
	if _, err := CutTitle(Style{Title: "Fuel", TitleSize: "huge"}); err == nil {
		t.Error("an unknown size is taken")
	}
}
