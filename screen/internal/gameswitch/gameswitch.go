// SPDX-License-Identifier: GPL-2.0-or-later

// Package gameswitch keeps the game profile switched to by hand: by the
// device the user follows (Settings, "Follow the profile of"), when its
// profile is changed on the device itself, or by a button's "Switch game
// profile" step. Such a switch holds until a game starts or ends, or
// another switch is made (docs/design/switching-game-profiles.md).
//
// The KB7's loop and the DisplayPad's loop both ask one Switch, so every
// device shows the same game profile. Each loop tells it the games'
// programs it sees running; whichever sees a game start or end first ends
// the switch, and the other then finds it ended. The Switch lives as long
// as Commander, so a loop started anew after a reload does not end it.
package gameswitch

import (
	"strings"
	"sync"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// The devices a user can follow: none, as before there was a choice, or
// the KB7.
const (
	LeadNone = "none"
	LeadKB7  = "kb7"
)

// ValidLead reports whether l is one of the leads.
func ValidLead(l string) bool { return l == LeadNone || l == LeadKB7 }

// Who made a switch.
const (
	ByKB7    = "kb7"    // the KB7's profile was changed on the KB7
	ByButton = "button" // a button's "Switch game profile" step
)

// Pick is a switch made by hand.
type Pick struct {
	// Desktop: the switch is to Desktop. Otherwise it is to the game
	// profile called Name, as Find looks it up.
	Desktop bool
	Name    string
	// File is the game profile's file (layout.Game.File) once it is known:
	// Find then looks the game profile up by its file first, so the switch
	// stays on it when it is renamed. "" until then.
	File string
	// By is who made it: ByKB7 or ByButton.
	By string
}

// Switch is the game profile switched to by hand, and the device that
// leads. A nil *Switch has no switch, no lead, and ignores what it is told.
// It is safe for concurrent use.
type Switch struct {
	mu      sync.Mutex
	lead    string
	pick    Pick
	has     bool
	seen    map[string]bool // the games' programs by lower-case name: running when last seen
	watches []chan struct{}
}

// New returns a Switch without a switch, with lead (LeadNone when it is not
// a valid one).
func New(lead string) *Switch {
	if !ValidLead(lead) {
		lead = LeadNone
	}
	return &Switch{lead: lead, seen: map[string]bool{}}
}

// Lead is the device that leads: LeadNone or LeadKB7.
func (s *Switch) Lead() string {
	if s == nil {
		return LeadNone
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lead
}

// SetLead makes l the device that leads; an unknown l is LeadNone. A
// switch made earlier stays.
func (s *Switch) SetLead(l string) {
	if s == nil {
		return
	}
	if !ValidLead(l) {
		l = LeadNone
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lead = l
}

// Leads reports whether device (LeadKB7) is the device that leads.
func (s *Switch) Leads(device string) bool {
	return device != LeadNone && s.Lead() == device
}

// Set makes p the switch, in place of any earlier one, and tells the
// watchers.
func (s *Switch) Set(p Pick) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pick, s.has = p, true
	s.notify()
}

// Get returns the switch made by hand, and false when there is none.
func (s *Switch) Get() (Pick, bool) {
	if s == nil {
		return Pick{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pick, s.has
}

// Seen tells the Switch which of the games' programs run now: running
// holds the answer for each of programs. A program seen before that started
// or ended since ends the switch made by hand, and the watchers are told.
// A program seen for the first time ends nothing. It reports whether it
// ended a switch.
func (s *Switch) Seen(programs []string, running map[string]bool) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for _, p := range programs {
		if p == "" {
			continue
		}
		key := strings.ToLower(p)
		now := running[p]
		if was, ok := s.seen[key]; ok && was != now {
			changed = true
		}
		s.seen[key] = now
	}
	if !changed || !s.has {
		return false
	}
	s.pick, s.has = Pick{}, false
	s.notify()
	return true
}

// Watch returns a channel that gets a signal whenever a switch is made or
// ended, and the function that stops the signals; signals that come before
// the last one was taken are merged. A nil *Switch returns nil, which never
// signals.
func (s *Switch) Watch() (<-chan struct{}, func()) {
	if s == nil {
		return nil, func() {}
	}
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watches = append(s.watches, ch)
	return ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		for i, w := range s.watches {
			if w == ch {
				s.watches = append(s.watches[:i], s.watches[i+1:]...)
				return
			}
		}
	}
}

// Pin settles the switch p, which Find found as g (nil for Desktop), on the
// game profile itself: on Desktop, or on g's file. Find then finds it also
// after a rename, which a switch made by name (a button's step) would not
// survive. Nothing changes when the switch is no longer p, when p is settled
// already, or when g has no file. The watchers are not told: the switch
// names the same game profile as before.
func (s *Switch) Pin(p Pick, g *layout.Game) {
	if s == nil || p.Desktop || p.File != "" {
		return
	}
	now := p
	switch {
	case g == nil:
		now.Desktop = true
	case g.File != "":
		now.File = g.File
	default:
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.has && s.pick == p {
		s.pick = now
	}
}

// SwitchTo is a button's "Switch game profile" step: it switches to the
// game profile called name (Find looks it up). It never fails; a name that
// no game profile has is logged by the loops. It is action.Executor.Game.
func (s *Switch) SwitchTo(name string) error {
	s.Set(Pick{Name: name, By: ByButton})
	return nil
}

// notify signals every watcher without waiting. s.mu is held.
func (s *Switch) notify() {
	for _, ch := range s.watches {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// DesktopName is the name of Desktop as the sidebar shows it: that of
// profiles/desktop.toml, or "Desktop".
func DesktopName(desktop *layout.Game) string {
	if desktop != nil && desktop.Name != "" {
		return desktop.Name
	}
	return "Desktop"
}

// Find is the game profile p switches to: by its file when p names one and
// a game profile has it, so a renamed game profile is still found, else by
// name, looked up as the sidebar lists them: Desktop first, then games in
// their order, names compared without regard to case. It returns nil and
// true for Desktop, the game and true, or false when no game profile has
// that file or name (it was deleted since, or renamed before p knew its
// file).
func Find(p Pick, games []layout.Game, desktop *layout.Game) (*layout.Game, bool) {
	if p.Desktop {
		return nil, true
	}
	if p.File != "" {
		if desktop != nil && strings.EqualFold(desktop.File, p.File) {
			return nil, true
		}
		for i := range games {
			if strings.EqualFold(games[i].File, p.File) {
				return &games[i], true
			}
		}
	}
	if strings.EqualFold(p.Name, DesktopName(desktop)) {
		return nil, true
	}
	for i := range games {
		if strings.EqualFold(games[i].Name, p.Name) {
			return &games[i], true
		}
	}
	return nil, false
}

// Why says, for the detailed log, why the game profile now is the one it
// is: a switch made by hand (on the KB7 itself, or by a button's step), the
// program of a game profile that runs and started last, or no game's
// program running. order is the games' programs that run, the one started
// last first, as layout.StartOrder keeps them. before is the name of the
// game profile active before ("" for Desktop) and was the order then: when
// its program ran then and no longer runs, that is said too. It names game
// profiles, never programs.
func Why(s *Switch, games []layout.Game, desktop *layout.Game, order []string, before string, was []string) string {
	if p, ok := s.Get(); ok {
		if _, found := Find(p, games, desktop); found {
			if p.By == ByKB7 {
				return "switched by hand, on the KB7 itself"
			}
			return "switched by hand, by a button's Switch game profile step"
		}
	}
	running, ran := map[string]bool{}, map[string]bool{}
	for _, p := range order {
		running[strings.ToLower(p)] = true
	}
	for _, p := range was {
		ran[strings.ToLower(p)] = true
	}
	why := "no game profile's program runs"
	now := ""
	if len(order) > 0 {
		for _, g := range games {
			if strings.EqualFold(g.Program, order[0]) {
				now = g.Name
				why = "its program runs and started last"
				break
			}
		}
	}
	if before != "" && before != now {
		for _, g := range games {
			if g.Name == before && ran[strings.ToLower(g.Program)] && !running[strings.ToLower(g.Program)] {
				return why + "; the program of " + before + " ended"
			}
		}
	}
	return why
}

// UsingKB7 is the switch to the game profile that uses KB7 profile n, the
// one listed first in the sidebar when several do: Desktop when its profile
// is n, else the first game whose kb7 is n. ok is false when no game
// profile uses n.
func UsingKB7(cfg *layout.Config, n byte) (p Pick, ok bool) {
	if cfg.DesktopProfile() == n {
		return Pick{Desktop: true, By: ByKB7}, true
	}
	for _, g := range cfg.Games {
		if g.KB7 != nil && *g.KB7 == n {
			return Pick{Name: g.Name, File: g.File, By: ByKB7}, true
		}
	}
	return Pick{}, false
}
