// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"context"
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

func gameButton(pos int, name string) layout.Button {
	return layout.Button{Page: 1, Position: pos, Title: "G", Color: red, Mode: layout.Tap, Action: []action.Step{action.SwitchGame{Name: name}}}
}

func kb7(n byte) *byte { return &n }

// The game profiles of these tests: Star Citizen on KB7 profile 2 with its
// own button at key 5, DayZ on profile 3 with its own at key 8; Desktop is
// on profile 0 with its own at key 0.
var (
	scOn2   = layout.Game{Name: "Star Citizen", Program: "StarCitizen.exe", File: "profiles/star-citizen.toml", KB7: kb7(2)}
	dayZOn3 = layout.Game{Name: "DayZ", Program: "DayZ_x64.exe", File: "profiles/dayz.toml", KB7: kb7(3)}
)

func switchSetup() *Setup {
	return setupWith(map[string][]layout.Button{
		"desktop.toml":      {tapButton(0, "a.exe")},
		"star-citizen.toml": {tapButton(5, "b.exe"), gameButton(6, "Desktop")},
		"dayz.toml":         {tapButton(8, "c.exe")},
	}, scOn2, dayZOn3)
}

// shows waits for twelve pictures sent after before, with red at key k.
func (h *harness) shows(what string, before, k int) {
	h.t.Helper()
	h.until(what, func() bool {
		ws := h.pad.writes()[before:]
		return keysSent(ws) >= Keys && sawRedAt(ws, k)
	})
}

// quiet waits until no report has gone to the DisplayPad for 300 ms, so a
// count taken after it does not include the tail of a drawing still going.
func (h *harness) quiet() {
	h.t.Helper()
	n, since := len(h.pad.writes()), time.Now()
	h.until("the DisplayPad quiet", func() bool {
		if m := len(h.pad.writes()); m != n {
			n, since = m, time.Now()
		}
		return time.Since(since) >= 300*time.Millisecond
	})
}

// TestSwitchByHandIsFollowed: the keys follow a switch by hand at once, it
// holds while no game starts or ends, and a game that starts later wins.
func TestSwitchByHandIsFollowed(t *testing.T) {
	sw := gameswitch.New(gameswitch.LeadNone)
	h := start(t, switchSetup(), func(h *harness) { h.sw = sw })
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	before := len(h.pad.writes())
	sw.Set(gameswitch.Pick{Name: "star citizen", By: gameswitch.ByButton})
	h.shows("Star Citizen's pictures", before, 5)
	time.Sleep(100 * time.Millisecond) // five polls without a game starting
	before = len(h.pad.writes())
	time.Sleep(100 * time.Millisecond)
	if n := len(h.pad.writes()[before:]); n != 0 {
		t.Fatalf("%d reports sent while the switch holds", n)
	}
	h.setRunning(dayZOn3.Program, true)
	h.shows("DayZ's pictures", before, 8)
	if _, ok := sw.Get(); ok {
		t.Fatal("the switch by hand still holds after a game started")
	}
}

// fakeKB7 is a keyboard for the KB7's loop: it takes every call, records
// the profile switches and reads the events it is given.
type fakeKB7 struct {
	mu       sync.Mutex
	switches []string
	events   chan any
}

func (k *fakeKB7) record(s string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.switches = append(k.switches, s)
}

func (k *fakeKB7) sent() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.switches)
}

func (k *fakeKB7) EnableNotifications() error             { return nil }
func (k *fakeKB7) SwitchProfile(p byte) error             { k.record(fmt.Sprintf("switch %d", p)); return nil }
func (k *fakeKB7) SwitchProfileFresh(p byte) error        { k.record(fmt.Sprintf("fresh %d", p)); return nil }
func (k *fakeKB7) StreamLights(*proto.LightPayload) error { return nil }
func (k *fakeKB7) Close() error                           { return nil }

func (k *fakeKB7) ReadButtons(byte) (*proto.Table29, error) {
	return nil, fmt.Errorf("fake: no tables")
}

func (k *fakeKB7) ReadLights(byte) (*proto.LightPayload, int, error) {
	return &proto.LightPayload{}, 100, nil
}

func (k *fakeKB7) NextEvent(timeout time.Duration) (any, error) {
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case ev := <-k.events:
		return ev, nil
	case <-t.C:
		return nil, device.ErrTimeout
	}
}

// both runs the KB7's loop next to the DisplayPad's of h, on one Switch and
// the same running programs; the KB7's buttons are Desktop's "Switch game
// profile" to Star Citizen at position 9.
func both(t *testing.T, h *harness, sw *gameswitch.Switch) *fakeKB7 {
	t.Helper()
	kb := &fakeKB7{events: make(chan any, 16)}
	cfg := &layout.Config{
		Profiles: []layout.Profile{
			{Number: 0, Buttons: []layout.Button{gameButton(9, "Star Citizen")}},
			{Number: 2},
			{Number: 3},
		},
		Games: []layout.Game{scOn2, dayZOn3},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		err := run.Run(ctx, cfg, run.Deps{
			Open: func() (run.Keyboard, error) { return kb, nil },
			Running: func(names []string) (map[string]bool, error) {
				h.mu.Lock()
				defer h.mu.Unlock()
				out := map[string]bool{}
				for _, n := range names {
					out[n] = h.running[n]
				}
				return out, nil
			},
			Exec:   &action.Executor{Sleep: func(time.Duration) {}, Game: sw.SwitchTo},
			Poll:   20 * time.Millisecond,
			Logf:   t.Logf,
			Switch: sw,
		})
		if err != nil {
			t.Error(err)
		}
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("the KB7's loop did not stop")
		}
	})
	h.until("the KB7 on Desktop's profile", func() bool { return slices.Equal(kb.sent(), []string{"fresh 0"}) })
	return kb
}

// TestDisplayPadFollowsTheKB7: with "Follow the profile of: KB7", a profile
// chosen on the KB7 switches the game profile and the DisplayPad follows;
// the KB7 is sent nothing for it. With None the same choice changes
// nothing else.
func TestDisplayPadFollowsTheKB7(t *testing.T) {
	sw := gameswitch.New(gameswitch.LeadNone)
	h := start(t, switchSetup(), func(h *harness) { h.sw = sw })
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	kb := both(t, h, sw)

	h.quiet()
	before := len(h.pad.writes())
	kb.events <- proto.ProfileChanged{Profile: 2}
	time.Sleep(200 * time.Millisecond) // ten polls of each loop
	if n := len(h.pad.writes()[before:]); n != 0 {
		t.Fatalf("with None, %d reports went to the DisplayPad", n)
	}
	if _, ok := sw.Get(); ok {
		t.Fatal("with None, the game profile was switched")
	}

	// The control: the same kind of choice once the KB7 leads.
	sw.SetLead(gameswitch.LeadKB7)
	kb.events <- proto.ProfileChanged{Profile: 3}
	h.shows("DayZ's pictures", before, 8)
	if p, ok := sw.Get(); !ok || p.Name != "DayZ" || p.By != gameswitch.ByKB7 || p.File == "" {
		t.Fatalf("switch %+v %v", p, ok)
	}
	// A profile no game profile uses changes nothing else.
	h.quiet()
	before = len(h.pad.writes())
	kb.events <- proto.ProfileChanged{Profile: 4}
	time.Sleep(200 * time.Millisecond)
	if n := len(h.pad.writes()[before:]); n != 0 {
		t.Fatalf("a profile no game profile uses sent %d reports to the DisplayPad", n)
	}
	if p, _ := sw.Get(); p.Name != "DayZ" {
		t.Fatalf("switch %+v", p)
	}
	// A game that starts later still switches every device.
	h.setRunning(scOn2.Program, true)
	h.shows("Star Citizen's pictures", before, 5)
	h.until("the KB7 on Star Citizen's profile", func() bool {
		return slices.Equal(kb.sent(), []string{"fresh 0", "switch 2"})
	})
}

// TestSwitchGameStepAllDevicesFollow: a "Switch game profile" step on a KB7
// button and on a DisplayPad button switches the game profile, the KB7 to
// that game profile's profile and the DisplayPad to its buttons.
func TestSwitchGameStepAllDevicesFollow(t *testing.T) {
	sw := gameswitch.New(gameswitch.LeadKB7)
	steps := run.StartSteps(&action.Executor{Sleep: func(time.Duration) {}, Game: sw.SwitchTo}, t.Logf)
	t.Cleanup(func() { steps.Stop(time.Second) })
	h := start(t, switchSetup(), func(h *harness) { h.sw, h.steps = sw, steps })
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	kb := both(t, h, sw)

	// The KB7's button.
	before := len(h.pad.writes())
	kb.events <- proto.Touch{Page: 1, Position: 9, Kind: proto.TypeApp, Down: true}
	kb.events <- proto.Touch{Page: 1, Position: 9, Kind: proto.TypeApp, Down: false}
	h.shows("Star Citizen's pictures", before, 5)
	h.until("the KB7 on Star Citizen's profile", func() bool {
		return slices.Equal(kb.sent(), []string{"fresh 0", "switch 2"})
	})

	// The DisplayPad's button, on Star Citizen's key 6: to Desktop.
	before = len(h.pad.writes())
	h.pad.press(6)
	h.pad.press()
	h.shows("Desktop's pictures", before, 0)
	h.until("the KB7 on Desktop's profile", func() bool {
		return slices.Equal(kb.sent(), []string{"fresh 0", "switch 2", "switch 0"})
	})
	if p, ok := sw.Get(); !ok || p != (gameswitch.Pick{Desktop: true, Name: "Desktop", By: gameswitch.ByButton}) {
		t.Fatalf("switch %+v %v", p, ok)
	}
}
