// SPDX-License-Identifier: GPL-2.0-or-later

// Package appdata keeps Commander's own files: the settings in
// %APPDATA%\Commander\settings.toml, the log in
// %LOCALAPPDATA%\Commander\commander.log, the window's log and WebView2's
// data next to it. A portable Commander keeps all of them in one folder of
// its own instead (SetPortable).
package appdata

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/BurntSushi/toml"
)

const appName = "Commander"

// errPortableFolder is SaveFolder's error for a portable Commander.
var errPortableFolder = errors.New("a portable Commander does not remember its configuration folder")

// portable is the folder of a portable Commander's own files, "" for the
// user's folders. It is set once at the start, before anything else here is
// used.
var portable struct {
	mu  sync.Mutex
	dir string
}

// SetPortable makes Commander keep its settings, its logs and WebView2's
// data in dir (config\commander of a portable Commander) instead of in
// %APPDATA%\Commander and %LOCALAPPDATA%\Commander; "" goes back to those.
// The folder is made when a file is first written there.
func SetPortable(dir string) {
	portable.mu.Lock()
	defer portable.mu.Unlock()
	portable.dir = dir
}

// Portable returns the folder given to SetPortable, "" when Commander is not
// portable.
func Portable() string {
	portable.mu.Lock()
	defer portable.mu.Unlock()
	return portable.dir
}

// roamingDir is %APPDATA%, or the user's configuration folder where that is
// not set (Linux).
func roamingDir() (string, error) {
	if d := os.Getenv("APPDATA"); d != "" {
		return d, nil
	}
	return os.UserConfigDir()
}

// localDir is %LOCALAPPDATA%, or the user's cache folder where that is not
// set (Linux), or the temporary folder as a last resort.
func localDir() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return d
	}
	if d, err := os.UserCacheDir(); err == nil {
		return d
	}
	return os.TempDir()
}

// localPath is name in Commander's folder of local files:
// %LOCALAPPDATA%\Commander, or the portable folder.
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
	// Folder is the configuration folder; a portable Commander has none.
	Folder       string `toml:"folder,omitempty"`
	CheckUpdates bool   `toml:"check_updates"`
	Theme        string `toml:"theme"`
	// BatteryTray is the id of the device whose battery has an icon in the
	// notification area; "" is off.
	BatteryTray string `toml:"battery_tray,omitempty"`
	// BatteryOwnIcon says that the battery has an icon of its own next to
	// Commander's; without it Commander's icon turns into the battery.
	BatteryOwnIcon bool `toml:"battery_own_icon,omitempty"`
	// Follow is the device whose own profile changes switch the game
	// profile (Settings, "Follow the profile of"): "none" or "kb7"; ""
	// before it was ever set.
	Follow string `toml:"follow,omitempty"`
	// LogDetail is the level of the log (Settings, "Log detail"): LogNormal
	// or LogDetailed; "" before it was ever set, which is LogNormal.
	LogDetail string `toml:"log_detail,omitempty"`
	// LogLimitMB is the most all of Commander's logs together may take on
	// disk, in MB (Settings, "Maximum log size"); 0 before it was ever set,
	// which is DefaultLogLimitMB. LogNoLimit ("No limit") keeps every part of
	// the logs, whatever their size.
	LogLimitMB int    `toml:"log_limit_mb,omitempty"`
	LogNoLimit bool   `toml:"log_no_limit,omitempty"`
	LogFolder  string `toml:"log_folder,omitempty"`
	// SideWidth is the width of the window's sidebar in CSS pixels, as the
	// user dragged it; 0 before it was ever set, which is DefaultSideWidth.
	SideWidth int `toml:"side_width,omitempty"`
	// SideStatusText says that each device's row in the window's sidebar
	// shows its status as a word after its name (Settings, "Show device
	// status as text in the sidebar"); false before it was ever set.
	SideStatusText bool `toml:"side_status_text,omitempty"`
	// Devices are the device modules switched off and the names given to
	// devices on this PC (devices.go); nil while there are none.
	Devices *devicesTable `toml:"devices,omitempty"`
	// PluginConsent are the plugins the user allowed to start, by plugin
	// id, each sealed for the Windows user (plugins.go); nil while there
	// are none.
	PluginConsent map[string]pluginConsent `toml:"plugin_consent,omitempty"`
	// PluginConsentTakenOver says that the plugins switched on in the
	// configuration folder in the old way were given a consent record once
	// (TakeOverPluginConsents), or that there were none to take over: every
	// settings file this version makes starts with it (update). After that
	// a yes kept there counts for nothing.
	PluginConsentTakenOver bool                         `toml:"plugin_consent_taken_over,omitempty"`
	FolderLeftovers        map[string]map[string]string `toml:"folder_leftovers,omitempty"`
}

// SettingsError is an error of reading or saving the settings file: Read is
// true when the file could not be read (an error of reading it, or content
// that is not valid), false when it could not be saved. It says the same as
// Err, which it wraps; the layer above words it for the user.
type SettingsError struct {
	Read bool
	Err  error
}

func (e *SettingsError) Error() string { return e.Err.Error() }

func (e *SettingsError) Unwrap() error { return e.Err }

// settingsMu is held around every read of the settings file and around
// every read, change and save of it, so two saves in this process never
// lose each other's change and a read never meets the file while it is
// replaced. Only load and update take it; load and save themselves never
// call a function that takes it again.
var settingsMu sync.Mutex

// update reads the settings, lets change change them and saves them, all
// under settingsMu. A settings file that cannot be read is an error and is
// left alone. Every error is a *SettingsError that says which of the two
// failed.
func update(change func(s *settings)) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	s, found, err := loadUnlocked()
	if err != nil {
		return &SettingsError{Read: true, Err: err}
	}
	if !found {
		// A settings file this version makes has no consents of an older
		// Commander to take over.
		s.PluginConsentTakenOver = true
	}
	change(&s)
	if err := save(s); err != nil {
		return &SettingsError{Read: false, Err: err}
	}
	return nil
}

// The values of Follow, as package gameswitch names its leads.
const (
	followNone = "none"
	followKB7  = "kb7"
)

// LoadFollow returns the device whose own profile changes switch the game
// profile: "none" or "kb7". It is "none" when there are no settings, the
// key is missing or it holds an unknown value.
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

// SaveFollow remembers the device whose own profile changes switch the
// game profile, "none" or "kb7", and keeps the other settings. A settings
// file that cannot be read is an error and is left alone.
func SaveFollow(device string) error {
	switch device {
	case followNone, followKB7:
	default:
		return fmt.Errorf("unknown device to follow %q", device)
	}
	return update(func(s *settings) { s.Follow = device })
}

func TakeOverPortable(home, folder string) (bool, error) {
	if Portable() != "" {
		return false, nil
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	path := filepath.Join(home, "settings.toml")
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading %s: %w", path, err)
	}
	var s settings
	if err := toml.Unmarshal(raw, &s); err != nil {
		return false, fmt.Errorf("reading %s: %w", path, err)
	}
	if _, _, err := loadUnlocked(); err != nil {
		return false, err
	}
	taken := path + ".old"
	if err := os.Rename(path, taken); err != nil {
		return false, fmt.Errorf("renaming %s: %w", path, err)
	}
	s.Folder = folder
	if err := save(s); err != nil {
		return false, errors.Join(err, os.Rename(taken, path))
	}
	return true, nil
}

// load reads the settings under settingsMu. found is false when there is no
// file yet; a file that cannot be read or parsed is an error.
func load() (s settings, found bool, err error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	return loadUnlocked()
}

// loadUnlocked is load for a caller that holds settingsMu.
func loadUnlocked() (s settings, found bool, err error) {
	path, err := settingsPath()
	if err != nil {
		return settings{}, false, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings{}, false, nil
	}
	if err != nil {
		return settings{}, false, fmt.Errorf("reading %s: %w", path, err)
	}
	if err := toml.Unmarshal(raw, &s); err != nil {
		return settings{}, true, fmt.Errorf("reading %s: %w", path, err)
	}
	return s, true, nil
}

// LoadFolder returns the configuration folder remembered in the settings, or
// "" when there are no settings yet.
func LoadFolder() (string, error) {
	s, _, err := load()
	if err != nil {
		return "", err
	}
	return s.Folder, nil
}

// LoadCheckUpdates reports whether Commander may look for updates by itself.
// It is false when there are no settings or the key is missing.
func LoadCheckUpdates() (bool, error) {
	s, _, err := load()
	if err != nil {
		return false, err
	}
	return s.CheckUpdates, nil
}

// LoadTheme returns the theme of the window: "system", "light" or "dark".
// It is "system" when there are no settings or the key is missing.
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

// SaveTheme remembers the theme of the window, which is "system", "light" or
// "dark", and keeps the other settings. A settings file that cannot be read
// is an error and is left alone.
func SaveTheme(theme string) error {
	switch theme {
	case "system", "light", "dark":
	default:
		return fmt.Errorf("unknown theme %q", theme)
	}
	return update(func(s *settings) { s.Theme = theme })
}

// The width of the window's sidebar, in CSS pixels. DefaultSideWidth is the
// width it always had. MinSideWidth keeps the marks, a few letters of every
// name and the GitHub mark in view (VS Code's side bar stops at 170);
// MaxSideWidth keeps the page the larger part of a window of 1100 px.
const (
	DefaultSideWidth = 232
	MinSideWidth     = 180
	MaxSideWidth     = 480
)

// ClampSideWidth returns w within MinSideWidth and MaxSideWidth.
func ClampSideWidth(w int) int {
	return min(max(w, MinSideWidth), MaxSideWidth)
}

// LoadSideWidth returns the width of the window's sidebar: DefaultSideWidth
// when there are no settings or the key is missing or 0, else the value
// kept within MinSideWidth and MaxSideWidth.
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

// SaveSideWidth remembers the width of the window's sidebar, kept within
// MinSideWidth and MaxSideWidth, and keeps the other settings. A settings
// file that cannot be read is an error and is left alone.
func SaveSideWidth(w int) error {
	return update(func(s *settings) { s.SideWidth = ClampSideWidth(w) })
}

// LoadSideStatusText reports whether each device's row in the window's
// sidebar shows its status as a word after its name. It is false when there
// are no settings or the key is missing.
func LoadSideStatusText() (bool, error) {
	s, _, err := load()
	if err != nil {
		return false, err
	}
	return s.SideStatusText, nil
}

// SaveSideStatusText remembers whether each device's row in the window's
// sidebar shows its status as a word, and keeps the other settings. A
// settings file that cannot be read is an error and is left alone.
func SaveSideStatusText(on bool) error {
	return update(func(s *settings) { s.SideStatusText = on })
}

// LoadBatteryOwnIcon reports whether the battery has an icon of its own
// next to Commander's; false (also when there are no settings or the key
// is missing) is Commander's icon turning into the battery.
func LoadBatteryOwnIcon() (bool, error) {
	s, _, err := load()
	if err != nil {
		return false, err
	}
	return s.BatteryOwnIcon, nil
}

// SaveBatteryOwnIcon remembers whether the battery has an icon of its own
// and keeps the other settings. A settings file that cannot be read is an
// error and is left alone.
func SaveBatteryOwnIcon(own bool) error {
	return update(func(s *settings) { s.BatteryOwnIcon = own })
}

// LoadBatteryTray returns the id of the device whose battery has an icon in
// the notification area, such as "g703"; "" (also when there
// are no settings or the key is missing) is off.
func LoadBatteryTray() (string, error) {
	s, _, err := load()
	if err != nil {
		return "", err
	}
	return s.BatteryTray, nil
}

// SaveBatteryTray remembers the device whose battery has an icon in the
// notification area, by its id, or "" for none, and keeps the other
// settings. A settings file that cannot be read is an error and is left
// alone. Which ids are devices is for the caller to know.
func SaveBatteryTray(id string) error {
	return update(func(s *settings) { s.BatteryTray = id })
}

// SaveFolder remembers dir as the configuration folder and keeps the other
// settings. The file is replaced in one step, so a crash never leaves half a
// file. A settings file that cannot be read is an error and is left alone.
// A portable Commander's configuration folder is the one next to it, which
// is never remembered: it is an error then.
func SaveFolder(dir string) error {
	if Portable() != "" {
		return errPortableFolder
	}
	return update(func(s *settings) { s.Folder = dir })
}

// SaveCheckUpdates remembers whether Commander checks for updates by itself
// and keeps the other settings. A settings file that cannot be read is an
// error and is left alone.
func SaveCheckUpdates(on bool) error {
	return update(func(s *settings) { s.CheckUpdates = on })
}

// createTemp makes the file save writes before it is renamed over the
// settings; a test replaces it to make a save fail.
var createTemp = os.CreateTemp

// save replaces the settings file in one step. The caller holds settingsMu
// (update).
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
