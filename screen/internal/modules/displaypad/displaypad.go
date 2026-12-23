// SPDX-License-Identifier: GPL-2.0-or-later

// Package displaypad is the DisplayPad's device module: it wires the loop
// of package internal/displaypad into Commander. The protocol, the check of
// every command (displaypad.Allowed) and the loop stay in that package.
package displaypad

import (
	"context"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	pad "github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/run"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

// ID is the module's id: its page, its settings key and its folder.
const ID module.ID = "displaypad"

// Lead is the DisplayPad page's lead line, shown under its switch too.
const Lead = "Mountain DisplayPad · 12 buttons with a screen each"

// Module is the DisplayPad's module. The zero value opens the real
// DisplayPad.
type Module struct {
	// Open opens the DisplayPad; nil: displaypad.Open.
	Open func() (pad.Transport, error)
}

// Info describes the module.
func (Module) Info() module.Info {
	return module.Info{
		ID:     ID,
		Name:   "DisplayPad",
		Lead:   Lead,
		Order:  30,
		Vendor: module.Vendor{Name: "Base Camp", Processes: procs.BaseCamp},
		Models: []module.Model{{VID: pad.Vendor, PID: pad.Product, Name: "Mountain DisplayPad", Kind: "keypad"}},
	}
}

// Identify is the DisplayPad in the list Windows keeps.
func (m Module) Identify(list []device.HIDCollection) []module.Model {
	return module.Match(m.Info().Models, list)
}

// Start runs the DisplayPad's loop, apart from the KB7's, with a step
// runner of its own, until Stop. Its status goes to h.Report as a
// displaypad.Status.
func (m Module) Start(ctx context.Context, h module.Host) (module.Instance, error) {
	open := m.Open
	if open == nil {
		open = pad.Open
	}
	logf := h.Logf
	ctx, cancel := context.WithCancel(ctx)
	i := &instance{
		reload: make(chan struct{}, 1), values: make(chan struct{}, 1), locks: make(chan bool, 16),
		cancel: cancel, done: make(chan struct{}), logf: logf, report: h.Report,
	}
	if h.WatchLocks != nil {
		if err := h.WatchLocks(ctx, func(locked bool) {
			select {
			case i.locks <- locked:
			default:
				logf("DisplayPad: a lock notice was dropped")
			}
		}); err != nil {
			logf("DisplayPad: Windows' lock notices are not followed: %v", err)
		}
	}
	i.steps = h.NewSteps()
	press := h.Plugins.Press
	go func() {
		defer panics.Log()
		defer close(i.done)
		err := pad.Run(ctx, pad.Deps{
			Open:    open,
			Load:    func() (*pad.Setup, error) { return setup(h.Dir) },
			Running: h.Running,
			Steps:   i.steps,
			Reload:  i.reload,
			Locks:   i.locks,
			Status:  i.status,
			Logf:    logf,
			Look:    h.Plugins.Fill,
			Values:  i.values,
			Pressed: func(v layout.PluginValue, button string, down bool) {
				if press != nil {
					press(v.Plugin, v.Value, button, down)
				}
			},
			Switch: h.Switch,
		})
		if err != nil {
			logf("DisplayPad: %v", err)
		}
	}()
	return i, nil
}

// setup reads what the loop works from: the game profiles and
// devices/displaypad/. When the folder does not load, the loop keeps what it
// had.
func setup(dir string) (*pad.Setup, error) {
	cfg, err := layout.Load(dir)
	if err != nil {
		return nil, err
	}
	pd, err := layout.LoadPad(dir, nil)
	if err != nil {
		return nil, err
	}
	return &pad.Setup{Games: cfg.Games, Desktop: cfg.Desktop, Pad: pd}, nil
}

// instance is the DisplayPad's loop while the module is on.
type instance struct {
	reload, values chan struct{}
	locks          chan bool
	cancel         context.CancelFunc
	done           chan struct{}
	steps          *run.Steps
	logf           func(string, ...any)
	report         func(any)
}

func (i *instance) status(st pad.Status) {
	if i.report != nil {
		i.report(st)
	}
}

// Reload has the loop read the configuration again; it never blocks.
func (i *instance) Reload() {
	select {
	case i.reload <- struct{}{}:
	default: // one is waiting already
	}
}

// Values has the loop draw again the keys whose plugin values changed; it
// never blocks.
func (i *instance) Values() {
	select {
	case i.values <- struct{}{}:
	default: // one is waiting already
	}
}

// Stop ends the loop, which closes the DisplayPad, and the step runner,
// which lets go of the keys its buttons hold. Then it reports the
// DisplayPad as not in use.
func (i *instance) Stop(wait time.Duration) bool {
	i.cancel()
	ok := true
	select {
	case <-i.done:
	case <-time.After(wait):
		i.logf("DisplayPad: the loop did not stop within %v", wait)
		ok = false
	}
	if !i.steps.Stop(wait) {
		i.logf("DisplayPad: a button's step is still running; keys it holds may stay pressed")
		ok = false
	}
	if ok {
		i.status(pad.Status{})
	}
	return ok
}
