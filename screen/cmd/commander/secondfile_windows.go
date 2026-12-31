// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

func needsSecondFile() bool { return false }

func (c *commanderRun) isInstalled() bool {
	installed, err := isInstalled(c.exe)
	if err != nil {
		c.logf("old files of the second program stay: %v", err)
	}
	return installed
}

func (c *commanderRun) mayTidy() bool {
	return c.parsed.updatedFrom != "" || c.parsed.portable || c.own != nil && c.own.hadFiles || c.isInstalled()
}

func (c *commanderRun) setAppsList(tag string) {
	if ok, err := setAppsListVersion(c.exe, tag); err != nil {
		c.logf("the apps list shows another version than %s: %v", tag, err)
	} else if ok {
		c.logf("the apps list shows %s", tag)
	}
}

func (c *commanderRun) settleFiles() {
	c.second.Keep()
	isClean := c.own.settle(c.updCtx, func() { c.setAppsList(version) })
	if isClean && c.own != nil && c.own.isBack {
		c.upd.notify(installFailed, logReason, nil)
	}
	if isClean && c.mayTidy() {
		c.second.Tidy()
	}
	c.second.ByItself(c.updCtx, c.parsed.updatedFrom != "", needsSecondFile())
}
