// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/modules/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/modules/logitech"
)

// modules are the device modules built in: the only place that names
// them. Taking one out is deleting its line, its import and its folder
// under internal/modules/. The KB7 is not a module yet.
var modules = []module.Module{logitech.Module{}, displaypad.Module{}}

// newRegistry is the registry of the modules built in, with the switches
// and names of settings.toml; when those cannot be read, every module is
// on and named by its product, and what is switched later is saved anew.
func newRegistry(logf func(string, ...any)) (*module.Registry, error) {
	off, names, err := appdata.LoadDevices()
	if err != nil {
		logf("every device is switched on: %v", err)
	}
	return module.NewRegistry(modules, module.Settings{Off: off, Names: names}, func(s module.Settings) error {
		if err := appdata.SaveDevices(s.Off, s.Names); err != nil {
			logf("the devices were not saved: %v", err)
			return err
		}
		return nil
	})
}
