// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	setupFlag     = "--setup"
	autostartFlag = "--start-with-windows"
	updatesFlag   = "--check-updates"
	movedFlag     = "--moved-from"

	installedExe = "commander.exe"
)

var errBadSetup = errors.New("unusable arguments for --setup")

type setupArgs struct {
	dir          string
	autostart    *bool
	checkUpdates *bool
	movedFrom    string
}

func hasSetup(args []string) bool {
	for _, a := range args {
		if a == setupFlag {
			return true
		}
	}
	return false
}

func parseSetup(args []string) (setupArgs, error) {
	var sa setupArgs
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if seen[a] || i+1 >= len(args) {
			return setupArgs{}, errBadSetup
		}
		seen[a] = true
		i++
		v := args[i]
		switch a {
		case setupFlag:
			if v == "" {
				return setupArgs{}, errBadSetup
			}
			sa.dir = v
		case movedFlag:
			if v == "" {
				return setupArgs{}, errBadSetup
			}
			sa.movedFrom = v
		case autostartFlag, updatesFlag:
			on, ok := onOff(v)
			if !ok {
				return setupArgs{}, errBadSetup
			}
			if a == autostartFlag {
				sa.autostart = &on
			} else {
				sa.checkUpdates = &on
			}
		default:
			return setupArgs{}, errBadSetup
		}
	}
	if sa.dir == "" {
		return setupArgs{}, errBadSetup
	}
	return sa, nil
}

func onOff(s string) (on, ok bool) {
	switch s {
	case "on":
		return true, true
	case "off":
		return false, true
	}
	return false, false
}

const setupLostPreferences = 3

func setupCode(choices, preferences error) int {
	switch {
	case choices != nil:
		return 1
	case preferences != nil:
		return setupLostPreferences
	}
	return 0
}

type setupDeps struct {
	exe              string
	saveFolder       func(dir string) error
	saveCheckUpdates func(on bool) error
	enabled          func(exe string) (bool, error)
	enable           func(exe, dir string) error
	disable          func() error
	logf             func(string, ...any)
}

func runSetup(sa setupArgs, d setupDeps) error {
	if !filepath.IsAbs(sa.dir) {
		return fmt.Errorf("the folder %q is not a full path", sa.dir)
	}
	dir := filepath.Clean(sa.dir)
	var errs []error
	fail := func(what string, err error) {
		d.logf("setup: %s: %v", what, err)
		errs = append(errs, fmt.Errorf("%s: %w", what, err))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail("making the configuration folder", err)
	} else if err := d.saveFolder(dir); err != nil {
		fail("saving the configuration folder", err)
	} else {
		d.logf("setup: configuration folder %s", dir)
	}
	if sa.checkUpdates != nil {
		if err := d.saveCheckUpdates(*sa.checkUpdates); err != nil {
			fail("saving Check for updates automatically", err)
		} else {
			d.logf("setup: Check for updates automatically %s", onOffText(*sa.checkUpdates))
		}
	}
	if sa.autostart != nil {
		if err := setupAutostart(*sa.autostart, dir, sa.movedFrom, d); err != nil {
			fail("Start with Windows", err)
		}
	}
	return errors.Join(errs...)
}

func setupAutostart(on bool, dir, movedFrom string, d setupDeps) error {
	if d.exe == "" {
		return errNoExe
	}
	if on {
		if err := d.enable(d.exe, dir); err != nil {
			return err
		}
		d.logf("setup: Start with Windows on")
		return nil
	}
	mine, err := d.enabled(d.exe)
	if err == nil && !mine && movedFrom != "" {
		mine, err = d.enabled(filepath.Join(movedFrom, installedExe))
	}
	if err != nil {
		return err
	}
	if !mine {
		d.logf("setup: Start with Windows off; a Run value of another program is left as it is")
		return nil
	}
	if err := d.disable(); err != nil {
		return err
	}
	d.logf("setup: Start with Windows off")
	return nil
}

func onOffText(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
