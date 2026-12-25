// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// uninstallKey is the installer's entry in Windows' apps list, under
// HKEY_CURRENT_USER: Inno Setup names it after the installer's AppId,
// Bananenbaas.Commander, which never changes. Tests point it elsewhere.
var uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Bananenbaas.Commander_is1`

func isInstalled(exe string) (bool, error) {
	if exe == "" {
		return false, nil
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("opening the apps list entry: %w", err)
	}
	defer k.Close()
	return installedAt(k, exe)
}

func installedAt(k registry.Key, exe string) (bool, error) {
	loc, _, err := k.GetStringValue("InstallLocation")
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the apps list entry: %w", err)
	}
	return loc != "" && sameFolder(loc, filepath.Dir(exe)), nil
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

func portableStart(exe string) (string, error) {
	installed, err := isInstalled(exe)
	if installed {
		return "", nil
	}
	return portableConfig(exe), err
}

func logInstalled(logf func(string, ...any), err error) {
	if err != nil {
		logf("cannot tell whether Commander is installed or portable: %v", err)
	}
}

// setAppsListVersion writes the version of tag (v0.2.0 gives 0.2.0, as the
// installer writes it) as DisplayVersion of the installer's entry, when that
// entry is there and its InstallLocation is the folder of exe: the program
// is the installed Commander. ok is false, with nothing written, for a
// portable or bare Commander.
func setAppsListVersion(exe, tag string) (ok bool, err error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("opening the apps list entry: %w", err)
	}
	defer k.Close()
	if installed, err := installedAt(k, exe); err != nil || !installed {
		return false, err
	}
	if err := k.SetStringValue("DisplayVersion", strings.TrimPrefix(tag, "v")); err != nil {
		return true, fmt.Errorf("writing the apps list entry: %w", err)
	}
	return true, nil
}
