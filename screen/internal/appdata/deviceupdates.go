// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import "github.com/Bananenbaas/commander/screen/internal/deviceupdate"

func LoadCheckDeviceUpdates() (bool, error) {
	s, _, err := load()
	if err != nil {
		return false, err
	}
	if s.CheckDeviceUpdates == nil {
		return s.CheckUpdates, nil
	}
	return *s.CheckDeviceUpdates, nil
}

func SaveCheckDeviceUpdates(on bool) error {
	return update(func(s *settings) { s.CheckDeviceUpdates = &on })
}

func LoadDeviceHistory() (deviceupdate.History, error) {
	s, _, err := load()
	if err != nil || s.DeviceHistory == nil {
		return deviceupdate.History{}, err
	}
	return *s.DeviceHistory, nil
}

func SaveDeviceHistory(h deviceupdate.History) error {
	return update(func(s *settings) { s.DeviceHistory = &h })
}
