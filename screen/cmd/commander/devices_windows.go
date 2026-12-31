// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"context"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/pcinfo"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func (c *commanderRun) makeRegistry() (code int, ended bool) {
	board, err := pcinfo.Board()
	if err != nil {
		c.logf("motherboard: not offered: %v", err)
	}
	c.reg, err = newRegistry(module.PC{Board: board}, c.logf)
	if err != nil {
		c.logf("not started: %v", err)
		messageBox(errorBoxText("Commander can't start.", err), windows.MB_ICONWARNING)
		return 1, true
	}
	return 0, false
}

func (c *commanderRun) followLead() {
	lead, err := appdata.LoadFollow()
	if err != nil {
		c.logf("Follow the profile of is None: %v", err)
		lead = gameswitch.LeadNone
	}
	c.sw = gameswitch.New(lead)
}

func (c *commanderRun) makeService() {
	c.makeGuests()
	deps := controlDeps(c.updCtx, c.exe, c.dir, c.upd, c.sup, c.served, c.reg, pausesBoth{c.reg, c.guests}, c.plugins, c.sw, c.bat, c.logf)
	c.deviceUpdates = newDeviceUpdates(c)
	c.upd.deviceSettingsChanged = c.deviceUpdates.Wake
	deps.DeviceUpdates = c.deviceUpdates
	c.pluginUpdates = newPluginUpdates(c)
	c.pluginSettings(&deps)
	deps.Stopping = c.updCtx
	deps.Updated = c.parsed.updatedFrom != ""
	deps.LogErr = c.logErr
	deps.MissingFile = c.guests.Missing
	deps.FetchFile = fetchFor(c.updCtx, c.second.Fetch, c.guests.FileIsThere, c.logf)
	c.svc = control.New(deps)
	c.upd.setOnOffer(c.svc.UpdateFound)
}

func (c *commanderRun) startModules() {
	c.reg.Start(context.Background(), hostFor(c.dir, c.plugins, c.sw, c.logf, c.svc.SetModuleState, c.sup, c.keys, c.starts))
	c.bat.setState(c.kb7Shown())
	c.reader = &battery.Reader{Devices: c.reg.Batteries(), OnChange: c.levelsRead, Logf: c.logf}
	c.bat.setLevels(c.reader.States())
	c.reg.OnSwitch(func() {
		c.guests.Switched()
		c.reader.SetDevices(c.reg.Batteries())
		c.deviceUpdates.Wake()
		c.svc.ModulesChanged()
	})
	c.reader.SetDevices(c.reg.Batteries())
	c.reg.OnRename(c.bat.renamed)
	c.reg.OnOrder(func() { c.reader.SetDevices(c.reg.Batteries()) })
	c.guests.Begin()
}

func (c *commanderRun) levelsRead(levels []battery.State) {
	c.bat.setLevels(levels)
	c.svc.BatteryChanged()
}

func (c *commanderRun) kb7Shown() (supervisor.State, bool) {
	st := c.sup.State()
	return st, c.svc.KB7Listed(st)
}
