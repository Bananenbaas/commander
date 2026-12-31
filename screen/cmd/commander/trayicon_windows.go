// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"runtime/debug"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/icon"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/modules/kb7"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
	"github.com/Bananenbaas/commander/screen/internal/tray"
)

func (c *commanderRun) drawIcons() (code int, ended bool) {
	var err error
	c.normal, err = icon.TrayICO(icon.Sizes, icon.MarkNone)
	if err == nil {
		c.failed, err = icon.TrayICO(icon.Sizes, icon.MarkFailed)
	}
	if err == nil {
		c.lamp, err = icon.TrayICO(icon.Sizes, icon.MarkLamp)
	}
	if err != nil {
		c.sup.Close()
		c.logf("cannot draw the icon: %v", err)
		messageBox(errorBoxText("Commander can't draw its icon.", err), windows.MB_ICONWARNING)
		return 1, true
	}
	return 0, false
}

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

func (c *commanderRun) showTray() (code int, ended bool) {
	var err error
	c.tr, err = c.out.tray(c.ctx, tray.Options{
		Icon:       c.normal,
		FailedIcon: c.failed,
		AlertIcon:  c.lamp,
		Tip:        tipShown(c.prev, kb7Naming(c.reg)(), c.svc.KB7Listed(c.prev), ""),
		Items:      menu(c.sup, c.out.startup, func() (save, restore bool) { return kb7Items(c.kb7Shown()) }, func() module.DeviceName { return c.reg.DeviceName(kb7.ID) }, c.reg.ReloadAll, c.dir, c.exe, c.logf, c.win.ctl.open, updateItems(c.updCtx, c.upd, c.logf)),
		OnClick:    c.win.ctl.open,
		OnDeviceChange: func() {
			c.reader.Changed()
			c.reg.DevicesChanged()
			c.svc.DevicesChanged()
			c.guests.PluggedChanged()
		},
		OnSuspend: c.guests.Sleep,
		OnResume: func() {
			c.reg.Resumed()
			c.guests.Wake()
		},
		OnEndSession: c.endSession,
	})
	if err != nil {
		c.win.stop()
		if err := c.sup.End(); err != nil {
			c.logf("ending the KB7's part: %v", err)
		}
		c.stopDevices()
		c.logf("cannot show the tray icon: %v", err)
		messageBox(errorBoxText("Commander can't show its icon in the system tray.", err), windows.MB_ICONWARNING)
		return 1, true
	}
	return 0, false
}

func (c *commanderRun) trayIsUp() {
	c.guests.PluggedChanged()
	if c.parsed.restarted {
		c.record.atReady(func() bool { return tellReady(c.out.ready, c.logf) })
		go func() { defer panics.Log(); c.win.ctl.open() }()
	}
	c.bat.attach(c.tr)
	go func() { defer panics.Log(); c.reader.Run(c.updCtx) }()
	if c.logErr != nil {
		c.tr.Balloon(appTitle, control.LogFailedText(c.logErr))
	}
	if c.parsed.updatedFrom != "" {
		c.logf("updated from %s to %s", c.parsed.updatedFrom, version)
		c.tr.Balloon(appTitle, control.UpdatedText(version))
	}
	go func() { defer panics.Log(); c.settleFiles() }()
	go func() { defer panics.Log(); scheduleChecks(c.updCtx, c.upd, c.logf) }()
	go func() {
		defer panics.Log()
		c.deviceUpdates.Schedule(c.updCtx, firstCheck, c.deviceInUse)
	}()
	go func() {
		defer panics.Log()
		c.pluginUpdates.Run(c.updCtx, firstCheck)
	}()
}

func (c *commanderRun) onState(st supervisor.State) {
	defer func() {
		if v := recover(); v != nil {
			c.logf("tray state update dropped after a panic: %v\n%s", v, debug.Stack())
		}
	}()
	shown := c.svc.KB7Listed(st)
	c.bat.setState(st, shown)
	c.tr.SetFailed(shown && st.Phase == supervisor.Failed)
	c.tr.SetAlert(shown && notAnswering(st))
	n := c.reg.DeviceName(kb7.ID)
	bs := balloonsShown(n, c.prev, st, shown)
	if open := c.windowOpen.Load(); open != nil && (*open)() {
		bs = withoutSaved(n, bs)
	}
	bs = append(bs, c.refusal.next(n, st, shown)...)
	for _, b := range bs {
		c.tr.Balloon(b.title, b.text)
	}
	c.prev = st
	c.svc.SetState(st)
}
