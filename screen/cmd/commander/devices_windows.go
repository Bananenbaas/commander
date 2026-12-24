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
	// The window: a listener on the user's pipe, served one window at a
	// time. Without the listener the tray works as before.
	// The device modules that are on start now; the DisplayPad has a loop
	// of its own, apart from the KB7's, and the G703 none: its module
	// makes the one owner that the window's calls and the reads of its
	// battery share, so they never overlap. They end with Commander.
	deps := controlDeps(c.updCtx, c.exe, c.dir, c.upd, c.sup, c.served, c.reg, c.plugins, c.sw, c.bat, c.logf)
	deps.Updated = c.parsed.updatedFrom != ""
	deps.LogErr = c.logErr
	c.svc = control.New(deps)
	// An update found by any check, the automatic ones included, reaches
	// the window as the "update" event.
	c.upd.setOnOffer(c.svc.UpdateFound)
}

func (c *commanderRun) startModules() {
	// The KB7's module only passes its switch on to the supervisor, which
	// was made on or off above as that switch says.
	c.reg.Start(context.Background(), hostFor(c.dir, c.plugins, c.sw, c.logf, c.svc.SetModuleState, c.sup))
	c.bat.setState(c.kb7Shown())
	// The batteries read are those of the modules that are on; a switch in
	// Settings brings the list up to date.
	c.reader = &battery.Reader{Devices: c.reg.Batteries(), OnChange: c.bat.setLevels, Logf: c.logf}
	c.bat.setLevels(c.reader.States())
	c.reg.OnSwitch(func() { c.reader.SetDevices(c.reg.Batteries()) })
	// A rename shows in the tooltips at once, not with the next state.
	c.reg.OnRename(c.bat.renamed)
}

// kb7Shown: the tray shows the KB7 for the state the supervisor is in.
func (c *commanderRun) kb7Shown() (supervisor.State, bool) {
	st := c.sup.State()
	return st, c.svc.KB7Listed(st)
}
