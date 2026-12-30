// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
)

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

func (s *Service) settings() (settingsInfo, error) {
	auto, err := s.d.Autostart()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	upd, err := s.d.CheckUpdates()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	autoPlugins := false
	if s.d.AutoPlugins != nil {
		autoPlugins, err = s.d.AutoPlugins()
		if err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
	}
	devicesOn := upd
	if c := s.d.DeviceUpdates; c != nil {
		devicesOn, err = c.Enabled()
		if err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
	}

	theme, err := s.d.Theme()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	if !validTheme(theme) {
		theme = "system"
	}
	battery, devices, err := s.batterySetting()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	own := false
	if s.d.BatteryOwnIcon != nil {
		if own, err = s.d.BatteryOwnIcon(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
	}
	follow := gameswitch.LeadNone
	if s.d.Follow != nil {
		if follow, err = s.d.Follow(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
		if !gameswitch.ValidLead(follow) {
			follow = gameswitch.LeadNone
		}
	}
	detail := appdata.LogNormal
	if s.d.LogDetail != nil {
		if detail, err = s.d.LogDetail(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
		if detail != appdata.LogDetailed {
			detail = appdata.LogNormal
		}
	}
	limit, none := appdata.DefaultLogLimitMB, false
	if s.d.LogLimit != nil {
		if limit, none, err = s.d.LogLimit(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
	}
	used := 0
	if s.d.LogsSize != nil {
		used = appdata.RoundMB(s.d.LogsSize())
	}
	side := appdata.DefaultSideWidth
	if s.d.SideWidth != nil {
		if side, err = s.d.SideWidth(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
		side = appdata.ClampSideWidth(side)
	}
	disconnected, err := s.showDisconnected()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	logError := ""
	if s.d.LogErr != nil {
		logError = LogFailedText(s.d.LogErr)
	}
	return settingsInfo{LogError: logError, StartWithWindows: auto, CheckUpdates: upd, CheckDeviceUpdates: devicesOn, AutoPlugins: autoPlugins, Theme: theme, Follow: s.followed(follow), FollowDevices: s.followDevices(), Folder: s.d.Dir, LogPath: s.currentLogPath(),
		Portable: s.d.Portable, BatteryTray: battery, BatteryDevices: devices, BatteryOwnIcon: own,
		LogDetail: detail, LogLimitMB: limit, LogNoLimit: none, LogUsedMB: used, ShowDisconnected: disconnected,
		SideWidth: side, SideWidthMin: appdata.MinSideWidth, SideWidthMax: appdata.MaxSideWidth, SideWidthDefault: appdata.DefaultSideWidth}, nil
}

func validLogDetail(l string) bool { return l == appdata.LogNormal || l == appdata.LogDetailed }
