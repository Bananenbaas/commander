// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	portableFolder = "config"
	portableOwn    = "commander"
)

func portableConfig(exe string) string {
	if exe == "" {
		return ""
	}
	dir := filepath.Join(filepath.Dir(exe), portableFolder)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return ""
	}
	return dir
}

func portableHome(config string) string {
	return filepath.Join(config, portableOwn)
}

func builtIn(id string) bool {
	return slices.ContainsFunc(modules, func(m module.Module) bool { return string(m.Info().ID) == id })
}

func takeOverSettings(exe, portable string, logf func(string, ...any), dirs ...string) error {
	config := portableConfig(exe)
	if config == "" || portable != "" {
		return nil
	}
	for _, dir := range dirs {
		if dir == "" || !sameFolder(dir, config) {
			continue
		}
		folder, err := filepath.Abs(dir)
		if err != nil {
			logf("the settings in %s are not taken over: %v", portableHome(config), err)
			return err
		}
		took, err := appdata.TakeOverPortable(portableHome(config), folder, builtIn, module.CheckName)
		if err != nil {
			logf("the settings in %s are not taken over: %v", portableHome(config), err)
		} else if took {
			logf("the preferences in %s are taken over, without its updates and log settings; a plugin allowed only there asks again when it is switched on", portableHome(config))
		}
		return err
	}
	return nil
}

func takeOverAtSetup(sa setupArgs, exe, portable string, logf func(string, ...any)) error {
	saved, err := appdata.LoadFolder()
	if err != nil {
		logf("setup: reading the settings: %v", err)
	}
	err = takeOverSettings(exe, portable, logf, sa.dir, saved)
	if sa.movedFrom != "" {
		err = errors.Join(err, takeOverSettings(filepath.Join(sa.movedFrom, installedExe), "", logf, sa.dir, saved))
	}
	return err
}

func samePath(a, b string) bool {
	aa, err := filepath.Abs(a)
	if err != nil {
		return false
	}
	bb, err := filepath.Abs(b)
	if err != nil {
		return false
	}
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
}

func sameFolder(a, b string) bool {
	if samePath(a, b) {
		return true
	}
	fa, err := os.Stat(a)
	if err != nil {
		return false
	}
	fb, err := os.Stat(b)
	return err == nil && os.SameFile(fa, fb)
}
