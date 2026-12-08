// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// offGame is the program of a game profile that is not on the KB7.
const offGame = "off.exe"

// offConfig is testConfig with the game profile "Off", which is not on the
// KB7, and on game.exe's profile 2 a button that switches to it (position 9).
func offConfig() *layout.Config {
	cfg := testConfig()
	cfg.Games = append(cfg.Games, layout.Game{Name: "Off", Program: offGame})
	for i := range cfg.Profiles {
		if p := &cfg.Profiles[i]; p.Number == 2 {
			p.Buttons = append(p.Buttons, tapButton(9, action.SwitchGame{Name: "Off"}))
		}
	}
	return cfg
}

// TestGameNotOnTheKB7ShowsTheDefaultProfile: a game profile that is not on
// the KB7 has the default profile there (docs/design/one-profile.md). Its
// game started over a game that is on the KB7 switches the keyboard to the
// desktop's profile, where it used to stay on the other game's; when it
// ends, the other game's profile comes back.
func TestGameNotOnTheKB7ShowsTheDefaultProfile(t *testing.T) {
	test(t, func(h *harness) {
		h.running[game] = true
		h.onPoll[1] = func() { h.running[offGame] = true }
		h.onPoll[2] = func() { h.running[offGame] = false }
		h.onPoll[3] = h.cancel
		h.run(offConfig())
		h.want("poll", "open", "notify", "fresh 2",
			"poll", "switch 0",
			"poll", "switch 2",
			"poll", "close")
		h.wantLogged(1, "switching to profile 0")
	})
}

// TestSwitchToAGameNotOnTheKB7ShowsTheDefaultProfile: a "Switch game
// profile" step to a game profile that is not on the KB7 switches the
// keyboard to the desktop's profile, and the status names that game
// profile; before, the running games decided.
func TestSwitchToAGameNotOnTheKB7ShowsTheDefaultProfile(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadNone)
		h.running[game] = true
		h.scripts = [][]item{tap(9)}
		h.onPoll[2] = h.cancel
		h.run(offConfig())
		h.want("poll", "open", "notify", "fresh 2", "switch 0", "poll", "poll", "close")
		h.wantPick(gameswitch.Pick{Name: "Off", By: gameswitch.ByButton}, true)
		if st := h.shown(); st.Profile != 0 || st.Game != "Off" {
			t.Errorf("status %+v, want profile 0 and the game profile Off", st)
		}
	})
}
