// SPDX-License-Identifier: GPL-2.0-or-later

package control

import "errors"

func (s *Service) setAutoPlugins(on *bool) error {
	if on == nil {
		return nil
	}
	if s.d.SetAutoPlugins == nil {
		return errors.New("automatic plugin updates are unavailable")
	}
	return s.d.SetAutoPlugins(*on)
}

func (s *Service) showDisconnected() (bool, error) {
	if s.d.ShowDisconnected == nil {
		return true, nil
	}
	return s.d.ShowDisconnected()
}

func (s *Service) setShowDisconnected(on *bool) error {
	if on == nil {
		return nil
	}
	if s.d.SetShowDisconnected == nil {
		return errors.New("the devices in the sidebar are not available")
	}
	return s.d.SetShowDisconnected(*on)
}

type settingsInfo struct {
	AutoPlugins        bool            `json:"autoPlugins"`
	CheckDeviceUpdates bool            `json:"checkDeviceUpdates"`
	StartWithWindows   bool            `json:"startWithWindows"`
	CheckUpdates       bool            `json:"checkUpdates"`
	Theme              string          `json:"theme"`
	Follow             string          `json:"follow"`
	FollowDevices      []followDevice  `json:"followDevices"`
	Folder             string          `json:"folder"`
	LogPath            string          `json:"logPath"`
	Portable           bool            `json:"portable"`
	BatteryTray        string          `json:"batteryTray"`
	BatteryDevices     []BatteryDevice `json:"batteryDevices"`
	BatteryOwnIcon     bool            `json:"batteryOwnIcon"`
	LogDetail          string          `json:"logDetail"`
	LogLimitMB         int             `json:"logLimitMB"`
	LogNoLimit         bool            `json:"logNoLimit"`
	LogUsedMB          int             `json:"logUsedMB"`
	ShowDisconnected   bool            `json:"showDisconnected"`
	SideWidth          int             `json:"sideWidth"`
	SideWidthMin       int             `json:"sideWidthMin"`
	SideWidthMax       int             `json:"sideWidthMax"`
	SideWidthDefault   int             `json:"sideWidthDefault"`
	LogError           string          `json:"logError,omitempty"`
}

type settingsChanges struct {
	AutoPlugins        *bool   `json:"autoPlugins"`
	StartWithWindows   *bool   `json:"startWithWindows"`
	CheckUpdates       *bool   `json:"checkUpdates"`
	CheckDeviceUpdates *bool   `json:"checkDeviceUpdates"`
	Theme              *string `json:"theme"`
	BatteryTray        *string `json:"batteryTray"`
	BatteryOwnIcon     *bool   `json:"batteryOwnIcon"`
	Follow             *string `json:"follow"`
	LogDetail          *string `json:"logDetail"`
	LogLimitMB         *int    `json:"logLimitMB"`
	LogNoLimit         *bool   `json:"logNoLimit"`
	ShowDisconnected   *bool   `json:"showDisconnected"`
	SideWidth          *int    `json:"sideWidth"`
}
