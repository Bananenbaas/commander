// SPDX-License-Identifier: GPL-2.0-or-later

package gameswitch

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// TestWhy: the reason names who switched by hand, the game whose program
// started last, or that none runs, and a game whose program ended; never a
// program's name.
func TestWhy(t *testing.T) {
	games := []layout.Game{{Name: "Star Citizen", Program: "StarCitizen.exe"}, {Name: "DayZ", Program: "DayZ_x64.exe"}}
	s := New(LeadNone)
	for _, c := range []struct {
		name        string
		pick        *Pick
		order, was  []string
		before, out string
	}{
		{"nothing runs", nil, nil, nil, "", "no game profile's program runs"},
		{"a game started", nil, []string{"StarCitizen.exe"}, nil, "", "its program runs and started last"},
		{"a game ended", nil, nil, []string{"StarCitizen.exe"}, "Star Citizen", "no game profile's program runs; the program of Star Citizen ended"},
		{"another runs on", nil, []string{"DayZ_x64.exe"}, []string{"StarCitizen.exe", "DayZ_x64.exe"}, "Star Citizen", "its program runs and started last; the program of Star Citizen ended"},
		{"by hand, never ran", nil, []string{"DayZ_x64.exe"}, nil, "Star Citizen", "its program runs and started last"},
		{"on the KB7", &Pick{Name: "DayZ", By: ByKB7}, nil, nil, "", "switched by hand, on the KB7 itself"},
		{"a button", &Pick{Desktop: true, By: ByButton}, nil, nil, "", "switched by hand, by a button's Switch game profile step"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s.pick, s.has = Pick{}, false
			if c.pick != nil {
				s.Set(*c.pick)
			}
			if got := Why(s, games, nil, c.order, c.before, c.was); got != c.out {
				t.Errorf("Why = %q, want %q", got, c.out)
			}
		})
	}
}
