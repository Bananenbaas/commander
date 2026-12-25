// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
)

const (
	portableSettings    = "settings.toml"
	maxPortableSettings = 1 << 20
)

type portablePreferences struct {
	Theme          *string      `toml:"theme"`
	BatteryTray    *string      `toml:"battery_tray"`
	BatteryOwnIcon *bool        `toml:"battery_own_icon"`
	Follow         *string      `toml:"follow"`
	SideWidth      *int         `toml:"side_width"`
	SideStatusText *bool        `toml:"side_status_text"`
	Devices        devicesTable `toml:"devices"`
}

func (p portablePreferences) applyTo(s *settings, known func(id string) bool, checkName func(name string) (string, error)) {
	if p.Theme != nil && validTheme(*p.Theme) {
		s.Theme = *p.Theme
	}
	if p.BatteryTray != nil && (*p.BatteryTray == "" || known(*p.BatteryTray)) {
		s.BatteryTray = *p.BatteryTray
	}
	if p.BatteryOwnIcon != nil {
		s.BatteryOwnIcon = *p.BatteryOwnIcon
	}
	if p.Follow != nil && validFollow(*p.Follow) {
		s.Follow = *p.Follow
	}
	if p.SideWidth != nil && *p.SideWidth != 0 {
		s.SideWidth = ClampSideWidth(*p.SideWidth)
	}
	if p.SideStatusText != nil {
		s.SideStatusText = *p.SideStatusText
	}
	var d devicesTable
	if s.Devices != nil {
		d = devicesTable{Off: slices.Clone(s.Devices.Off), Names: maps.Clone(s.Devices.Names)}
	}
	for _, id := range p.Devices.Off {
		if known(id) && !slices.Contains(d.Off, id) {
			d.Off = append(d.Off, id)
		}
	}
	for id, given := range p.Devices.Names {
		name, err := checkName(given)
		if !known(id) || err != nil || name == "" {
			continue
		}
		if d.Names == nil {
			d.Names = map[string]string{}
		}
		d.Names[id] = name
	}
	if len(d.Off) > 0 || len(d.Names) > 0 {
		s.Devices = &d
	}
}

func openPortableHome(home string) (*os.Root, error) {
	was, err := os.Lstat(home)
	if err != nil {
		return nil, err
	}
	if was.Mode().Type() != fs.ModeDir {
		return nil, fmt.Errorf("%s is a link or not a folder", home)
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	is, err := root.Stat(".")
	if err == nil && !os.SameFile(was, is) {
		err = fmt.Errorf("%s was replaced", home)
	}
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return root, nil
}

func readPortableSettings(root *os.Root) ([]byte, error) {
	was, err := root.Lstat(portableSettings)
	if err != nil {
		return nil, err
	}
	if !was.Mode().IsRegular() {
		return nil, errors.New("it is a link or not a file")
	}
	f, err := root.Open(portableSettings)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	is, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(was, is) {
		return nil, errors.New("it was replaced")
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxPortableSettings+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxPortableSettings {
		return nil, fmt.Errorf("it is larger than %d bytes", maxPortableSettings)
	}
	return raw, nil
}

func TakeOverPortable(home, folder string, known func(id string) bool, checkName func(name string) (string, error)) (bool, error) {
	if Portable() != "" {
		return false, nil
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	root, err := openPortableHome(home)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer root.Close()
	path := filepath.Join(home, portableSettings)
	raw, err := readPortableSettings(root)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading %s: %w", path, err)
	}
	var p portablePreferences
	if err := toml.Unmarshal(raw, &p); err != nil {
		return false, fmt.Errorf("reading %s: %w", path, err)
	}
	s, _, err := loadUnlocked()
	if err != nil {
		return false, err
	}
	const taken = portableSettings + ".old"
	if err := root.Rename(portableSettings, taken); err != nil {
		return false, fmt.Errorf("renaming %s: %w", path, err)
	}
	p.applyTo(&s, known, checkName)
	s.Folder = folder
	s.PluginConsentTakenOver = true
	if err := save(s); err != nil {
		return false, errors.Join(err, root.Rename(taken, portableSettings))
	}
	return true, nil
}
