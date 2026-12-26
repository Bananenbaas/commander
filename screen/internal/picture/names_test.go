// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"strings"
	"testing"
	"time"
)

var bothPlaces = map[string]Place{"in the band": {}, "in the middle": {X: 0.5, Y: 0.5, Set: true}}

func fitName(t *testing.T, s Style) Style {
	t.Helper()
	title, size, err := FitName(s)
	if err != nil {
		t.Fatalf("%q at %q: %v", s.Title, s.TitleSize, err)
	}
	s.Title, s.TitleSize = title, size
	if ok, err := TitleFits(s); !ok || err != nil {
		t.Errorf("%q at %q doesn't fit: %v", title, size, err)
	}
	return s
}

func TestNameOfAnAction(t *testing.T) {
	type fit struct{ title, size string }
	for name, want := range map[string]struct{ band, middle fit }{
		"Refuel":                                       {fit{"Refuel", ""}, fit{"Refuel", ""}},
		"Cargo hatch: toggle":                          {fit{"Cargo hatch: toggle", ""}, fit{"Cargo hatch: toggle", ""}},
		"Gravity compensation":                         {fit{"Gravity compensation", ""}, fit{"Gravity compensation", ""}},
		"Gravity compensation\nOn":                     {fit{"Gravity compensation\nOn", ""}, fit{"Gravity compensation\nOn", ""}},
		"Main reactor coolant pump":                    {fit{"Main reactor coolant pump", SizeSmall}, fit{"Main reactor coolant pump", SizeSmall}},
		"Activate docking module 1":                    {fit{"Activate docking module 1", SizeSmall}, fit{"Activate docking module 1", SizeSmall}},
		"Radio push to talk (nearby only)":             {fit{"Radio push to talk\n(nearby only)", ""}, fit{"Radio push to talk\n(nearby only)", ""}},
		"Cargo winch: lift or lower the load":          {fit{"Cargo winch\nlift or lower the load", ""}, fit{"Cargo winch\nlift or lower the load", SizeSmall}},
		"Cargo winch: switch from lifting to lowering": {fit{"Cargo winch: switch from\nlifting to lowering", ""}, fit{"Cargo winch: switch\nfrom lifting to lowering", SizeSmall}},
		"Cargo winch: choose whether the heavy cargo load in the hold goes up or down": {fit{"Cargo winch\nin the hold goes up or down", SizeSmall}, fit{"Cargo winch\nhold goes up or down", SizeSmall}},
	} {
		for place, c := range map[string]struct {
			at   Place
			want fit
		}{"in the band": {Place{}, want.band}, "in the middle": {bothPlaces["in the middle"], want.middle}} {
			if got := fitName(t, Style{Title: name, TitleAt: c.at}); got.Title != c.want.title || got.TitleSize != c.want.size {
				t.Errorf("%q %s became %q at %q, want %q at %q", name, place, got.Title, got.TitleSize, c.want.title, c.want.size)
			}
		}
	}
}

func TestNamesThatDifferAtTheEndStayApart(t *testing.T) {
	for _, start := range []string{"Module ", "Activate docking module ", "Activate the docking module of turret ", "Activate the docking module of the large remote cargo turret number "} {
		for place, at := range bothPlaces {
			for _, size := range allSizes {
				for _, font := range Fonts() {
					seen := map[string]string{}
					for _, end := range []string{"1", "2", "3", "12"} {
						got := fitName(t, Style{Title: start + end, TitleAt: at, TitleSize: size, Font: font})
						if other := seen[got.Title]; other != "" {
							t.Errorf("%q and %q %s at %q in %q both became %q", start+end, other, place, size, font, got.Title)
						}
						seen[got.Title] = start + end
						if words := strings.Fields(got.Title); !strings.HasPrefix(start, words[0]) || words[len(words)-1] != end {
							t.Errorf("%q became %q", start+end, got.Title)
						}
					}
				}
			}
		}
	}
}

func TestAChosenSizeOfANameStays(t *testing.T) {
	for _, size := range []string{SizeSmall, SizeMedium, SizeLarge} {
		for _, name := range []string{"Activate docking module 1", "Cargo winch: switch between lifting and lowering", "The large remote cargo turret distance\nDecrease", "Refuel"} {
			if got := fitName(t, Style{Title: name, TitleSize: size}); got.TitleSize != size {
				t.Errorf("%q at %q became %q", name, size, got.TitleSize)
			}
		}
	}
}

func TestALongSetKeepsItsChoice(t *testing.T) {
	for place, at := range bothPlaces {
		for _, choice := range []string{"Increase", "Decrease"} {
			got := fitName(t, Style{Title: "The large remote cargo turret distance\n" + choice, TitleAt: at})
			if set, end, _ := strings.Cut(got.Title, "\n"); end != choice || len(set) < 12 || !strings.HasPrefix("The large remote cargo turret distance", set+" ") {
				t.Errorf("%s: %q", place, got.Title)
			}
		}
	}
}

func TestNamesWithoutSpaces(t *testing.T) {
	long := strings.Repeat("Turbo", 20)
	for place, at := range bothPlaces {
		for _, name := range []string{long, long + ": on", "On " + long, long + "\nOn", "On\n" + long} {
			if got := fitName(t, Style{Title: name, TitleAt: at}); len(got.Title) < 15 {
				t.Errorf("%q %s became %q", name, place, got.Title)
			}
		}
	}
}

func TestAVeryLongNameTakesNoTime(t *testing.T) {
	for _, name := range []string{strings.Repeat("a b ", 1<<18), strings.Repeat("W", 1<<20), strings.Repeat(" ", 1<<20), "a: " + strings.Repeat("b ", 1<<19)} {
		from := time.Now()
		if _, _, err := FitName(Style{Title: name}); err != nil {
			t.Error(err)
		}
		if took := time.Since(from); took > 20*time.Second {
			t.Errorf("%.5q took %v", name, took)
		}
	}
}

func TestANameInAFontThatIsGone(t *testing.T) {
	if _, _, err := FitName(Style{Title: "Refuel", Font: "missing.ttf"}); err == nil {
		t.Error("a font that is gone is taken")
	}
}

func TestLongChoicesOfASetStayApart(t *testing.T) {
	for _, choices := range [][]string{
		{"Switch the auxiliary hydraulic pump on", "Switch the auxiliary hydraulic pump off"},
		{"Increase the pressure of the auxiliary hydraulic pump", "Decrease the pressure of the auxiliary hydraulic pump"},
	} {
		for place, at := range bothPlaces {
			for _, size := range allSizes {
				for _, font := range Fonts() {
					seen := map[string]string{}
					for _, choice := range choices {
						got := fitName(t, Style{Title: "Hydraulics\n" + choice, TitleAt: at, TitleSize: size, Font: font}).Title
						if other := seen[got]; other != "" {
							t.Errorf("%q and %q %s at %q in %q both became %q", choice, other, place, size, font, got)
						}
						seen[got] = choice
						words, left := strings.Fields(choice), strings.Fields(got)
						over, isPlain := left[0], font == DefaultFont
						if left[len(left)-1] != words[len(words)-1] || over != "Hydraulics" && (isPlain || over != words[0]) {
							t.Errorf("%q %s at %q in %q became %q", choice, place, size, font, got)
						}
					}
				}
			}
		}
	}
}
