// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"context"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

func (h *harness) game(what, name string) {
	h.t.Helper()
	h.until(what, func() bool {
		s := h.status()
		return s.Connected && s.Game == name
	})
}

func TestStatusNamesTheActiveGameProfile(t *testing.T) {
	sw := gameswitch.New(gameswitch.LeadNone)
	h := start(t, switchSetup(), func(h *harness) { h.sw = sw })
	h.game("Desktop", "")
	h.setRunning(scOn2.Program, true)
	h.game("the game that started", "Star Citizen")
	h.setRunning(dayZOn3.Program, true)
	h.game("the game started last", "DayZ")
	sw.Set(gameswitch.Pick{Name: "star citizen", By: gameswitch.ByButton})
	h.game("the game profile switched to by hand", "Star Citizen")
	sw.Set(gameswitch.Pick{Name: "Desktop", By: gameswitch.ByButton})
	h.game("Desktop, switched to by hand", "")
	h.setRunning(dayZOn3.Program, false)
	h.game("the game that still runs, after the switch ended", "Star Citizen")

	renamed := scOn2
	renamed.Name = "SC"
	h.mu.Lock()
	h.setup = setupWith(h.setup.Pad.Buttons, renamed, dayZOn3)
	h.mu.Unlock()
	h.reload <- struct{}{}
	h.game("the new name", "SC")

	h.setRunning(scOn2.Program, false)
	h.game("Desktop again", "")
}

func TestGameChangesWhileTheKeysStay(t *testing.T) {
	other := layout.Game{Name: "Elite", Program: "Elite.exe", File: "profiles/elite.toml"}
	h := start(t, setupWith(map[string][]layout.Button{"desktop.toml": {tapButton(0, "a.exe")}}, starCitizen, other), nil)
	h.game("Desktop", "")
	h.quiet()
	before := len(h.pad.writes())
	h.setRunning(starCitizen.Program, true)
	h.game("Star Citizen", "Star Citizen")
	h.setRunning(other.Program, true)
	h.game("Elite", "Elite")
	h.quiet()
	if n := len(h.pad.writes()[before:]); n != 0 {
		t.Fatalf("%d reports sent for game profiles that show Desktop's buttons", n)
	}
}

func TestAnotherDefaultProfile(t *testing.T) {
	def := layout.Game{Name: "Elite", File: "profiles/elite.toml"}
	desktop := layout.Game{Name: "Desktop", Program: "Home.exe", File: "profiles/desktop.toml"}
	setup := setupWith(map[string][]layout.Button{
		"elite.toml":   {tapButton(0, "a.exe")},
		"desktop.toml": {tapButton(1, "b.exe")},
	}, starCitizen, desktop)
	setup.Desktop = &def
	h := start(t, setup, nil)
	h.game("the default profile", "")
	h.quiet()
	before := len(h.pad.writes())
	h.setRunning(starCitizen.Program, true)
	h.game("Star Citizen", "Star Citizen")
	h.quiet()
	if n := len(h.pad.writes()[before:]); n != 0 {
		t.Fatalf("%d reports sent for a game profile that shows the default profile's buttons", n)
	}
	h.setRunning(desktop.Program, true)
	h.game("Desktop", "Desktop")
	h.until("Desktop's own pictures", func() bool { return keysSent(h.pad.writes()[before:]) == Keys })
	h.setRunning(desktop.Program, false)
	h.setRunning(starCitizen.Program, false)
	h.game("the default profile again", "")
	h.until("the default profile's pictures", func() bool { return keysSent(h.pad.writes()[before:]) == 2*Keys })
}

func TestNoGameWhileNotInUse(t *testing.T) {
	h := start(t, switchSetup(), nil)
	h.setRunning(scOn2.Program, true)
	h.game("Star Citizen", "Star Citizen")
	h.setRunning(procs.BaseCamp[0], true)
	h.until("Base Camp", func() bool { return h.status().BaseCamp })
	if s := h.status(); s.Connected || s.Game != "" {
		t.Fatalf("left to Base Camp: %+v", s)
	}
	h.setRunning(procs.BaseCamp[0], false)
	h.game("Star Citizen again", "Star Citizen")

	h.locks <- true
	h.setRunning(dayZOn3.Program, true)
	h.game("the game started while Windows is locked", "DayZ")
}

func TestTheDisplayPadHasTheOrderTheKB7Saw(t *testing.T) {
	sw := gameswitch.New(gameswitch.LeadNone)
	cfg := &layout.Config{Games: []layout.Game{scOn2, dayZOn3}}
	ctx, cancel := context.WithCancel(context.Background())
	running := map[string]bool{scOn2.Program: true}
	games := make(chan string, 8)
	done := make(chan error, 1)
	var mu sync.Mutex
	go func() {
		done <- run.Run(ctx, cfg, run.Deps{
			Open: func() (run.Keyboard, error) { return &fakeKB7{events: make(chan any)}, nil },
			Running: func([]string) (map[string]bool, error) {
				mu.Lock()
				defer mu.Unlock()
				return maps.Clone(running), nil
			},
			Exec: &action.Executor{}, Poll: 20 * time.Millisecond, Switch: sw,
			Status: func(s run.Status) {
				if s.Waiting == "" {
					games <- s.Game
				}
			},
		})
	}()
	for _, g := range []layout.Game{scOn2, dayZOn3} {
		mu.Lock()
		running[g.Program] = true
		mu.Unlock()
		if got := <-games; got != g.Name {
			t.Fatalf("the KB7 has %q, want %q", got, g.Name)
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	h := start(t, switchSetup(), func(h *harness) {
		h.sw = sw
		h.running[scOn2.Program], h.running[dayZOn3.Program] = true, true
	})
	h.until("the DisplayPad connected", func() bool { return h.status().Connected })
	if got := h.status().Game; got != "DayZ" {
		t.Errorf("the DisplayPad has %q, want DayZ, the game the KB7 saw start last", got)
	}
}
