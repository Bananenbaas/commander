// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/proto"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

type loopKB struct {
	mu       sync.Mutex
	switches []string
	events   chan any
}

func (k *loopKB) sent() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.switches)
}

func (k *loopKB) record(how string, p byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.switches = append(k.switches, fmt.Sprintf("%s %d", how, p))
	return nil
}

func (k *loopKB) EnableNotifications() error             { return nil }
func (k *loopKB) SwitchProfile(p byte) error             { return k.record("switch", p) }
func (k *loopKB) SwitchProfileFresh(p byte) error        { return k.record("fresh", p) }
func (k *loopKB) StreamLights(*proto.LightPayload) error { return nil }
func (k *loopKB) Close() error                           { return nil }

func (k *loopKB) ReadButtons(byte) (*proto.Table29, error) {
	return nil, errors.New("fake: no tables")
}

func (k *loopKB) ReadLights(byte) (*proto.LightPayload, int, error) {
	return &proto.LightPayload{}, 100, nil
}

func (k *loopKB) NextEvent(timeout time.Duration) (any, error) {
	select {
	case ev := <-k.events:
		return ev, nil
	case <-time.After(timeout):
		return nil, device.ErrTimeout
	}
}

func gameOn(name string, place int) layout.Game {
	g := layout.Game{Name: name, File: "profiles/" + name + ".toml", Program: name + ".exe"}
	if place >= 0 {
		p := byte(place)
		g.KB7 = &p
	}
	return g
}

func placesConfig(desktop int, games ...layout.Game) *layout.Config {
	d := gameOn("Desktop", desktop)
	d.Program = ""
	cfg := &layout.Config{Dir: "cfg", Desktop: &d, Games: games, Profiles: []layout.Profile{{Number: byte(desktop)}}}
	for _, g := range games {
		if g.KB7 != nil {
			cfg.Profiles = append(cfg.Profiles, layout.Profile{Number: *g.KB7})
		}
	}
	return cfg
}

type placeCase struct {
	name    string
	lead    string
	running string
	chosen  byte
	after   *layout.Config
	want    byte
	game    string
}

func (c placeCase) run(t *testing.T, change func(*Supervisor)) {
	f := newFake()
	kb := &loopKB{events: make(chan any, 1)}
	sw := gameswitch.New(c.lead)
	cfg := placesConfig(0, gameOn("SC", 1), gameOn("Copy", 3))
	var mu sync.Mutex
	o := f.options()
	o.Load = func(string) (*layout.Config, error) {
		mu.Lock()
		defer mu.Unlock()
		return cfg, nil
	}
	o.Loop = func(ctx context.Context, cfg *layout.Config, resume *run.Resume, status func(run.Status)) error {
		return run.Run(ctx, cfg, run.Deps{
			Open: func() (run.Keyboard, error) { return kb, nil },
			Running: func(names []string) (map[string]bool, error) {
				return map[string]bool{c.running: true}, nil
			},
			Exec: &action.Executor{}, Poll: testPoll, Logf: f.logf, Status: status, Resume: resume, Switch: sw,
		})
	}
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	f.onApply = func() { s.applyOn = s.applyFrom }
	serve(t, s)
	eventually(t, "the first loop", func() bool { return f.logged("keyboard ready on") == 1 })
	kb.events <- proto.ProfileChanged{Profile: c.chosen}
	eventually(t, "the choice on the keyboard", func() bool { return f.logged(fmt.Sprintf("profile %d is active", c.chosen)) == 1 })
	eventually(t, "its status", func() bool { return f.last().Run.Profile == int(c.chosen) })
	before := len(kb.sent())

	mu.Lock()
	cfg = c.after
	mu.Unlock()
	change(s)
	eventually(t, "the loop after the change", func() bool { return f.logged("keyboard ready on") == 2 })
	eventually(t, "its status", func() bool { return f.last().Run.Profile >= 0 })
	time.Sleep(3 * testPoll)

	if st := f.last().Run; st.Profile != int(c.want) || st.Game != c.game {
		t.Errorf("the keyboard is on profile %d with the game profile %q, want %d and %q", st.Profile, st.Game, c.want, c.game)
	}
	var want []string
	if c.want != c.chosen {
		want = []string{fmt.Sprintf("switch %d", c.want)}
	}
	if got := kb.sent()[before:]; !slices.Equal(got, want) {
		t.Errorf("switches after the change %q, want %q", got, want)
	}
}

func TestThePlaceTheKeyboardIsOnAfterAChange(t *testing.T) {
	sc, copied := gameOn("SC", 1), gameOn("Copy", 3)
	kb7, none := gameswitch.LeadKB7, gameswitch.LeadNone
	for _, c := range []placeCase{
		{name: "deleted", lead: kb7, chosen: 3, after: placesConfig(0, sc), want: 0},
		{name: "deleted, the keyboard does not lead", lead: none, chosen: 3, after: placesConfig(0, sc), want: 0},
		{name: "deleted while a program runs", lead: kb7, running: "SC.exe", chosen: 3, after: placesConfig(0, sc), want: 1, game: "SC"},
		{name: "taken off", lead: kb7, chosen: 3, after: placesConfig(0, sc, gameOn("Copy", -1)), want: 0, game: "Copy"},
		{name: "taken off, the keyboard does not lead", lead: none, chosen: 3, after: placesConfig(0, sc, gameOn("Copy", -1)), want: 0},
		{name: "moved while active", lead: kb7, chosen: 3, after: placesConfig(0, sc, gameOn("Copy", 4)), want: 4, game: "Copy"},
		{name: "moved while not active", lead: none, chosen: 3, after: placesConfig(0, sc, gameOn("Copy", 4)), want: 0},
		{name: "deleted and the place given away", lead: none, chosen: 3, after: placesConfig(0, sc, gameOn("New", 3)), want: 0},
		{name: "the default profile moved", lead: none, chosen: 0, after: placesConfig(2, sc, copied), want: 2},
		{name: "ordinary save", lead: kb7, chosen: 3, after: placesConfig(0, sc, copied), want: 3, game: "Copy"},
		{name: "ordinary save, the keyboard does not lead", lead: none, chosen: 3, after: placesConfig(0, sc, copied), want: 3},
		{name: "another game profile deleted", lead: none, chosen: 1, after: placesConfig(0, sc), want: 1},
		{name: "a place without a game profile", lead: none, chosen: 4, after: placesConfig(0, sc), want: 4},
	} {
		t.Run(c.name+"/apply", func(t *testing.T) { c.run(t, (*Supervisor).Apply) })
		t.Run(c.name+"/reload", func(t *testing.T) { c.run(t, (*Supervisor).Reload) })
	}
}
