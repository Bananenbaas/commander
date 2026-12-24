// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/Bananenbaas/commander/screen/internal/lighttest"
)

const lightingKey = `Software\Microsoft\Lighting`

func windowsLighting(path string) (lighttest.WindowsLighting, error) {
	return lightingSettings(path, currentUserValue)
}

func lightingSettings(path string, value func(key, name string) (uint64, error)) (lighttest.WindowsLighting, error) {
	setting := func(key string) (lighttest.Setting, error) {
		v, err := value(key, "AmbientLightingEnabled")
		switch {
		case errors.Is(err, registry.ErrNotExist):
			return lighttest.NotSet, nil
		case err != nil:
			return lighttest.NotSet, err
		case v == 0:
			return lighttest.TurnedOff, nil
		}
		return lighttest.TurnedOn, nil
	}
	all, err := setting(lightingKey)
	if err != nil {
		return lighttest.WindowsLighting{}, err
	}
	this, err := setting(lightingKey + `\Devices\` + strings.TrimPrefix(path, `\\?\`))
	return lighttest.WindowsLighting{All: all, This: this}, err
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
