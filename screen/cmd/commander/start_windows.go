// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"context"
	"errors"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func (c *commanderRun) switching() bool {
	on, err := switchMarked(c.out.switching)
	if err != nil {
		c.logf("cannot tell whether another Commander is changing its configuration folder: %v", err)
	}
	return on
}

func (c *commanderRun) lookAtUpdate() (code int, ended bool) {
	if c.exe == "" {
		return 0, false
	}
	c.own = c.out.own(c.exe, savedUpdateFiles, c.logf)
	if c.own == nil {
		return 0, false
	}
	if c.own.start(c.parsed.updatedFrom) != ownfiles.StartOld {
		return 0, false
	}
	c.logf("Commander %s didn't come up at its last start: the version of before it is back, and starts", version)
	if err := c.own.startOld(startProgram, withoutUpdatedFrom(c.args)); err != nil {
		c.logf("starting the version of before the update: %v", err)
		return 0, false
	}
	if from := c.own.from; from != "" {
		c.setAppsList(from)
	}
	return 0, true
}

func (c *commanderRun) notStarted(err error) {
	c.logf("not started: %v", err)
	c.own.notStarted(err)
}

func (c *commanderRun) mayStart() (code int, ended bool) {
	if !c.parsed.restarted && c.switching() {
		c.notStarted(errSwitching)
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

type pluginsOf struct{ c *commanderRun }

func (p pluginsOf) Danger(a action.Plugin) (bool, error) { return p.c.plugins.Danger(a) }

func (p pluginsOf) Action(a action.Plugin, confirmed bool, report func(error)) error {
	return p.c.plugins.Action(a, confirmed, report)
}

func (c *commanderRun) startSupervisor() (code int, ended bool) {
	var err error
	c.keys, c.starts = pressedKeys(c.logf), action.NewLauncher()
	opts := supervisor.Options{
		Logf:     c.logf,
		Version:  version,
		Plugins:  pluginsOf{c},
		Signals:  func() map[string]bool { return c.plugins.Signals() },
		Switch:   c.sw,
		Off:      !kb7On(c.reg),
		Naming:   kb7Naming(c.reg),
		Reloaded: c.reg.ReloadAll,
		OnState:  c.onState,

		KeepLocks: true,
		Keys:      c.keys,
		Starts:    c.starts,
	}
	c.out.kb7(&opts)
	c.sup, err = startUnlessSwitching(c.parsed.restarted, c.switching, func() (*supervisor.Supervisor, error) {
		return newWithRetry(context.Background(), func() (*supervisor.Supervisor, error) {
			return supervisor.New(c.dir, opts)
		}, lockWait, c.parsed.updatedFrom != "" || c.parsed.restarted)
	})
	if err != nil {
		c.notStarted(err)
	}
	if errors.Is(err, errSwitching) {
		return 0, true
	}
	if err != nil {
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
		UpdateSource: newUpdateClient(c.out.web, c.logf).PluginSource,
		Consent:      appdata.PluginConsentStore{},
		Confirms:     appdata.PluginConfirmStore{},
		OnChange: func() {
			c.reg.Values()
			c.svc.PluginsChanged()
		},
		OnValues: func() { c.reg.Values() },
	})
}

func (c *commanderRun) recordStart() {
	if c.exeErr != nil {
		c.logf("cannot find commander.exe itself, so Start with Windows cannot be changed and updates cannot be installed: %v", c.exeErr)
	}
	c.record = startRecord{
		exe: c.exe, dir: c.dir,
		fromArg: c.parsed.fromArg, portable: c.parsed.portable, restarted: c.parsed.restarted,
		forget:     folderLeftovers.forget,
		saveFolder: appdata.SaveFolder,
		enabled:    c.out.startup.enabled,
		enable:     c.out.startup.enable,
		logf:       c.logf,
	}
	c.record.atStart()
}
