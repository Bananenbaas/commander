// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

var eject = action.Plugin{Plugin: "sc", Action: "eject"}

var errPluginOff = errors.New("the plugin is off")

type dangerPlugins struct {
	mu   sync.Mutex
	add  func(string)
	harm bool
	off  error
}

func (d *dangerPlugins) set(f func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f()
}

func (d *dangerPlugins) Danger(p action.Plugin) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return p == eject && !d.harm, d.off
}

func (d *dangerPlugins) Action(p action.Plugin, confirmed bool, _ func(error)) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.off != nil {
		return d.off
	}
	d.add("action " + p.Action)
	return nil
}

func dangerConfig(b layout.Button) *layout.Config {
	cfg := testConfig()
	for i := range cfg.Profiles {
		if cfg.Profiles[i].Number == 0 {
			cfg.Profiles[i].Buttons = append(cfg.Profiles[i].Buttons, b)
		}
	}
	return cfg
}

func TestADangerousButtonOfTheKB7(t *testing.T) {
	both := []action.Step{chord(action.A), eject}
	fired := []string{"down A", "up A", "action eject"}
	for name, tt := range map[string]struct {
		change func(b *layout.Button)
		held   time.Duration
		off    error
		want   []string
	}{
		"one tap":                     {nil, 50 * time.Millisecond, nil, nil},
		"held too short":              {nil, 1400 * time.Millisecond, nil, nil},
		"held":                        {nil, 1700 * time.Millisecond, nil, fired},
		"held, the plugin is off":     {nil, 1700 * time.Millisecond, errPluginOff, nil},
		"one tap, switched off":       {func(b *layout.Button) { b.ConfirmOff = []action.Plugin{eject} }, 50 * time.Millisecond, nil, fired},
		"a file that asks for 200 ms": {func(b *layout.Button) { b.Confirm = 200 * time.Millisecond }, 900 * time.Millisecond, nil, nil},
		"a file that asks for 3 s":    {func(b *layout.Button) { b.Confirm = 3 * time.Second }, 2500 * time.Millisecond, nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			test(t, func(h *harness) {
				h.plugins = &dangerPlugins{add: h.record, off: tt.off}
				b := tapButton(confirmPos, both...)
				if tt.change != nil {
					tt.change(&b)
				}
				h.scripts = [][]item{{touch(confirmPos, true), idleFor(tt.held), touch(confirmPos, false)}}
				h.onPoll[3] = h.cancel
				h.run(dangerConfig(b))
				var got []string
				for _, s := range h.log {
					if s == "down A" || s == "up A" || s == "action eject" {
						got = append(got, s)
					}
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("ran %q, want %q", got, tt.want)
				}
			})
		})
	}
}

func stepsWith(t *testing.T, l *stepsLog, p action.Plugins) (*Steps, func(string) int) {
	t.Helper()
	var mu sync.Mutex
	var lines []string
	s := StartSteps(&action.Executor{In: l, L: l, Sleep: time.Sleep, Plugins: p}, func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, args[1].(error).Error())
	})
	return s, func(what string) int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, line := range lines {
			if line == what {
				n++
			}
		}
		return n
	}
}

func TestTheRunnerChecksForEveryDevice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &stepsLog{}
		s, logged := stepsWith(t, l, &dangerPlugins{add: func(e string) { l.add(e) }})
		steps := []action.Step{action.Run{Program: "before"}, eject}
		s.Tap(steps, action.Press{}, "a device that tells nothing")
		s.Tap(steps, action.Press{Held: 1500 * time.Millisecond}, "held")
		time.Sleep(time.Second)
		s.Stop(time.Minute)
		if want := []string{"run before", "action eject"}; !reflect.DeepEqual(l.list(), want) {
			t.Errorf("ran %q, want %q", l.list(), want)
		}
		if n := logged(action.ErrNotHeld.Error() + ": sc eject"); n != 1 {
			t.Errorf("%d lines about the button that was not held", n)
		}
	})
}

func TestADangerousButtonDoesNotFireLate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &stepsLog{}
		s, logged := stepsWith(t, l, &dangerPlugins{add: func(e string) { l.add(e) }})
		held := action.Press{Held: 2 * time.Second}
		s.Tap([]action.Step{action.Wait{D: 1200 * time.Millisecond}}, action.Press{}, "slow")
		s.Tap([]action.Step{eject}, held, "too late")
		s.Tap([]action.Step{action.Run{Program: "harmless"}}, action.Press{}, "harmless")
		time.Sleep(1200 * time.Millisecond)
		synctest.Wait()
		s.Tap([]action.Step{action.Wait{D: 900 * time.Millisecond}}, action.Press{}, "less slow")
		s.Tap([]action.Step{eject}, held, "in time")
		time.Sleep(2 * time.Second)
		s.Stop(time.Minute)
		if want := []string{"run harmless", "action eject"}; !reflect.DeepEqual(l.list(), want) {
			t.Errorf("ran %q, want %q", l.list(), want)
		}
		if n := logged(action.ErrLate.Error() + ": sc eject"); n != 1 {
			t.Errorf("%d lines about the late button", n)
		}
	})
}

func TestAnActionThatTurnsDangerousWhileItIsHeld(t *testing.T) {
	test(t, func(h *harness) {
		p := &dangerPlugins{add: h.record, harm: true}
		h.plugins = p
		b := tapButton(confirmPos, eject)
		b.Confirm = 500 * time.Millisecond
		h.scripts = [][]item{{idleFor(100 * time.Millisecond), touch(confirmPos, true), idleFor(1500 * time.Millisecond)}}
		h.onPoll[1] = h.cancel
		time.AfterFunc(300*time.Millisecond, func() { p.set(func() { p.harm = false }) })
		h.run(dangerConfig(b))
		for _, s := range h.log {
			if s == "action eject" {
				t.Error("it ran with the short hold of a harmless action")
			}
		}
	})
}
