// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

func newPluginUpdates(c *commanderRun) *plugin.Schedule {
	ready := func() bool {
		cfg, err := layout.Load(c.dir)
		return err == nil && plugin.GamesIdle(cfg, procs.Running)
	}
	s := plugin.NewSchedule(func(ctx context.Context) error {
		return c.plugins.AutoUpdate(ctx, ready, c.pluginUpdated)
	})
	s.Load = appdata.LoadPluginUpdates
	s.Save = appdata.SaveNextPluginUpdate
	return s
}

func (c *commanderRun) pluginSettings(deps *control.Deps) {
	deps.AutoPlugins = func() (bool, error) {
		on, _, err := appdata.LoadPluginUpdates()
		return on, err
	}
	deps.SetAutoPlugins = func(on bool) error {
		if err := appdata.SavePluginUpdates(on); err != nil {
			return err
		}
		c.pluginUpdates.Wake()
		return nil
	}
}

func (c *commanderRun) pluginUpdated(text string) {
	if c.updCtx.Err() == nil {
		c.tr.BalloonAction(appTitle, text, c.win.ctl.open)
	}
}
