// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

func needsSecondFile() bool { return false }

func (c *commanderRun) cleanLeftovers() {
	if c.exe == "" {
		return
	}
	c.mayTidy = c.parsed.updatedFrom != "" || c.parsed.portable || savedUpdateFiles.noted(c.exe) || c.isInstalled()
	c.ending = savedUpdateFiles.clean(c.exe, c.parsed.updatedFrom != "", c.logf)
}

func (c *commanderRun) isInstalled() bool {
	installed, err := isInstalled(c.exe)
	if err != nil {
		c.logf("old files of the second program stay: %v", err)
	}
	return installed
}

func (c *commanderRun) settleFiles() {
	c.second.Keep()
	if c.ending != "" {
		savedUpdateFiles.removeEnding(c.updCtx, c.ending, c.logf)
	}
	if c.mayTidy && savedUpdateFiles.oldIsGone(c.exe) {
		c.second.Tidy()
	}
	c.second.ByItself(c.updCtx, c.parsed.updatedFrom != "", needsSecondFile())
}
