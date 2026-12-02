// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"maps"
	"slices"
)

// devicesTable is the [devices] table of the settings: which device modules
// are switched off on this PC, and the names the player gave devices.
//
//	[devices]
//	off = ["displaypad"]
//	names = { displaypad = "Stream pad" }
type devicesTable struct {
	// Off lists the ids of the modules that are off. A module not listed
	// is on, so a missing table means every module is on.
	Off []string `toml:"off,omitempty"`
	// Names are the names given to devices, by module id; a device not
	// listed is named by its product.
	Names map[string]string `toml:"names,omitempty"`
}

// LoadDevices returns the ids of the device modules switched off and the
// names given to devices. Both are empty when there are no settings or no
// [devices] table. Ids Commander does not know are returned as they are.
func LoadDevices() (off []string, names map[string]string, err error) {
	s, _, err := load()
	if err != nil {
		return nil, nil, err
	}
	names = map[string]string{}
	if s.Devices == nil {
		return []string{}, names, nil
	}
	off = slices.Clone(s.Devices.Off)
	if off == nil {
		off = []string{}
	}
	maps.Copy(names, s.Devices.Names)
	return off, names, nil
}

// SaveDevices remembers the device modules switched off and the names
// given to devices, and keeps the other settings. With neither, the
// [devices] table is taken out. A settings file that cannot be read is an
// error and is left alone.
func SaveDevices(off []string, names map[string]string) error {
	s, _, err := load()
	if err != nil {
		return err
	}
	if len(off) == 0 && len(names) == 0 {
		s.Devices = nil
	} else {
		s.Devices = &devicesTable{Off: slices.Clone(off), Names: maps.Clone(names)}
	}
	return save(s)
}
