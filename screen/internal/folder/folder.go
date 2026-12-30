// SPDX-License-Identifier: GPL-2.0-or-later

package folder

import "path/filepath"

const (
	SettingsFile = "settings.toml"
	Devices      = "devices"
	Profiles     = "profiles"
	DesktopFile  = Profiles + "/desktop.toml"
	Media        = "media"
	Pictures     = Media + "/pictures"
	Symbols      = Media + "/symbols"
	Backgrounds  = Media + "/backgrounds"
	Fonts        = Media + "/fonts"
	Plugins      = "plugins"
	Changed      = "backup/changed"
	Deleted      = "backup/deleted"
)

type Device string

const (
	KB7         Device = "kb7"
	G703        Device = "g703"
	DisplayPad  Device = "displaypad"
	Everest     Device = "everest"
	Motherboard Device = "motherboard"
)

var (
	EverestFolder   = Everest.Dir()
	EverestSettings = Everest.Settings()
	EverestProfiles = Everest.Profiles()
)

func (d Device) Dir() string      { return Devices + "/" + string(d) }
func (d Device) Settings() string { return d.Dir() + "/settings.toml" }
func (d Device) Profiles() string { return d.Dir() + "/profiles" }
func (d Device) Defaults() string { return d.Dir() + "/defaults" }

func Path(dir, rel string) string { return filepath.Join(dir, filepath.FromSlash(rel)) }
