// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

var EverestProfilesFolder = paths.EverestProfiles

type EverestFile struct {
	Lighting EverestLighting `toml:"lighting"`
}

type EverestLighting struct {
	Effect     string `toml:"effect" json:"effect"`
	Kind       string `toml:"kind,omitempty" json:"kind,omitempty"`
	Color      string `toml:"color,omitempty" json:"color,omitempty"`
	Color2     string `toml:"color2,omitempty" json:"color2,omitempty"`
	Speed      int    `toml:"speed,omitzero" json:"speed,omitempty"`
	Direction  string `toml:"direction,omitempty" json:"direction,omitempty"`
	Brightness int    `toml:"brightness" json:"brightness"`
}

type EverestAdjust struct {
	Kinds      []string `json:"kinds"`
	Colors     int      `json:"colors"`
	Speed      bool     `json:"speed"`
	Directions []string `json:"directions"`
	Brightness bool     `json:"brightness"`
}

func EverestEffects() map[string]EverestAdjust {
	kinds := []string{"one", "two", "rainbow"}
	return map[string]EverestAdjust{
		"color":     {Colors: 1, Brightness: true},
		"wave":      {kinds, 2, true, []string{"left", "right", "up", "down"}, true},
		"tornado":   {[]string{"one", "rainbow"}, 1, true, []string{"clockwise", "counterclockwise"}, true},
		"breathing": {Kinds: kinds, Colors: 2, Speed: true, Brightness: true},
		"reactive":  {Colors: 2, Speed: true, Brightness: true},
		"matrix":    {Colors: 2, Speed: true, Brightness: true},
		"yeti":      {Colors: 2, Speed: true, Brightness: true},
		"off":       {},
	}
}

func (l EverestLighting) Check() error {
	a, ok := EverestEffects()[l.Effect]
	if !ok {
		return fieldErr("effect", fmt.Errorf("effect: unknown effect %q", l.Effect))
	}
	if l.Brightness < 0 || l.Brightness > 100 || !a.Brightness && l.Brightness != 75 {
		return fieldErr("brightness", fmt.Errorf("brightness: invalid for %s", l.Effect))
	}
	if a.Speed && (l.Speed < 1 || l.Speed > 5) || !a.Speed && l.Speed != 0 {
		return fieldErr("speed", fmt.Errorf("speed: invalid for %s", l.Effect))
	}
	if !choice(a.Kinds, l.Kind) {
		return fieldErr("kind", fmt.Errorf("kind: invalid for %s", l.Effect))
	}
	if !choice(a.Directions, l.Direction) {
		return fieldErr("direction", fmt.Errorf("direction: invalid for %s", l.Effect))
	}
	count := a.Colors
	switch l.Kind {
	case "one":
		count = 1
	case "rainbow":
		count = 0
	}
	for i, c := range []string{l.Color, l.Color2} {
		key := []string{"color", "color2"}[i]
		if i >= count {
			if c != "" {
				return fieldErr(key, fmt.Errorf("%s: extra color", key))
			}
			continue
		}
		if _, err := EverestRGB(c); err != nil {
			return fieldErr(key, fmt.Errorf("%s: %w", key, err))
		}
	}
	return nil
}

func choice(options []string, value string) bool {
	if len(options) == 0 {
		return value == ""
	}
	return slices.Contains(options, value)
}

func EverestRGB(value string) ([3]byte, error) {
	c, err := parseColor(value)
	if err != nil || len(value) != 7 {
		return [3]byte{}, fmt.Errorf("color must be #RRGGBB, got %q", value)
	}
	return [3]byte{c.R, c.G, c.B}, nil
}

func (f EverestFile) Encode() ([]byte, error) { return encode(f) }

func DecodeEverestFile(data []byte) (*EverestFile, error) {
	var f EverestFile
	f.Lighting.Brightness = 75
	md, err := toml.Decode(string(data), &f)
	if err != nil {
		return nil, err
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		k := unknown[0]
		key := k[0]
		if len(k) == 2 && k[0] == "lighting" {
			key = k[1]
		}
		return nil, lightingLine(data, key, fmt.Errorf("unknown key %q", k.String()))
	}
	if md.IsDefined("lighting", "speed") && f.Lighting.Speed == 0 {
		return nil, lightingLine(data, "speed", errors.New("speed must be 1 to 5"))
	}
	if err := f.Lighting.Check(); err != nil {
		var fe *FieldError
		if errors.As(err, &fe) {
			return nil, lightingLine(data, fe.Field, err)
		}
		return nil, err
	}
	return &f, nil
}

func lightingLine(data []byte, key string, err error) error {
	for i, line := range strings.Split(string(data), "\n") {
		name, _, ok := strings.Cut(line, "=")
		if !ok && !strings.HasPrefix(strings.TrimSpace(line), "[") {
			continue
		}
		name, _, _ = strings.Cut(name, "#")
		name = strings.Trim(name, " \t\r[]\"'")
		if name == key || strings.HasSuffix(name, "."+key) {
			return fmt.Errorf("line %d: %w", i+1, err)
		}
	}
	return fmt.Errorf("line 1: %w", err)
}

func EverestFileOf(g *Game) string { return EverestProfilesFolder + "/" + PadFileOf(g) }

func LoadEverest(dir, name string) (*EverestLighting, error) {
	rel := EverestProfilesFolder + "/" + name
	data, err := fileBytes(dir, rel, nil)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f, err := DecodeEverestFile(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	return &f.Lighting, nil
}
