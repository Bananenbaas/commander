// SPDX-License-Identifier: GPL-2.0-or-later

package gameswitch

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestFindByFile(t *testing.T) {
	desktop := &layout.Game{Name: "Desktop", File: "cfg/profiles/desktop.toml"}
	games := []layout.Game{
		{Name: "Star Citizen", File: "cfg/profiles/sc.toml"},
		{Name: "Star Citizens", File: "cfg/profiles/other.toml"},
	}
	if g, ok := Find(Pick{Name: "Star Citizens", File: "cfg/profiles/SC.toml"}, games, desktop); !ok || g == nil || g.Name != "Star Citizen" {
		t.Errorf("by file: %+v %v", g, ok)
	}
	if g, ok := Find(Pick{Name: "Star Citizens", File: "cfg/profiles/gone.toml"}, games, desktop); !ok || g == nil || g.Name != "Star Citizens" {
		t.Errorf("by name: %+v %v", g, ok)
	}
	if g, ok := Find(Pick{Name: "Old", File: "cfg/profiles/desktop.toml"}, games, desktop); !ok || g != nil {
		t.Errorf("the default profile's file: %+v %v", g, ok)
	}
	if _, ok := Find(Pick{Name: "Old", File: "cfg/profiles/gone.toml"}, games, desktop); ok {
		t.Error("a deleted game profile was found")
	}
}

func TestPin(t *testing.T) {
	s := New(LeadNone)
	g := &layout.Game{Name: "SC", File: "cfg/profiles/sc.toml"}
	p := Pick{Name: "sc", By: ByButton}
	s.Set(p)
	s.Pin(Pick{Name: "other", By: ByButton}, g)
	if got, _ := s.Get(); got != p {
		t.Fatalf("pinned another switch: %+v", got)
	}
	s.Pin(p, g)
	if got, _ := s.Get(); got != (Pick{Name: "sc", File: g.File, By: ByButton}) {
		t.Errorf("pinned %+v", got)
	}
	d := Pick{Name: "desktop", By: ByButton}
	s.Set(d)
	s.Pin(d, nil)
	if got, _ := s.Get(); got != (Pick{Desktop: true, Name: "desktop", By: ByButton}) {
		t.Errorf("pinned to Desktop: %+v", got)
	}
	var none *Switch
	none.Pin(p, g)
}

func TestPinIsNotSignalled(t *testing.T) {
	s := New(LeadNone)
	p := Pick{Name: "sc", By: ByButton}
	s.Set(p)
	ch, stop := s.Watch()
	defer stop()
	s.Pin(p, &layout.Game{Name: "SC", File: "cfg/profiles/sc.toml"})
	if got, _ := s.Get(); got.File == "" {
		t.Fatalf("not pinned: %+v", got)
	}
	if signalled(ch) {
		t.Error("the watchers were told of a switch to the same game profile")
	}
}
