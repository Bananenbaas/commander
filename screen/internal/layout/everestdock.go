// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/BurntSushi/toml"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

const (
	EverestDockMinSeconds = 5
	EverestDockMaxSeconds = 3600
)

var (
	EverestSettingsFile = paths.EverestSettings
	EverestClocks       = []string{"digital", "analog"}
	EverestShows        = []string{"clock", "stopwatch", "timer", "volume", "brightness", "cpu", "gpu", "disk", "internet", "memory", "picture"}
)

const EverestShowsAPM = "apm"

type EverestSettings struct {
	Dock *EverestDock `toml:"dock"`
}

type EverestMenus struct {
	Clock      bool `toml:"clock" json:"clock"`
	Profile    bool `toml:"profile" json:"profile"`
	Lighting   bool `toml:"lighting" json:"lighting"`
	Volume     bool `toml:"volume" json:"volume"`
	Brightness bool `toml:"brightness" json:"brightness"`
	PCInfo     bool `toml:"pc_info" json:"pcInfo"`
}

type EverestDock struct {
	Clock            string       `toml:"clock" json:"clock"`
	MenuColor        string       `toml:"menu_color" json:"menuColor"`
	Screensaver      bool         `toml:"screensaver" json:"screensaver"`
	ScreensaverAfter int          `toml:"screensaver_after" json:"screensaverAfter"`
	ScreensaverShows string       `toml:"screensaver_shows" json:"screensaverShows"`
	ScreenOff        bool         `toml:"screen_off" json:"screenOff"`
	ScreenOffAfter   int          `toml:"screen_off_after" json:"screenOffAfter"`
	Menus            EverestMenus `toml:"menus" json:"menus"`
}

var everestDockKeys = [][]string{
	{"clock"}, {"menu_color"}, {"screensaver"}, {"screensaver_after"}, {"screensaver_shows"}, {"screen_off"}, {"screen_off_after"},
	{"menus", "clock"}, {"menus", "profile"}, {"menus", "lighting"}, {"menus", "volume"}, {"menus", "brightness"}, {"menus", "pc_info"},
}

func EverestDockDefault() EverestDock {
	return EverestDock{
		Clock: "digital", MenuColor: "#F0CC20", Screensaver: true, ScreensaverAfter: 30, ScreensaverShows: "clock", ScreenOffAfter: 30,
		Menus: EverestMenus{Clock: true, Profile: true, Lighting: true, Volume: true, Brightness: true, PCInfo: true},
	}
}

func (d EverestDock) Check() error {
	if d.Menus == (EverestMenus{}) {
		return fieldErr("menus", errors.New("menus: at least one must be on"))
	}
	if !slices.Contains(EverestClocks, d.Clock) {
		return fieldErr("clock", fmt.Errorf("clock: unknown clock %q", d.Clock))
	}
	if _, err := EverestRGB(d.MenuColor); err != nil {
		return fieldErr("menu_color", fmt.Errorf("menu_color: %w", err))
	}
	if d.ScreensaverShows != EverestShowsAPM && !slices.Contains(EverestShows, d.ScreensaverShows) {
		return fieldErr("screensaver_shows", fmt.Errorf("screensaver_shows: unknown choice %q", d.ScreensaverShows))
	}
	for _, t := range []struct {
		key     string
		seconds int
	}{{"screensaver_after", d.ScreensaverAfter}, {"screen_off_after", d.ScreenOffAfter}} {
		if t.seconds < EverestDockMinSeconds || t.seconds > EverestDockMaxSeconds {
			return fieldErr(t.key, fmt.Errorf("%s: must be %d to %d", t.key, EverestDockMinSeconds, EverestDockMaxSeconds))
		}
	}
	return nil
}

func (s EverestSettings) Encode() ([]byte, error) { return encode(s) }

func DecodeEverestSettings(data []byte) (*EverestSettings, error) {
	var s EverestSettings
	md, err := toml.Decode(string(data), &s)
	if err != nil {
		return nil, err
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		k := unknown[0]
		return nil, lightingLine(data, k[len(k)-1], fmt.Errorf("unknown key %q", k.String()))
	}
	if s.Dock == nil {
		return &s, nil
	}
	for _, key := range everestDockKeys {
		full := append(toml.Key{"dock"}, key...)
		if !md.IsDefined(full...) {
			return nil, lightingLine(data, "dock", fmt.Errorf("missing key %q", full.String()))
		}
	}
	if err := s.Dock.Check(); err != nil {
		var fe *FieldError
		if errors.As(err, &fe) {
			return nil, lightingLine(data, fe.Field, err)
		}
		return nil, err
	}
	return &s, nil
}

func LoadEverestDock(dir string) (*EverestDock, error) {
	data, err := fileBytes(dir, EverestSettingsFile, nil)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s, err := DecodeEverestSettings(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", EverestSettingsFile, err)
	}
	return s.Dock, nil
}
