// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

func switchConfig() *layout.Config {
	cfg := testConfig()
	for i := range cfg.Profiles {
		p := &cfg.Profiles[i]
		switch p.Number {
		case 0:
			p.Buttons = append(p.Buttons,
				tapButton(9, action.SwitchGame{Name: game}),
				tapButton(10, action.SwitchGame{Name: "Desktop"}),
				tapButton(11, action.SwitchGame{Name: "Nope"}))
		case 2:
			p.Buttons = append(p.Buttons, tapButton(9, action.SwitchGame{Name: "desktop"}))
		}
	}
	return cfg
}

func (h *harness) shown() Status {
	h.t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := len(h.statuses) - 1; i >= 0; i-- {
		if st := h.statuses[i]; st.Waiting == "" && st.Profile >= 0 {
			return st
		}
	}
	h.t.Fatal("no status with the keyboard in use")
	return Status{}
}

func (h *harness) wantPick(want gameswitch.Pick, ok bool) {
	h.t.Helper()
	got, has := h.sw.Get()
	if has != ok || got != want {
		h.t.Errorf("switch by hand %+v %v, want %+v %v", got, has, want, ok)
	}
}

func TestKB7LeadsTheGameProfile(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadKB7)
		h.scripts = [][]item{script(event(proto.ProfileChanged{Profile: 2}), tap(3))}
		h.onPoll[2] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 0", "down B", "up B", "poll", "poll", "close")
		h.wantPick(gameswitch.Pick{Name: game, Program: game, By: gameswitch.ByKB7}, true)
		if st := h.shown(); st.Profile != 2 || st.Game != game {
			t.Errorf("status %+v, want profile 2 and the game profile %s", st, game)
		}
		h.wantLogged(1, "profile 2 was chosen on the keyboard: switching to the game profile", game)
	})
}

func TestKB7LeadsToDesktop(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadKB7)
		h.running[game] = true
		h.scripts = [][]item{{event(proto.ProfileChanged{Profile: 0})}}
		h.onPoll[2] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 2", "poll", "poll", "close")
		h.wantPick(gameswitch.Pick{Desktop: true, By: gameswitch.ByKB7}, true)
		if st := h.shown(); st.Profile != 0 || st.Game != "" {
			t.Errorf("status %+v, want profile 0 and Desktop", st)
		}
	})
}

func TestKB7ProfileNoGameUsesChangesNothing(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadKB7)
		h.running[other] = true
		h.scripts = [][]item{{event(proto.ProfileChanged{Profile: 4})}}
		h.onPoll[2] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 3", "poll", "poll", "close")
		h.wantPick(gameswitch.Pick{}, false)
		if st := h.shown(); st.Profile != 4 || st.Game != other {
			t.Errorf("status %+v, want profile 4 and the game profile %s", st, other)
		}
		h.wantLogged(1, "no game profile uses profile 4")
	})
}

func TestFollowNoneDoesNothing(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadNone)
		h.scripts = [][]item{{event(proto.ProfileChanged{Profile: 2})}}
		h.onPoll[2] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 0", "poll", "poll", "close")
		h.wantPick(gameswitch.Pick{}, false)
		if st := h.shown(); st.Profile != 2 || st.Game != "" {
			t.Errorf("status %+v, want profile 2 and Desktop", st)
		}
		h.wantLogged(0, "was chosen on the keyboard")
	})
}

func TestLateConfirmationDoesNotLead(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadKB7)
		h.running[game] = true
		h.scripts = [][]item{{event(proto.ProfileChanged{Profile: 2})}}
		h.onPoll[1] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 2", "poll", "close")
		h.wantPick(gameswitch.Pick{}, false)
	})
}

func TestGameStartAfterTheKB7LedWins(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadKB7)
		h.scripts = [][]item{{event(proto.ProfileChanged{Profile: 3})}}
		h.onPoll[2] = func() { h.running[game] = true }
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 0", "poll", "poll", "switch 2", "poll", "close")
		h.wantPick(gameswitch.Pick{}, false)
		if st := h.shown(); st.Profile != 2 || st.Game != game {
			t.Errorf("status %+v, want profile 2 and the game profile %s", st, game)
		}
	})
}

func TestSwitchGameStepSwitchesTheKB7(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadNone)
		h.scripts = [][]item{tap(9)}
		h.onPoll[2] = func() { h.running[other] = true }
		h.onPoll[3] = h.cancel
		h.run(switchConfig())
		h.want("poll", "open", "notify", "fresh 0", "switch 2", "poll", "poll", "switch 3", "poll", "close")
		h.wantPick(gameswitch.Pick{}, false)
		h.wantLogged(1, "switching to profile 2")
	})
}

func TestSwitchGameStepToDesktop(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadKB7)
		h.running[game] = true
		h.scripts = [][]item{script(tap(9))}
		h.onPoll[1] = func() { h.push(tap(10)...) }
		h.onPoll[2] = h.cancel
		h.run(switchConfig())
		h.want("poll", "open", "notify", "fresh 2", "switch 0", "poll", "poll", "close")
		h.wantPick(gameswitch.Pick{Desktop: true, Name: "Desktop", By: gameswitch.ByButton}, true)
		if st := h.shown(); st.Profile != 0 || st.Game != "" {
			t.Errorf("status %+v, want profile 0 and Desktop", st)
		}
	})
}

func TestSwitchGameStepToUnknownChangesNothing(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadNone)
		h.scripts = [][]item{tap(11)}
		h.onPoll[2] = h.cancel
		h.run(switchConfig())
		h.want("poll", "open", "notify", "fresh 0", "poll", "poll", "close")
		h.wantLogged(1, `no game profile is called "Nope"`)
		if st := h.shown(); st.Profile != 0 || st.Game != "" {
			t.Errorf("status %+v, want profile 0 and Desktop", st)
		}
	})
}

func TestRenamedGameProfileStaysActive(t *testing.T) {
	test(t, func(h *harness) {
		file := filepath.Join("cfg", "profiles", "starcitizens.toml")
		named := func(name string) *layout.Config {
			cfg := testConfig()
			for i := range cfg.Games {
				if cfg.Games[i].Program == game {
					cfg.Games[i].Name, cfg.Games[i].File = name, file
				}
			}
			return cfg
		}
		pick, ok := gameswitch.UsingKB7(named("Star Citizens"), 2)
		if !ok || pick.File != file {
			t.Fatalf("UsingKB7 = %+v %v, want the game profile's file", pick, ok)
		}
		h.sw = gameswitch.New(gameswitch.LeadKB7)
		h.sw.Set(pick)
		h.onPoll[1] = h.cancel
		h.run(named("Star Citizen"))
		h.want("poll", "open", "notify", "fresh 2", "poll", "close")
		h.wantLogged(0, "no game profile is called")
		if st := h.shown(); st.Profile != 2 || st.Game != "Star Citizen" {
			t.Errorf("status %+v, want profile 2 and the game profile Star Citizen", st)
		}
	})
}

func TestSwitchGameStepFollowsARename(t *testing.T) {
	test(t, func(h *harness) {
		file := filepath.Join("cfg", "profiles", "game.toml")
		cfg := switchConfig()
		for i := range cfg.Games {
			if cfg.Games[i].Program == game {
				cfg.Games[i].File = file
			}
		}
		h.sw = gameswitch.New(gameswitch.LeadNone)
		h.scripts = [][]item{tap(9)}
		h.onPoll[2] = h.cancel
		h.run(cfg)
		h.wantPick(gameswitch.Pick{Name: game, File: file, Program: game, By: gameswitch.ByButton}, true)
		renamed := []layout.Game{{Name: "Renamed", Program: game, File: file}}
		if g, ok := gameswitch.Find(mustPick(t, h.sw), renamed, nil); !ok || g.Name != "Renamed" {
			t.Errorf("Find after the rename = %+v %v", g, ok)
		}
	})
}

func mustPick(t *testing.T, sw *gameswitch.Switch) gameswitch.Pick {
	t.Helper()
	p, ok := sw.Get()
	if !ok {
		t.Fatal("no switch by hand")
	}
	return p
}

func TestSwitchGameStepWithoutSwitch(t *testing.T) {
	test(t, func(h *harness) {
		h.scripts = [][]item{tap(9)}
		h.onPoll[1] = h.cancel
		h.run(switchConfig())
		h.want("poll", "open", "notify", "fresh 0", "poll", "close")
		h.wantLogged(1, "switching game profiles is not available here")
	})
}

type hookedAudio struct {
	*fakeAudio
	hook func()
}

func (a hookedAudio) Sessions() (Session, []Session, error) {
	a.hook()
	return Session{}, nil, errors.New("no sound")
}

func TestASwitchEndedByAnotherLoopGoesStraightToTheNewGame(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadNone)
		h.sw.Set(gameswitch.Pick{Name: game, By: gameswitch.ByButton})
		h.audio = hookedAudio{newAudio(h, 50), func() {
			if h.running[other] {
				return
			}
			h.running[other] = true
			if !h.sw.Seen([]string{game, other}, h.running) {
				t.Error("the other loop did not end the switch")
			}
		}}
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 2", "poll", "poll", "switch 3", "poll", "close")
	})
}
