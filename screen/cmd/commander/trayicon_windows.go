// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"runtime/debug"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/modules/kb7"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func (c *commanderRun) makeBatteryTray() {
	choice, err := appdata.LoadBatteryTray()
	if err != nil {
		c.logf("the battery icon stays off: %v", err)
		choice = ""
	}
	own, err := appdata.LoadBatteryOwnIcon()
	if err != nil {
		c.logf("the battery shows in Commander's icon: %v", err)
		own = false
	}
	c.bat = newBatteryTray(nil, choice, own, c.prev, func(id string) module.DeviceName { return c.reg.DeviceName(module.ID(id)) }, c.logf)
}

func (c *commanderRun) trayIsUp() {
	if c.parsed.restarted {
		c.record.atReady(func() bool { return reportReady(c.logf) })
		go func() { defer panics.Log(); c.win.ctl.open() }()
	}
	// The tooltip and the battery icon follow the batteries from now on;
	// the first read is made at once, the next every 5 minutes. The reads
	// end with the loop.
	c.bat.attach(c.tr)
	go func() { defer panics.Log(); c.reader.Run(c.updCtx) }()
	if c.logErr != nil {
		c.tr.Balloon(appTitle, control.LogFailedText(c.logErr))
	}
	if c.parsed.updatedFrom != "" {
		c.logf("updated from %s to %s", c.parsed.updatedFrom, version)
		if c.exe != "" {
			go func() { defer panics.Log(); removeOld(c.updCtx, c.exe+".old", c.logf) }()
		}
		c.tr.Balloon(appTitle, control.UpdatedText(version))
	}
	go func() { defer panics.Log(); scheduleChecks(c.updCtx, c.upd, c.logf) }()
}

func (c *commanderRun) onState(st supervisor.State) {
	defer func() {
		if v := recover(); v != nil {
			// OnState can run on the loop goroutine, so ending the
			// process here would skip the clean stop. Drop the update.
			c.logf("tray state update dropped after a panic: %v\n%s", v, debug.Stack())
		}
	}()
	// SetTip, SetFailed and Balloon only post to the tray's thread.
	// The tooltip carries the batteries as well. A KB7 that is
	// switched off or was never seen shows nowhere in the tray: no
	// status in the tooltip, no error icon, no blinking antenna and
	// no balloons.
	shown := c.svc.KB7Listed(st)
	c.bat.setState(st, shown)
	c.tr.SetFailed(shown && st.Phase == supervisor.Failed)
	c.tr.SetAlert(shown && notAnswering(st))
	n := c.reg.DeviceName(kb7.ID)
	bs := balloonsShown(n, c.prev, st, shown)
	if open := c.windowOpen.Load(); open != nil && (*open)() {
		// The window shows a save itself.
		bs = withoutSaved(n, bs)
	}
	bs = append(bs, c.refusal.next(n, st, shown)...)
	for _, b := range bs {
		c.tr.Balloon(b.title, b.text)
	}
	c.prev = st
	// SetState returns at once; the window gets the state as an
	// event, or reads it when it connects.
	c.svc.SetState(st)
}
