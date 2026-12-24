// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"context"
	"errors"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/autostart"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func (c *commanderRun) switching() bool {
	on, err := switchMarked(switchMark)
	if err != nil {
		c.logf("cannot tell whether another Commander is changing its configuration folder: %v", err)
	}
	return on
}

func (c *commanderRun) mayStart() (code int, ended bool) {
	if !c.parsed.restarted && c.switching() {
		c.logf("not started: %v", errSwitching)
		return 0, true
	}

	err := c.parseErr
	c.dir = c.parsed.dir
	if errors.Is(err, errBadArgs) {
		c.logf("unusable arguments: %q", c.args)
		messageBox(tooManyArgsText, windows.MB_ICONINFORMATION)
		return 1, true
	}
	if errors.Is(err, errNoFolder) {
		c.logf("no usable configuration folder in the arguments %q or the settings", c.args)
		messageBox(usageText, windows.MB_ICONINFORMATION)
		return 1, true
	}
	if err != nil {
		c.logf("cannot read the settings: %v", err)
		messageBox(errorBoxText("Commander can't read its settings.", err), windows.MB_ICONWARNING)
		return 1, true
	}
	return 0, false
}

func (c *commanderRun) startSupervisor() (code int, ended bool) {
	var err error
	opts := supervisor.Options{
		Logf:    c.logf,
		Version: version,
		Plugin:  func(p, a string) error { return c.plugins.Action(p, a) },
		Signals: func() map[string]bool { return c.plugins.Signals() },
		Switch:  c.sw,
		// With the KB7 switched off in Settings nothing is loaded for it
		// and nothing opens it, from the start.
		Off:    !kb7On(c.reg),
		Naming: kb7Naming(c.reg),
		// A reload Commander makes by itself, once a folder that could not
		// be loaded loads again, has the other devices read it too, as
		// Reload configuration in the tray does.
		Reloaded: c.reg.ReloadAll,
		OnState:  c.onState,
	}
	// After an update the old Commander may still be giving back the locks.
	c.sup, err = startUnlessSwitching(c.parsed.restarted, c.switching, func() (*supervisor.Supervisor, error) {
		return newWithRetry(context.Background(), func() (*supervisor.Supervisor, error) {
			return supervisor.New(c.dir, opts)
		}, lockWait, c.parsed.updatedFrom != "" || c.parsed.restarted)
	})
	if errors.Is(err, errSwitching) {
		c.logf("not started: %v", err)
		return 0, true
	}
	if err != nil {
		c.logf("not started: %v", err)
		if msg, ok := heldMessage(err); ok {
			messageBox(msg, windows.MB_ICONINFORMATION)
		} else {
			messageBox(errorBoxText("Commander can't start.", err), windows.MB_ICONWARNING)
		}
		return 1, true
	}
	c.dir = c.sup.Dir()
	c.logf("configuration folder: %s", c.dir)
	return 0, false
}

func (c *commanderRun) makePlugins() {
	c.plugins = plugin.New(plugin.Options{
		Dir: c.dir, Version: version, Logf: c.logf,
		// The yes of the user is kept with Commander's own settings, sealed
		// for this Windows user, not in the configuration folder.
		Consent: appdata.PluginConsentStore{},
		// Started below, once the modules and svc are there. Only the
		// DisplayPad draws plugin values; the KB7 shows none.
		OnChange: func() {
			c.reg.Values()
			c.svc.PluginsChanged()
		},
	})
}

func (c *commanderRun) recordStart() {
	if c.exeErr != nil {
		c.logf("cannot find commander.exe itself, so Start with Windows cannot be changed and updates cannot be installed: %v", c.exeErr)
	}
	if c.exe != "" {
		// Files left by an update. After a restart the old program may still
		// be ending, so its .old is left to the retry once the tray is up.
		for _, err := range cleanLeftovers(c.exe, c.parsed.updatedFrom != "") {
			c.logf("leftover of an update not removed: %v", err)
		}
	}
	c.record = startRecord{
		exe: c.exe, dir: c.dir,
		fromArg: c.parsed.fromArg, portable: c.parsed.portable, restarted: c.parsed.restarted,
		forget:     folderLeftovers.forget,
		saveFolder: appdata.SaveFolder,
		enabled:    autostart.Enabled,
		enable:     autostart.Enable,
		logf:       c.logf,
	}
	c.record.atStart()
}
