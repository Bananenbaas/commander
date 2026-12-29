// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"maps"
	"slices"
)

type devicesTable struct {
	Off   []string          `toml:"off,omitempty"`
	Names map[string]string `toml:"names,omitempty"`
	Order []string          `toml:"order,omitempty"`
}

func LoadDevices() (off []string, names map[string]string, order []string, err error) {
	s, _, err := load()
	if err != nil {
		return nil, nil, nil, err
	}
	names = map[string]string{}
	if s.Devices == nil {
		return []string{}, names, nil, nil
	}
	off = slices.Clone(s.Devices.Off)
	if off == nil {
		off = []string{}
	}
	maps.Copy(names, s.Devices.Names)
	return off, names, slices.Clone(s.Devices.Order), nil
}

func SaveDevices(off []string, names map[string]string, order []string) error {
	return update(func(s *settings) {
		if len(off) == 0 && len(names) == 0 && len(order) == 0 {
			s.Devices = nil
		} else {
			s.Devices = &devicesTable{Off: slices.Clone(off), Names: maps.Clone(names), Order: slices.Clone(order)}
		}
	})
}

func LoadProfileOrder() ([]string, error) {
	s, _, err := load()
	return s.ProfileOrder, err
}

func SaveProfileOrder(ids []string) error {
	return update(func(s *settings) { s.ProfileOrder = slices.Clone(ids) })
}
