// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"errors"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/session"
)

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
				View:  func(shown []layout.PluginValue, perSecond int) { plugins.View(string(in.ID), shown, perSecond) },
			},
			WatchLocks: session.Watch,
			Switch:     sw,
			Report:     func(state any) { report(in.ID, state) },
			Keyboard:   keyboard,
		}
	}
}

type noKeys struct{}

var errNoKeys = errors.New("keys cannot be pressed")

func (noKeys) Down(action.Key) error { return errNoKeys }
func (noKeys) Up(action.Key) error   { return errNoKeys }
