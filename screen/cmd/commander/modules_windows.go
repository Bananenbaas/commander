// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"errors"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/session"
)

func hostFor(dir string, plugins *plugin.Manager, sw *gameswitch.Switch, logf func(string, ...any), report func(module.ID, any), keyboard module.Switcher, keys *action.Keys, starts action.Launcher) func(module.Info) module.Host {
	return func(in module.Info) module.Host {
		return module.Host{
			Dir: dir, Version: version, Logf: logf,
			Running: procs.Running,
			NewSteps: func() *run.Steps {
				return run.StartSteps(&action.Executor{Keys: keys, L: starts, Plugins: plugins, Game: sw.SwitchTo}, logf)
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

func pressedKeys(logf func(string, ...any)) *action.Keys {
	inj, err := action.NewInjector()
	if err != nil {
		logf("buttons cannot press keys: %v", err)
		inj = noKeys{}
	}
	return action.NewKeys(inj)
}

type noKeys struct{}

var errNoKeys = errors.New("keys cannot be pressed")

func (noKeys) Down(action.Key) error { return errNoKeys }
func (noKeys) Up(action.Key) error   { return errNoKeys }
