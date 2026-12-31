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

const DefaultBrightness = 75

type UnitLight struct {
	ID         string   `toml:"id"`
	Effect     string   `toml:"effect"`
	Colors     []string `toml:"colors,omitempty"`
	Brightness int      `toml:"brightness"`
}

type UnitFile struct {
	Zones []UnitLight `toml:"zone"`
}

func (f UnitFile) Encode() ([]byte, error) { return encode(f) }

func DecodeUnitFile(data []byte) (*UnitFile, error) {
	var raw struct {
		Zones []struct {
			ID         string   `toml:"id"`
			Effect     string   `toml:"effect"`
			Colors     []string `toml:"colors"`
			Brightness *int     `toml:"brightness"`
		} `toml:"zone"`
	}
	md, err := toml.Decode(string(data), &raw)
	if err != nil {
		return nil, err
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		k := unknown[0]
		err := fmt.Errorf("unknown key %q", k.String())
		for i := range raw.Zones {
			if line, own := zoneLine(data, i, k[len(k)-1]); own && len(k) == 2 {
				return nil, fmt.Errorf("line %d: %w", line, err)
			}
		}
		return nil, lightingLine(data, k[len(k)-1], err)
	}
	f := &UnitFile{}
	for i, z := range raw.Zones {
		l := UnitLight{ID: z.ID, Effect: z.Effect, Colors: z.Colors, Brightness: DefaultBrightness}
		if z.Brightness != nil {
			l.Brightness = *z.Brightness
		}
		err := l.check()
		if err == nil && slices.ContainsFunc(f.Zones, func(o UnitLight) bool { return o.ID == l.ID }) {
			err = fieldErr("id", fmt.Errorf("the zone %s is there twice", l.ID))
		}
		if err != nil {
			line, _ := zoneLine(data, i, err.Field)
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		f.Zones = append(f.Zones, l)
	}
	return f, nil
}

func (l UnitLight) check() *FieldError {
	if !paths.ValidPart(l.ID) {
		return fieldErr("id", fmt.Errorf("the zone id %.80q isn't valid", l.ID))
	}
	if !paths.ValidPart(l.Effect) {
		return fieldErr("effect", fmt.Errorf("the effect %.80q isn't valid", l.Effect))
	}
	for _, c := range l.Colors {
		if _, err := EverestRGB(c); err != nil {
			return fieldErr("colors", fmt.Errorf("colors: %w", err))
		}
	}
	if l.Brightness < 1 || l.Brightness > 100 {
		return fieldErr("brightness", fmt.Errorf("brightness must be 1 to 100, got %d", l.Brightness))
	}
	return nil
}

func zoneLine(data []byte, zone int, key string) (line int, own bool) {
	at, line := -1, 1
	for i, text := range strings.Split(string(data), "\n") {
		text = strings.TrimSpace(text)
		if strings.HasPrefix(text, "[") {
			if at++; at == zone {
				line = i + 1
			}
			continue
		}
		name, _, isKey := strings.Cut(text, "=")
		if at == zone && isKey && strings.Trim(name, " \t\"'") == key {
			return i + 1, true
		}
	}
	return line, false
}

func LoadUnitFile(dir string, id paths.Device, name string) (*UnitFile, error) {
	rel := id.Profiles() + "/" + name
	data, err := fileBytes(dir, rel, nil)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f, err := DecodeUnitFile(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	return f, nil
}

func (p UnitPart) effect(id string) (UnitEffect, bool) {
	for _, e := range p.Effects {
		if e.ID == id {
			return e, true
		}
	}
	return UnitEffect{}, false
}

func (p UnitPart) mostColors() int {
	most := 0
	for _, e := range p.Effects {
		most = max(most, e.Colors)
	}
	return most
}

func (p UnitPart) Looks(f UnitFile) []UnitLight {
	out := make([]UnitLight, 0, len(p.Zones))
	for _, z := range p.Zones {
		l := UnitLight{ID: z.ID, Effect: LightOff, Brightness: DefaultBrightness}
		i := slices.IndexFunc(f.Zones, func(l UnitLight) bool { return l.ID == z.ID })
		if z.Untried || i < 0 && p.leavesUnset {
			continue
		}
		if i >= 0 {
			l = f.Zones[i]
		}
		e, known := p.effect(l.Effect)
		if !known || len(l.Colors) < e.Colors {
			l.Effect, e = LightOff, UnitEffect{}
		}
		room := e.Colors
		if room == 0 {
			room = p.mostColors()
		}
		var colors []string
		for _, c := range l.Colors[:min(room, len(l.Colors))] {
			colors = append(colors, strings.ToUpper(c))
		}
		l.Colors = colors
		out = append(out, l)
	}
	return out
}

func (p UnitPart) Sent(looks []UnitLight) []UnitLight {
	out := slices.Clone(looks)
	for i := range out {
		e, _ := p.effect(out[i].Effect)
		if e.Colors == 0 {
			out[i].Colors = nil
		}
		if !e.Brightness {
			out[i].Brightness = 0
		}
	}
	return out
}

func (p UnitPart) CanSet(id string) bool {
	return slices.ContainsFunc(p.Zones, func(z UnitZone) bool { return z.ID == id && !z.Untried })
}

func (p UnitPart) CheckLooks(looks []UnitLight) error {
	seen := map[string]bool{}
	for _, l := range looks {
		if !p.CanSet(l.ID) {
			return fmt.Errorf("unknown zone %.80q", l.ID)
		}
		if seen[l.ID] {
			return fmt.Errorf("the zone %s is there twice", l.ID)
		}
		seen[l.ID] = true
		e, known := p.effect(l.Effect)
		if !known {
			return fmt.Errorf("zone %s: unknown effect %.80q", l.ID, l.Effect)
		}
		if n := len(l.Colors); e.Colors > 0 && n != e.Colors || n > p.mostColors() {
			return fmt.Errorf("zone %s: %s can't have %d colors", l.ID, l.Effect, n)
		}
		if err := l.check(); err != nil {
			return fmt.Errorf("zone %s: %w", l.ID, err)
		}
	}
	least := 1
	if !p.leavesUnset {
		least = len(slices.DeleteFunc(slices.Clone(p.Zones), func(z UnitZone) bool { return z.Untried }))
	}
	if len(seen) < least {
		return fmt.Errorf("%d of at least %d zones are there", len(seen), least)
	}
	return nil
}
