// SPDX-License-Identifier: GPL-2.0-or-later

package gameswitch

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// TestFindByFile: a switch that names a file finds its game profile by the
// file after a rename, and by name when no game profile has the file.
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

// TestPin: a switch made by name is pinned to the file of the game profile
// found, or to Desktop, only while it is still the switch.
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
	none.Pin(p, g) // a nil Switch ignores it
}
