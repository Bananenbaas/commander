// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"errors"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/session"
)

// hostFor makes what each device module gets from Commander: the folder,
// the log, a step runner of its own that presses keys, starts programs,
// runs plugin actions and switches game profiles, the plugin values,
// Windows' lock notices, the game profile switched to by hand, report,
// which takes the module's state for the window, and keyboard, the switch of
// the KB7's loop (the supervisor), which the KB7's module passes its own
// switch on to.
func hostFor(dir string, plugins *plugin.Manager, sw *gameswitch.Switch, logf func(string, ...any), report func(module.ID, any), keyboard module.Switcher) func(module.Info) module.Host {
	return func(in module.Info) module.Host {
		return module.Host{
			Dir: dir, Version: version, Logf: logf,
			Running: procs.Running,
			NewSteps: func() *run.Steps {
				inj, err := action.NewInjector()
				if err != nil {
					logf("%s: buttons cannot press keys: %v", in.Name, err)
					inj = noKeys{}
				}
				return run.StartSteps(&action.Executor{In: inj, L: action.NewLauncher(), Sleep: time.Sleep, Plugin: plugins.Action, Game: sw.SwitchTo}, logf)
			},
			Plugins: module.Plugins{
				Fill:  plugins.Fill,
				Press: plugins.Press,
			},
			WatchLocks: session.Watch,
			Switch:     sw,
			Report:     func(state any) { report(in.ID, state) },
			Keyboard:   keyboard,
		}
	}
}

// noKeys is the injector when none can be made: pressing keys fails.
type noKeys struct{}

var errNoKeys = errors.New("keys cannot be pressed")

func (noKeys) Down(action.Key) error { return errNoKeys }
func (noKeys) Up(action.Key) error   { return errNoKeys }
