// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/BurntSushi/toml"

	"github.com/Bananenbaas/commander/screen/internal/deviceupdate"
)

const appName = "Commander"

var errPortableFolder = errors.New("a portable Commander does not remember its configuration folder")

var portable struct {
	mu  sync.Mutex
	dir string
}

func SetPortable(dir string) {
	portable.mu.Lock()
	defer portable.mu.Unlock()
	portable.dir = dir
}

func Portable() string {
	portable.mu.Lock()
	defer portable.mu.Unlock()
	return portable.dir
}

func roamingDir() (string, error) {
	if d := os.Getenv("APPDATA"); d != "" {
		return d, nil
	}
	return os.UserConfigDir()
}

func localDir() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return d
	}
	if d, err := os.UserCacheDir(); err == nil {
		return d
	}
	return os.TempDir()
}

func localPath(name string) string {
	if d := Portable(); d != "" {
		return filepath.Join(d, name)
	}
	return filepath.Join(localDir(), appName, name)
}

func settingsPath() (string, error) {
	if d := Portable(); d != "" {
		return filepath.Join(d, "settings.toml"), nil
	}
	d, err := roamingDir()
	if err != nil {
		return "", fmt.Errorf("finding the settings folder: %w", err)
	}
	return filepath.Join(d, appName, "settings.toml"), nil
}

type settings struct {
	AutoPlugins            bool                         `toml:"auto_plugins,omitempty"`
	NextPluginUpdate       int64                        `toml:"next_plugin_update,omitempty"`
	CheckDeviceUpdates     *bool                        `toml:"check_device_updates,omitempty"`
	DeviceHistory          *deviceupdate.History        `toml:"device_updates,omitempty"`
	Folder                 string                       `toml:"folder,omitempty"`
	CheckUpdates           bool                         `toml:"check_updates"`
	Theme                  string                       `toml:"theme"`
	BatteryTray            string                       `toml:"battery_tray,omitempty"`
	BatteryOwnIcon         bool                         `toml:"battery_own_icon,omitempty"`
	Follow                 string                       `toml:"follow,omitempty"`
	LogDetail              string                       `toml:"log_detail,omitempty"`
	LogLimitMB             int                          `toml:"log_limit_mb,omitempty"`
	LogNoLimit             bool                         `toml:"log_no_limit,omitempty"`
	LogFolder              string                       `toml:"log_folder,omitempty"`
	SideWidth              int                          `toml:"side_width,omitempty"`
	ShowDisconnected       *bool                        `toml:"show_disconnected_devices,omitempty"`
	ProfileOrder           []string                     `toml:"profile_order,omitempty"`
	Devices                *devicesTable                `toml:"devices,omitempty"`
	PluginConsent          map[string]pluginConsent     `toml:"plugin_consent,omitempty"`
	PluginConsentTakenOver bool                         `toml:"plugin_consent_taken_over,omitempty"`
	PluginConfirm          map[string][]string          `toml:"plugin_confirm,omitempty"`
	FolderLeftovers        map[string]map[string]string `toml:"folder_leftovers,omitempty"`
	UpdateNew              string                       `toml:"update_new,omitempty"`
	ServiceStarts          map[string]string            `toml:"service_starts,omitempty"`
	UpdateOld              string                       `toml:"update_old,omitempty"`
	UpdateOldSum           string                       `toml:"update_old_sum,omitempty"`
	DevicesFiles           string                       `toml:"devices_files,omitempty"`
}

type SettingsError struct {
	Read bool
	Err  error
}

func (e *SettingsError) Error() string { return e.Err.Error() }

func (e *SettingsError) Unwrap() error { return e.Err }

var settingsMu sync.Mutex

func update(change func(s *settings)) error {
	return updateIf(func(s *settings) bool {
		change(s)
		return true
	})
}

func updateIf(change func(s *settings) (isDifferent bool)) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	s, _, err := loadUnlocked()
	if err != nil {
		return &SettingsError{Read: true, Err: err}
	}
	s.PluginConsentTakenOver = true
	if !change(&s) {
		return nil
	}
	if err := save(s); err != nil {
		return &SettingsError{Read: false, Err: err}
	}
	return nil
}

const (
	followNone = "none"
	followKB7  = "kb7"
)

func LoadFollow() (string, error) {
	s, _, err := load()
	if err != nil {
		return "", err
	}
	if s.Follow != followKB7 {
		return followNone, nil
	}
	return s.Follow, nil
}

func SaveFollow(device string) error {
	if !validFollow(device) {
		return fmt.Errorf("unknown device to follow %q", device)
	}
	return update(func(s *settings) { s.Follow = device })
}

func validFollow(device string) bool { return device == followNone || device == followKB7 }

func load() (s settings, found bool, err error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	return loadUnlocked()
}

func readSettings() (path string, raw []byte, err error) {
	path, err = settingsPath()
	if err != nil {
		return "", nil, err
	}
	raw, err = os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return path, nil, nil
	}
	if err != nil {
		return path, nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return path, raw, nil
}

func loadUnlocked() (s settings, found bool, err error) {
	path, raw, err := readSettings()
	if err != nil || raw == nil {
		return settings{}, false, err
	}
	if err := toml.Unmarshal(raw, &s); err != nil {
		return settings{}, true, fmt.Errorf("reading %s: %w", path, err)
	}
	return s, true, nil
}

func LoadFolder() (string, error) {
	s, _, err := load()
	if err != nil {
		return "", err
	}
	return s.Folder, nil
}

func LoadCheckUpdates() (bool, error) {
	s, _, err := load()
	if err != nil {
		return false, err
	}
	return s.CheckUpdates, nil
}

func LoadTheme() (string, error) {
	s, _, err := load()
	if err != nil {
		return "", err
	}
	if s.Theme == "" {
		return "system", nil
	}
	return s.Theme, nil
}

func SaveTheme(theme string) error {
	if !validTheme(theme) {
		return fmt.Errorf("unknown theme %q", theme)
	}
	return update(func(s *settings) { s.Theme = theme })
}

func validTheme(theme string) bool {
	return theme == "system" || theme == "light" || theme == "dark"
}

const (
	DefaultSideWidth = 232
	MinSideWidth     = 180
	MaxSideWidth     = 480
)

func ClampSideWidth(w int) int {
	return min(max(w, MinSideWidth), MaxSideWidth)
}

func LoadSideWidth() (int, error) {
	s, _, err := load()
	if err != nil {
		return 0, err
	}
	if s.SideWidth == 0 {
		return DefaultSideWidth, nil
	}
	return ClampSideWidth(s.SideWidth), nil
}

func SaveSideWidth(w int) error {
	return update(func(s *settings) { s.SideWidth = ClampSideWidth(w) })
}

func LoadBatteryOwnIcon() (bool, error) {
	s, _, err := load()
	if err != nil {
		return false, err
	}
	return s.BatteryOwnIcon, nil
}

func SaveBatteryOwnIcon(own bool) error {
	return update(func(s *settings) { s.BatteryOwnIcon = own })
}

func LoadBatteryTray() (string, error) {
	s, _, err := load()
	if err != nil {
		return "", err
	}
	return s.BatteryTray, nil
}

func SaveBatteryTray(id string) error {
	return update(func(s *settings) { s.BatteryTray = id })
}

func SaveFolder(dir string) error {
	if Portable() != "" {
		return errPortableFolder
	}
	return update(func(s *settings) { s.Folder = dir })
}

func SaveCheckUpdates(on bool) error {
	return update(func(s *settings) { s.CheckUpdates = on })
}

var (
	createTemp = os.CreateTemp
	syncFile   = (*os.File).Sync
)

func save(s settings) error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(s); err != nil {
		return fmt.Errorf("writing the settings: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("writing the settings: %w", err)
	}
	tmp, err := createTemp(filepath.Dir(path), "settings-*.tmp")
	if err != nil {
		return fmt.Errorf("writing the settings: %w", err)
	}
	_, werr := tmp.Write(b.Bytes())
	if werr == nil {
		werr = syncFile(tmp)
	}
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("writing %s: %w", tmp.Name(), err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

func ServiceStart(name string) (string, error) {
	s, _, err := load()
	return s.ServiceStarts[name], err
}

func SaveServiceStart(name, mode string) error {
	return update(func(s *settings) {
		if mode == "" {
			delete(s.ServiceStarts, name)
			return
		}
		if s.ServiceStarts == nil {
			s.ServiceStarts = make(map[string]string)
		}
		s.ServiceStarts[name] = mode
	})
}
