// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/autostart"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
)

func (c *commanderRun) switching() bool {
	on, err := switchMarked(switchMark)
	if err != nil {
		c.logf("cannot tell whether another Commander is changing its configuration folder: %v", err)
	}
	return on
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
