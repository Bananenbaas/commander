// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/listorder"
)

const (
	portableSettings    = "settings.toml"
	maxPortableSettings = 64 << 10
	maxPortableNesting  = 1000
	maxTaken            = 1000
	maxTakenPlugins     = 100
	maxTakenConfirms    = 256
)

var (
	errReplaced  = errors.New("it was replaced")
	beforeRename = func() {}
)

type portablePreferences struct {
	Theme            *string      `toml:"theme"`
	BatteryTray      *string      `toml:"battery_tray"`
	BatteryOwnIcon   *bool        `toml:"battery_own_icon"`
	Follow           *string      `toml:"follow"`
	SideWidth        *int         `toml:"side_width"`
	ShowDisconnected *bool        `toml:"show_disconnected_devices"`
	ProfileOrder     []string     `toml:"profile_order"`
	Devices          devicesTable `toml:"devices"`

	PluginConfirm map[string][]string `toml:"plugin_confirm"`
}

func withConfirms(own, theirs map[string][]string) map[string][]string {
	out := maps.Clone(own)
	if out == nil {
		out = map[string][]string{}
	}
	for _, id := range slices.Sorted(maps.Keys(theirs)) {
		if !confirmID(id) {
			continue
		}
		kept, there := out[id]
		all := addConfirms(kept, theirs[id])
		if len(all) == len(kept) {
			continue
		}
		if !there && len(out) >= maxTakenPlugins {
			id, all = action.EveryID, []string{action.EveryID}
		}
		out[id] = all
	}
	if len(out) == 0 {
		return own
	}
	return out
}

func confirmID(id string) bool { return id == action.EveryID || action.ValidID(id) }

func addConfirms(kept, theirs []string) []string {
	all := slices.Clone(kept)
	for _, a := range theirs {
		if slices.Contains(all, action.EveryID) {
			break
		}
		if !confirmID(a) || slices.Contains(all, a) {
			continue
		}
		if len(all) >= maxTakenConfirms {
			a = action.EveryID
		}
		all = append(all, a)
	}
	return all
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
	if p.ShowDisconnected != nil {
		s.ShowDisconnected = p.ShowDisconnected
	}
	if len(p.ProfileOrder) > 0 {
		s.ProfileOrder = listorder.Placed(nil, p.ProfileOrder, nil)
	}
	s.PluginConfirm = withConfirms(s.PluginConfirm, p.PluginConfirm)
	var d devicesTable
	if s.Devices != nil {
		d = devicesTable{Off: slices.Clone(s.Devices.Off), Names: maps.Clone(s.Devices.Names), Order: slices.Clone(s.Devices.Order)}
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
	order := slices.DeleteFunc(slices.Clone(p.Devices.Order), func(id string) bool { return !known(id) })
	if len(order) > 0 {
		d.Order = listorder.Placed(nil, order, nil)
	}
	if len(d.Off) > 0 || len(d.Names) > 0 || len(d.Order) > 0 {
		s.Devices = &d
	}
}

func openPortableHome(home string) (*os.Root, error) {
	config := filepath.Dir(home)
	program, err := os.OpenRoot(filepath.Dir(config))
	if err != nil {
		return nil, err
	}
	defer program.Close()
	folder, err := openUnlinked(program, filepath.Base(config))
	if err != nil {
		return nil, err
	}
	defer folder.Close()
	return openUnlinked(folder, filepath.Base(home))
}

func openUnlinked(parent *os.Root, name string) (*os.Root, error) {
	path := filepath.Join(parent.Name(), name)
	was, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if was.Mode().Type() != fs.ModeDir {
		return nil, fmt.Errorf("%s is a link or not a folder", path)
	}
	root, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	is, err := root.Stat(".")
	if err == nil && !os.SameFile(was, is) {
		err = fmt.Errorf("%s was replaced", path)
	}
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return root, nil
}

func readPortableSettings(root *os.Root) ([]byte, fs.FileInfo, error) {
	was, err := root.Lstat(portableSettings)
	if err != nil {
		return nil, nil, err
	}
	if !was.Mode().IsRegular() {
		return nil, nil, errors.New("it is a link or not a file")
	}
	f, err := root.Open(portableSettings)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	is, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !os.SameFile(was, is) {
		return nil, nil, errReplaced
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxPortableSettings+1))
	if err != nil {
		return nil, nil, err
	}
	if len(raw) > maxPortableSettings {
		return nil, nil, fmt.Errorf("it is larger than %d bytes", maxPortableSettings)
	}
	if bytes.Count(raw, []byte("["))+bytes.Count(raw, []byte("{"))+bytes.Count(raw, []byte(".")) > maxPortableNesting {
		return nil, nil, fmt.Errorf("it has more than %d brackets, braces and dots", maxPortableNesting)
	}
	return raw, is, nil
}

func reserveTaken(root *os.Root) (string, error) {
	for n := 1; n <= maxTaken; n++ {
		name := portableSettings + ".old"
		if n > 1 {
			name = fmt.Sprintf("%s-%d", name, n)
		}
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return name, f.Close()
	}
	return "", fmt.Errorf("there are %d earlier ones", maxTaken)
}

func moveAside(root *os.Root, read fs.FileInfo) (back func() error, err error) {
	taken, err := reserveTaken(root)
	if err != nil {
		return nil, err
	}
	beforeRename()
	if err := root.Rename(portableSettings, taken); err != nil {
		return nil, errors.Join(err, root.Remove(taken))
	}
	back = func() error { return root.Rename(taken, portableSettings) }
	is, err := root.Lstat(taken)
	if err == nil && !os.SameFile(read, is) {
		err = errReplaced
	}
	if err != nil {
		return nil, errors.Join(err, back())
	}
	return back, nil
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
	raw, read, err := readPortableSettings(root)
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
	back, err := moveAside(root, read)
	if err != nil {
		return false, fmt.Errorf("renaming %s: %w", path, err)
	}
	p.applyTo(&s, known, checkName)
	s.Folder = folder
	s.PluginConsentTakenOver = true
	if err := save(s); err != nil {
		return false, errors.Join(err, back())
	}
	return true, nil
}
