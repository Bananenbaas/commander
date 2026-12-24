// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/Bananenbaas/commander/screen/internal/devicetest"
)

const lightingKey = `Software\Microsoft\Lighting`

func windowsLighting(path string) (devicetest.WindowsLighting, error) {
	return lightingSettings(path, currentUserValue)
}

func lightingSettings(path string, value func(key, name string) (uint64, error)) (devicetest.WindowsLighting, error) {
	setting := func(key string) (devicetest.Setting, error) {
		v, err := value(key, "AmbientLightingEnabled")
		switch {
		case errors.Is(err, registry.ErrNotExist):
			return devicetest.NotSet, nil
		case err != nil:
			return devicetest.NotSet, err
		case v == 0:
			return devicetest.TurnedOff, nil
		}
		return devicetest.TurnedOn, nil
	}
	all, err := setting(lightingKey)
	if err != nil {
		return devicetest.WindowsLighting{}, err
	}
	this, err := setting(lightingKey + `\Devices\` + strings.TrimPrefix(path, `\\?\`))
	return devicetest.WindowsLighting{All: all, This: this}, err
}

func currentUserValue(key, name string) (uint64, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
	if err != nil {
		return 0, err
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	return v, err
}
