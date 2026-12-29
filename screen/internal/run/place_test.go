// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
)

func TestSwitchByHandDuringTheConnectIsFollowed(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadNone)
		h.resume = &Resume{Profile: 4, Active: true}
		h.notifyErr = func(int) error {
			h.sw.Set(gameswitch.Pick{Name: game, By: gameswitch.ByButton})
			return nil
		}
		h.onPoll[2] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "switch 2", "poll", "poll", "close")
	})
}

func TestMovedPlaceIsLogged(t *testing.T) {
	test(t, func(h *harness) {
		cfg := testConfig()
		cfg.Games[0].File = "game.toml"
		h.resume = &Resume{Profile: 4, Active: true, Game: gameswitch.Pick{Name: cfg.Games[0].Name, File: "game.toml"}}
		h.onPoll[1] = h.cancel
		h.run(cfg)
		h.want("poll", "open", "notify", "switch 2", "poll", "close")
		h.wantLogged(1, "the game profile of profile 4 moved: switching to profile 2")
		h.wantLogged(0, "keeping")
	})
}

func TestLostPlaceIsLogged(t *testing.T) {
	test(t, func(h *harness) {
		h.resume = &Resume{Profile: 4, Active: true, Game: gameswitch.Pick{Name: "Gone", File: "gone.toml"}}
		h.onPoll[1] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "switch 0", "poll", "close")
		h.wantLogged(1, "profile 4 no longer has its game profile: switching to profile 0")
		h.wantLogged(0, "keeping")
	})
}
