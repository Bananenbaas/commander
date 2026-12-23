// SPDX-License-Identifier: GPL-2.0-or-later

package folder

import "path/filepath"

const (
	SettingsFile = "profiles/settings.toml"
	Profiles     = "games"
	DesktopFile  = Profiles + "/desktop.toml"
	Media        = "media"
	Pictures     = Media + "/pictures"
	Symbols      = Media + "/symbols"
	Backgrounds  = Media + "/backgrounds"
	Fonts        = Media + "/fonts"
	Plugins      = "plugins"
	Changed      = "backup"
	Deleted      = "kept"
)

type Device string

const (
	KB7        Device = "kb7"
	G703       Device = "g703"
	DisplayPad Device = "displaypad"
)

func (d Device) Dir() string {
	if d == DisplayPad {
		return string(d)
	}
	return "devices/" + string(d)
}

func (d Device) Settings() string { return d.Dir() + "/settings.toml" }
func (d Device) Profiles() string { return d.Dir() + "/profiles" }
func (d Device) Defaults() string { return d.Dir() + "/defaults" }

func Path(dir, rel string) string { return filepath.Join(dir, filepath.FromSlash(rel)) }
