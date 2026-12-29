// SPDX-License-Identifier: GPL-2.0-or-later

package gameswitch

import (
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const (
	LeadNone = "none"
	LeadKB7  = "kb7"
)

func ValidLead(l string) bool { return l == LeadNone || l == LeadKB7 }

const (
	ByKB7    = "kb7"
	ByButton = "button"
)

type Pick struct {
	Desktop bool
	Name    string
	File    string
	Program string
	By      string
}

type Switch struct {
	mu      sync.Mutex
	lead    string
	pick    Pick
	has     bool
	seen    map[string]bool
	order   []string
	watches []chan struct{}
}

func New(lead string) *Switch {
	if !ValidLead(lead) {
		lead = LeadNone
	}
	return &Switch{lead: lead, seen: map[string]bool{}}
}

func (s *Switch) Lead() string {
	if s == nil {
		return LeadNone
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lead
}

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

func (s *Switch) Leads(device string) bool {
	return device != LeadNone && s.Lead() == device
}

func (s *Switch) Set(p Pick) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pick, s.has = p, true
	s.notify()
}

func (s *Switch) Get() (Pick, bool) {
	if s == nil {
		return Pick{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pick, s.has
}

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

func (s *Switch) Order(prev []string, running map[string]bool, games []layout.Game) []string {
	if s == nil {
		return layout.StartOrder(prev, running, games)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	known, runs := map[string]bool{}, map[string]bool{}
	maps.Copy(runs, running)
	for _, g := range games {
		known[g.Program] = true
	}
	for _, p := range s.order {
		if !known[p] {
			runs[p] = true
		}
	}
	s.order = layout.StartOrder(s.order, runs, games)
	return slices.DeleteFunc(slices.Clone(s.order), func(p string) bool { return !known[p] })
}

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

func (s *Switch) Pin(p Pick, g *layout.Game) {
	if s == nil || p.Desktop || g == nil && p.File != "" {
		return
	}
	now := p
	switch {
	case g == nil:
		now.Desktop = true
	case g.File != "":
		now.File, now.Program = g.File, g.Program
	default:
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.has && s.pick == p {
		s.pick = now
	}
}

func (s *Switch) SwitchTo(name string) error {
	s.Set(Pick{Name: name, By: ByButton})
	return nil
}

func (s *Switch) notify() {
	for _, ch := range s.watches {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func DesktopName(desktop *layout.Game) string {
	if desktop != nil && desktop.Name != "" {
		return desktop.Name
	}
	return "Desktop"
}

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
		for i := range games {
			if p.Program != "" && strings.EqualFold(games[i].Program, p.Program) {
				return &games[i], true
			}
		}
		return nil, false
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

func (s *Switch) Current(games []layout.Game, desktop *layout.Game, order []string) *layout.Game {
	if p, ok := s.Get(); ok {
		if g, found := Find(p, games, desktop); found {
			s.Pin(p, g)
			return g
		}
	}
	if len(order) == 0 {
		return nil
	}
	for i := range games {
		if games[i].Program == order[0] {
			return &games[i]
		}
	}
	return nil
}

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

func UsingKB7(cfg *layout.Config, n byte) (p Pick, ok bool) {
	if cfg.DesktopProfile() == n {
		return Pick{Desktop: true, By: ByKB7}, true
	}
	if p = OnKB7(cfg, n); p == (Pick{}) {
		return p, false
	}
	p.By = ByKB7
	return p, true
}

func OnKB7(cfg *layout.Config, n byte) Pick {
	if d := cfg.Desktop; d != nil && cfg.DesktopProfile() == n {
		return Pick{Name: DesktopName(d), File: d.File}
	}
	for _, g := range cfg.Games {
		if g.KB7 != nil && *g.KB7 == n {
			return pickOf(g)
		}
	}
	return Pick{}
}

func pickOf(g layout.Game) Pick { return Pick{Name: g.Name, File: g.File, Program: g.Program} }

func Active(cfg *layout.Config, name string) Pick {
	for _, g := range cfg.Games {
		if g.Name == name {
			return pickOf(g)
		}
	}
	return Pick{}
}
