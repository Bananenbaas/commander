// SPDX-License-Identifier: GPL-2.0-or-later

package gameswitch

import (
	"slices"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func kb7(n byte) *byte { return &n }

func signalled(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestSwitchHoldsUntilAGameStartsOrEnds(t *testing.T) {
	s := New(LeadNone)
	ch, stop := s.Watch()
	defer stop()
	programs := []string{"sc.exe", "dayz.exe"}
	s.Seen(programs, map[string]bool{"sc.exe": true})
	s.Set(Pick{Name: "DayZ", By: ByButton})
	if !signalled(ch) {
		t.Fatal("a switch was not signalled")
	}
	if s.Seen([]string{"SC.exe", "Elite.exe"}, map[string]bool{"SC.exe": true, "Elite.exe": true}) {
		t.Fatal("a poll that saw no game start or end ended the switch")
	}
	if p, ok := s.Get(); !ok || p.Name != "DayZ" {
		t.Fatalf("switch %+v %v", p, ok)
	}
	if signalled(ch) {
		t.Fatal("signalled without a change")
	}
	if !s.Seen(programs, map[string]bool{}) {
		t.Fatal("a game that ended did not end the switch")
	}
	if _, ok := s.Get(); ok {
		t.Fatal("the switch is still there")
	}
	if !signalled(ch) {
		t.Fatal("the end was not signalled")
	}
	if s.Seen([]string{"sc.exe"}, map[string]bool{}) || signalled(ch) {
		t.Fatal("the end counted twice")
	}
	s.Set(Pick{Desktop: true, By: ByKB7})
	if !s.Seen(programs, map[string]bool{"dayz.exe": true}) {
		t.Fatal("a game that started did not end the switch")
	}
	s.Set(Pick{Name: "A", By: ByButton})
	s.Set(Pick{Name: "B", By: ByKB7})
	if p, _ := s.Get(); p != (Pick{Name: "B", By: ByKB7}) {
		t.Fatalf("switch %+v", p)
	}
	stop()
	signalled(ch)
	s.Set(Pick{Name: "C"})
	if signalled(ch) {
		t.Fatal("signalled after stop")
	}
}

func TestLead(t *testing.T) {
	if s := New("g703"); s.Lead() != LeadNone {
		t.Fatalf("an unknown lead: %q", s.Lead())
	}
	s := New(LeadKB7)
	if !s.Leads(LeadKB7) || s.Leads(LeadNone) {
		t.Fatal("the KB7 does not lead")
	}
	s.Set(Pick{Name: "DayZ"})
	s.SetLead(LeadNone)
	if s.Leads(LeadKB7) {
		t.Fatal("the KB7 still leads")
	}
	if _, ok := s.Get(); !ok {
		t.Fatal("changing the lead ended the switch")
	}
	s.SetLead("mouse")
	if s.Lead() != LeadNone {
		t.Fatalf("an unknown lead: %q", s.Lead())
	}
}

func TestNilSwitch(t *testing.T) {
	var s *Switch
	s.Set(Pick{Name: "DayZ"})
	s.SetLead(LeadKB7)
	if _, ok := s.Get(); ok || s.Leads(LeadKB7) || s.Seen([]string{"a"}, map[string]bool{"a": true}) {
		t.Fatal("a nil Switch keeps something")
	}
	ch, stop := s.Watch()
	stop()
	if ch != nil {
		t.Fatal("a nil Switch signals")
	}
	if err := s.SwitchTo("DayZ"); err != nil {
		t.Fatal(err)
	}
}

func TestSwitchTo(t *testing.T) {
	s := New(LeadNone)
	if err := s.SwitchTo("Star Citizen"); err != nil {
		t.Fatal(err)
	}
	if p, ok := s.Get(); !ok || p != (Pick{Name: "Star Citizen", By: ByButton}) {
		t.Fatalf("switch %+v %v", p, ok)
	}
}

func TestFind(t *testing.T) {
	games := []layout.Game{{Name: "Star Citizen", Program: "sc.exe"}, {Name: "DayZ", Program: "dayz.exe"}}
	for _, c := range []struct {
		p       Pick
		desktop *layout.Game
		want    string
		ok      bool
	}{
		{Pick{Desktop: true}, nil, "", true},
		{Pick{Name: "desktop"}, nil, "", true},
		{Pick{Name: "Home"}, &layout.Game{Name: "Home"}, "", true},
		{Pick{Name: "Desktop"}, &layout.Game{Name: "Home"}, "", false},
		{Pick{Name: "dayz"}, nil, "DayZ", true},
		{Pick{Name: "Star Citizen"}, nil, "Star Citizen", true},
		{Pick{Name: "Elite"}, nil, "", false},
	} {
		g, ok := Find(c.p, games, c.desktop)
		got := ""
		if g != nil {
			got = g.Name
		}
		if ok != c.ok || got != c.want {
			t.Errorf("Find(%+v) = %q %v, want %q %v", c.p, got, ok, c.want, c.ok)
		}
	}
}

func TestUsingKB7(t *testing.T) {
	cfg := &layout.Config{
		Profiles: []layout.Profile{{Number: 0}, {Number: 1}, {Number: 2}},
		Games: []layout.Game{
			{Name: "Star Citizen", Program: "sc.exe", KB7: kb7(1)},
			{Name: "Squadron", Program: "sq.exe", KB7: kb7(1)},
			{Name: "Notes", Program: "notes.exe"},
		},
		Desktop: &layout.Game{Name: "Desktop", KB7: kb7(0)},
	}
	for n, want := range map[byte]Pick{
		0: {Desktop: true, By: ByKB7},
		1: {Name: "Star Citizen", Program: "sc.exe", By: ByKB7},
	} {
		if p, ok := UsingKB7(cfg, n); !ok || p != want {
			t.Errorf("profile %d: %+v %v, want %+v", n, p, ok, want)
		}
	}
	for _, n := range []byte{2, 4} {
		if p, ok := UsingKB7(cfg, n); ok {
			t.Errorf("profile %d: %+v, want none", n, p)
		}
	}
}

func TestOrderIsSharedAndOutlivesALoop(t *testing.T) {
	a, b := layout.Game{Name: "A", Program: "a.exe"}, layout.Game{Name: "B", Program: "b.exe"}
	both := []layout.Game{a, b}
	runs := func(ps ...string) map[string]bool {
		m := map[string]bool{"a.exe": false, "b.exe": false}
		for _, p := range ps {
			m[p] = true
		}
		return m
	}
	s := New(LeadNone)
	for _, c := range []struct {
		what    string
		running map[string]bool
		games   []layout.Game
		want    []string
	}{
		{"A runs", runs("a.exe"), both, []string{"a.exe"}},
		{"B started", runs("a.exe", "b.exe"), both, []string{"b.exe", "a.exe"}},
		{"a loop that does not know B yet", map[string]bool{"a.exe": true}, []layout.Game{a}, []string{"a.exe"}},
		{"both known again", runs("a.exe", "b.exe"), both, []string{"b.exe", "a.exe"}},
		{"B ended", runs("a.exe"), both, []string{"a.exe"}},
		{"nothing runs", runs(), both, nil},
	} {
		if got := s.Order(nil, c.running, c.games); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
	var none *Switch
	if got := none.Order([]string{"b.exe"}, runs("a.exe", "b.exe"), both); !slices.Equal(got, []string{"a.exe", "b.exe"}) {
		t.Errorf("without a Switch: %q", got)
	}
}
