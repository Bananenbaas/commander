// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

var uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Bananenbaas.Commander_is1`

func setAppsListVersion(exe, tag string) (ok bool, err error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("opening the apps list entry: %w", err)
	}
	defer k.Close()
	loc, _, err := k.GetStringValue("InstallLocation")
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the apps list entry: %w", err)
	}
	if loc == "" || !samePath(loc, filepath.Dir(exe)) {
		return false, nil
	}
	if err := k.SetStringValue("DisplayVersion", strings.TrimPrefix(tag, "v")); err != nil {
		return true, fmt.Errorf("writing the apps list entry: %w", err)
	}
	return true, nil
}
