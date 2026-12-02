// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"context"
	"errors"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/session"
)

// padStopWait is the longest wait for the DisplayPad's loop and its steps
// when Commander stops.
const padStopWait = 5 * time.Second

// pad is the DisplayPad's loop in Commander: a loop of its own, apart from
// the KB7's, with its own step runner.
type pad struct {
	dir     string
	logf    func(string, ...any)
	reload  chan struct{}
	values  chan struct{}
	locks   chan bool
	cancel  context.CancelFunc
	done    chan struct{}
	steps   *run.Steps
	plugins *plugin.Manager
	sw      *gameswitch.Switch // the game profile switched to by hand, shared with the KB7's loop
}

func newPad(dir string, plugins *plugin.Manager, sw *gameswitch.Switch, logf func(string, ...any)) *pad {
	return &pad{
		dir: dir, logf: logf, plugins: plugins, sw: sw,
		reload: make(chan struct{}, 1), values: make(chan struct{}, 1), locks: make(chan bool, 16), done: make(chan struct{}),
	}
}

// Reload has the loop read the configuration again; it never blocks.
func (p *pad) Reload() {
	select {
	case p.reload <- struct{}{}:
	default: // one is waiting already
	}
}

// Values has the loop draw again the keys whose plugin values changed; it
// never blocks.
func (p *pad) Values() {
	select {
	case p.values <- struct{}{}:
	default: // one is waiting already
	}
}

// padSetup reads what the DisplayPad's loop works from: the game profiles
// and displaypad/. When the folder does not load, the loop keeps what it
// had.
func padSetup(dir string) (*displaypad.Setup, error) {
	cfg, err := layout.Load(dir)
	if err != nil {
		return nil, err
	}
	pd, err := layout.LoadPad(dir, nil)
	if err != nil {
		return nil, err
	}
	return &displaypad.Setup{Games: cfg.Games, Desktop: cfg.Desktop, Pad: pd}, nil
}

// start runs the loop until stop; status gets its reports.
func (p *pad) start(status func(displaypad.Status)) {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	if err := session.Watch(ctx, func(locked bool) {
		select {
		case p.locks <- locked:
		default:
			p.logf("DisplayPad: a lock notice was dropped")
		}
	}); err != nil {
		p.logf("DisplayPad: Windows' lock notices are not followed: %v", err)
	}
	inj, err := action.NewInjector()
	if err != nil {
		p.logf("DisplayPad: buttons cannot press keys: %v", err)
		inj = noKeys{}
	}
	p.steps = run.StartSteps(&action.Executor{In: inj, L: action.NewLauncher(), Sleep: time.Sleep, Plugin: p.plugins.Action, Game: p.sw.SwitchTo}, p.logf)
	go func() {
		defer close(p.done)
		err := displaypad.Run(ctx, displaypad.Deps{
			Open:   displaypad.Open,
			Load:   func() (*displaypad.Setup, error) { return padSetup(p.dir) },
			Steps:  p.steps,
			Reload: p.reload,
			Locks:  p.locks,
			Status: status,
			Logf:   p.logf,
			Look:   p.plugins.Fill,
			Values: p.values,
			Pressed: func(v layout.PluginValue, button string, down bool) {
				p.plugins.Press(v.Plugin, v.Value, button, down)
			},
			Switch: p.sw,
		})
		if err != nil {
			p.logf("DisplayPad: %v", err)
		}
	}()
}

// stop ends the loop, which closes the DisplayPad, and the step runner,
// which lets go of the keys its buttons hold.
func (p *pad) stop() {
	if p.cancel == nil {
		return
	}
	p.cancel()
	select {
	case <-p.done:
	case <-time.After(padStopWait):
		p.logf("DisplayPad: the loop did not stop within %v", padStopWait)
	}
	if !p.steps.Stop(padStopWait) {
		p.logf("DisplayPad: a button's step is still running; keys it holds may stay pressed")
	}
}

// noKeys is the injector when none can be made: pressing keys fails.
type noKeys struct{}

var errNoKeys = errors.New("keys cannot be pressed")

func (noKeys) Down(action.Key) error { return errNoKeys }
func (noKeys) Up(action.Key) error   { return errNoKeys }
