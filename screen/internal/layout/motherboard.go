// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

var MotherboardSettingsFile = paths.Motherboard.Settings()

var MotherboardEffects = []string{"color", "cycle", "breathing", "off"}

type MotherboardFile struct {
	Boards []BoardSettings `toml:"board,omitempty"`
}

type BoardSettings struct {
	Name  string      `toml:"name"`
	Zones []BoardZone `toml:"zone,omitempty"`
}

type BoardZone struct {
	ID         string `toml:"id"`
	Effect     string `toml:"effect"`
	Color      string `toml:"color"`
	Brightness int    `toml:"brightness"`
	Speed      int    `toml:"speed"`
}

func UnsetBoardZone(id string) BoardZone {
	return BoardZone{ID: id, Color: "#FFFFFF", Brightness: 100, Speed: 3}
}

func (z BoardZone) With(change BoardZone) BoardZone {
	if change.Effect != "" {
		z.Effect = change.Effect
	}
	if change.Color != "" {
		z.Color = change.Color
	}
	if change.Brightness != 0 {
		z.Brightness = change.Brightness
	}
	if change.Speed != 0 {
		z.Speed = change.Speed
	}
	return z
}

func (f *MotherboardFile) Encode() ([]byte, error) { return encode(f) }

func (f *MotherboardFile) Zones(board string) []BoardZone {
	for _, b := range f.Boards {
		if strings.TrimSpace(b.Name) == board {
			return b.Zones
		}
	}
	return nil
}

func DecodeMotherboardFile(data []byte) (*MotherboardFile, error) {
	var f MotherboardFile
	if err := decodeStrict(data, &f); err != nil {
		return nil, err
	}
	if err := f.check(); err != nil {
		return nil, err
	}
	return &f, nil
}

func (f *MotherboardFile) check() error {
	boards := map[string]bool{}
	for _, b := range f.Boards {
		name := strings.TrimSpace(b.Name)
		if name == "" {
			return errors.New("a board needs a name")
		}
		if boards[name] {
			return fmt.Errorf("board %q is there twice", name)
		}
		boards[name] = true
		zones := map[string]bool{}
		for _, z := range b.Zones {
			if err := z.Check(); err != nil {
				return fmt.Errorf("board %q: %w", name, err)
			}
			if zones[z.ID] {
				return fmt.Errorf("board %q: zone %q is there twice", name, z.ID)
			}
			zones[z.ID] = true
		}
	}
	return nil
}

func (z BoardZone) Check() error {
	if z.ID == "" {
		return errors.New("a zone needs an id")
	}
	if !slices.Contains(MotherboardEffects, z.Effect) {
		return fmt.Errorf("zone %q: effect must be one of %s, got %q", z.ID, strings.Join(MotherboardEffects, ", "), z.Effect)
	}
	if _, err := z.RGB(); err != nil {
		return fmt.Errorf("zone %q: %w", z.ID, err)
	}
	if z.Brightness < 1 || z.Brightness > 100 {
		return fmt.Errorf("zone %q: brightness must be 1 to 100, got %d", z.ID, z.Brightness)
	}
	if z.Speed < 1 || z.Speed > 5 {
		return fmt.Errorf("zone %q: speed must be 1 to 5, got %d", z.ID, z.Speed)
	}
	return nil
}

func (z BoardZone) RGB() ([3]byte, error) {
	c, err := parseColor(z.Color)
	if err != nil || len(z.Color) != len("#RRGGBB") {
		return [3]byte{}, fmt.Errorf("color must be #RRGGBB, got %q", z.Color)
	}
	return [3]byte{c.R, c.G, c.B}, nil
}

func LoadMotherboard(dir string, files map[string][]byte) (*MotherboardFile, error) {
	data, err := fileBytes(dir, MotherboardSettingsFile, files)
	if errors.Is(err, fs.ErrNotExist) {
		return &MotherboardFile{}, nil
	}
	if err != nil {
		return nil, err
	}
	f, err := DecodeMotherboardFile(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", MotherboardSettingsFile, err)
	}
	return f, nil
}
