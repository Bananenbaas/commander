// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// The hidden setup switch the installer runs once the files are in place:
//
//	commander.exe --setup "<folder>" --start-with-windows on|off --check-updates on|off --moved-from "<old program folder>"
//
// It saves the folder in the settings, writes or removes the Run value and
// saves the update check, then ends: it takes no lock, shows no window and
// leaves the keyboard alone. Keeping this in Go keeps the settings file and
// the Windows quoting of the Run value in tested code, out of the
// installer's script.
const (
	setupFlag     = "--setup"
	autostartFlag = "--start-with-windows"
	updatesFlag   = "--check-updates"
	movedFlag     = "--moved-from"

	installedExe = "commander.exe"
)

// errBadSetup means the arguments hold --setup but are not what the
// installer passes. No message box says so: the switch shows no window.
var errBadSetup = errors.New("unusable arguments for --setup")

// setupArgs is what --setup is to do. A nil choice is left as it is.
type setupArgs struct {
	dir          string
	autostart    *bool
	checkUpdates *bool
	movedFrom    string
}

// hasSetup reports whether args ask for the setup switch.
func hasSetup(args []string) bool {
	for _, a := range args {
		if a == setupFlag {
			return true
		}
	}
	return false
}

// parseSetup reads the arguments of the setup switch: --setup with a folder,
// and at most once each --start-with-windows and --check-updates with on or
// off and --moved-from with a folder, in any order. Anything else gives
// errBadSetup.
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

// onOff reads on or off.
func onOff(s string) (on, ok bool) {
	switch s {
	case "on":
		return true, true
	case "off":
		return false, true
	}
	return false, false
}

// setupDeps is what runSetup changes; Windows' are the settings and the Run
// key of internal/appdata and internal/autostart.
type setupDeps struct {
	// exe is the running program, the one the Run value is to start.
	exe              string
	saveFolder       func(dir string) error
	saveCheckUpdates func(on bool) error
	// enabled, enable and disable are those of internal/autostart.
	enabled func(exe string) (bool, error)
	enable  func(exe, dir string) error
	disable func() error
	logf    func(string, ...any)
}

// runSetup does what sa asks: the folder, which must be absolute, is made
// when it is missing and saved as the configuration folder; the update check
// is saved; Start with Windows on writes the Run value for this program and
// the folder, off removes it only when it names this program or the one in
// movedFrom, so that a Run value of another Commander is left alone. Each
// step is tried; the error joins those that failed.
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

// setupAutostart switches Start with Windows for runSetup.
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
