// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/proto"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/store"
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
	started string
	later   string
	first   byte
	ends    bool
	during  byte
	chosen  byte
	before  *layout.Config
	after   *layout.Config
	want    byte
	game    string
}

func (c placeCase) run(t *testing.T, change func(*Supervisor)) {
	f := newFake()
	kb := &loopKB{events: make(chan any, 1)}
	sw := gameswitch.New(c.lead)
	cfg := placesConfig(0, gameOn("SC", 1), gameOn("Copy", 3))
	if c.before != nil {
		cfg = c.before
	}
	var mu sync.Mutex
	running := c.running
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
				mu.Lock()
				defer mu.Unlock()
				out := map[string]bool{}
				for _, p := range strings.Fields(running) {
					out[p] = true
				}
				return out, nil
			},
			Exec: &action.Executor{}, Poll: testPoll, Logf: f.logf, Status: status, Resume: resume, Switch: sw,
		})
	}
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	f.onApply = func() {
		s.applyOn = s.applyFrom
		if c.during != 0 {
			s.applyOn, s.applyChosen = int(c.during), int(c.during)
		}
		if c.ends || c.later != "" {
			mu.Lock()
			running = c.later
			mu.Unlock()
		}
	}
	serve(t, s)
	eventually(t, "the first loop", func() bool { return f.logged("keyboard ready on") == 1 })
	if c.started != "" {
		mu.Lock()
		running += " " + c.started + ".exe"
		mu.Unlock()
		eventually(t, "the game started last", func() bool { return f.last().Run.Game == c.started })
	}
	choices := []byte{c.chosen}
	if c.first != 0 {
		choices = []byte{c.first, c.chosen}
	}
	for _, p := range choices {
		kb.events <- proto.ProfileChanged{Profile: p}
		eventually(t, "the choice on the keyboard", func() bool { return f.logged(fmt.Sprintf("profile %d is active", p)) == 1 })
	}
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
	if on := max(c.during, c.chosen); c.want != on {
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
		{name: "moved, the keyboard does not lead", lead: none, chosen: 3, after: placesConfig(0, sc, gameOn("Copy", 4)), want: 4},
		{name: "moved to the place of another", lead: kb7, chosen: 3, after: placesConfig(0, gameOn("SC", 3), gameOn("Copy", 1)), want: 1, game: "Copy"},
		{name: "moved to the place of another, the keyboard does not lead", lead: none, chosen: 3, after: placesConfig(0, gameOn("SC", 3), gameOn("Copy", 1)), want: 1},
		{name: "moved while another program runs", lead: none, running: "SC.exe", chosen: 3, after: placesConfig(0, sc, gameOn("Copy", 4)), want: 4, game: "SC"},
		{name: "changed places with the default profile", lead: none, chosen: 0, after: placesConfig(3, sc, gameOn("Copy", 0)), want: 3},
		{name: "another took its place and it is off", lead: none, chosen: 3, after: placesConfig(0, gameOn("SC", 3), gameOn("Copy", -1)), want: 0},
		{name: "another one moved", lead: none, chosen: 3, after: placesConfig(0, gameOn("SC", 2), copied), want: 3},
		{name: "the game moved while its program runs", lead: none, running: "SC.exe", chosen: 1, after: placesConfig(0, gameOn("SC", 4), copied), want: 4, game: "SC"},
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

func TestTheKeyboardAfterAnApplyMeanwhile(t *testing.T) {
	same := placesConfig(0, gameOn("SC", 1), gameOn("Copy", 3))
	kb7, none := gameswitch.LeadKB7, gameswitch.LeadNone
	for _, c := range []placeCase{
		{name: "the game ended", lead: none, running: "SC.exe", ends: true, chosen: 1, after: same, want: 0},
		{name: "the game ended, another place chosen before", lead: none, running: "SC.exe", ends: true, chosen: 4, after: same, want: 0},
		{name: "the game still runs, another place chosen before", lead: none, running: "SC.exe", chosen: 4, after: same, want: 4, game: "SC"},
		{name: "a place without a game profile chosen", lead: none, chosen: 1, during: 4, after: same, want: 4},
		{name: "a game profile chosen", lead: kb7, chosen: 1, during: 3, after: same, want: 3, game: "Copy"},
		{name: "a place without a game profile chosen before", lead: kb7, first: 1, chosen: 4, after: same, want: 4, game: "SC"},
		{name: "the active game profile put on the KB7", lead: none, running: "SC.exe", chosen: 0,
			before: placesConfig(0, gameOn("SC", -1)), after: same, want: 1, game: "SC"},
		{name: "two games, the last one goes on", lead: none, running: "SC.exe", started: "Copy", chosen: 3, after: same, want: 3, game: "Copy"},
		{name: "two games, the last one ended", lead: none, running: "SC.exe", started: "Copy", later: "SC.exe", chosen: 3, after: same, want: 1, game: "SC"},
		{name: "a second game started", lead: none, running: "SC.exe", later: "SC.exe Copy.exe", chosen: 1, after: same, want: 3, game: "Copy"},
		{name: "a game profile chosen, then the game started", lead: kb7, first: 3, chosen: 1, during: 3, later: "SC.exe", after: same, want: 1, game: "SC"},
		{name: "the default profile chosen before", lead: none, running: "SC.exe", first: 3, chosen: 0, after: same, want: 0, game: "SC"},
	} {
		t.Run(c.name, func(t *testing.T) { c.run(t, (*Supervisor).Apply) })
	}
}
func TestTheFirstSaveOfAnOlderFolderLeavesTheKeyboard(t *testing.T) {
	dir := t.TempDir()
	button := "[[button]]\npage = 1\nposition = 3\ntitle = \"Mail\"\naction = [\"M\"]\n"
	for name, data := range map[string]string{
		"desk.toml": "profile = 0\nname = \"Desk\"\n" + button,
		"sc.toml":   "profile = 1\nname = \"SC\"\nswitch_when_running = \"StarCitizen.exe\"\n" + button,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	load := func() *layout.Config {
		cfg, err := layout.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	before := load()
	rel, data, err := store.LayoutFile(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	file, err := layout.DecodeFile(data)
	if err != nil {
		t.Fatal(err)
	}
	version := store.ButtonsVersion(rel, file)
	file.Buttons[0].Title = "Post"
	if _, err := store.SaveButtons(dir, 0, version, file.Buttons); err != nil {
		t.Fatal(err)
	}
	after := load()
	if was, now := before.Games[0], after.Games[0]; was.Name == now.Name || was.File == now.File {
		t.Fatalf("the save kept the name %q or the file %q", now.Name, now.File)
	}
	for _, c := range []placeCase{
		{name: "the keyboard does not lead", lead: gameswitch.LeadNone, before: before, after: after, chosen: 1, want: 1},
		{name: "the keyboard leads", lead: gameswitch.LeadKB7, before: before, after: after, chosen: 1, want: 1, game: "StarCitizen"},
	} {
		t.Run(c.name, func(t *testing.T) { c.run(t, (*Supervisor).Apply) })
	}
}
