// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

const (
	UnitWrites = "write"
	UnitReads  = "read"

	LightColor = "color"
	LightOff   = "off"

	unitKeyboard   = "keyboard"
	unitMouse      = "mouse"
	unitController = "lighting_controller"

	unitLighting = "lighting"
	maxUnitText  = 64
	maxUnitList  = 32
	maxChannels  = 8
)

type Unit struct {
	ID            string     `toml:"-"`
	Maker         string     `toml:"maker"`
	Name          string     `toml:"name"`
	Kind          string     `toml:"kind"`
	Wireless      bool       `toml:"wireless,omitempty"`
	Access        string     `toml:"access"`
	Software      string     `toml:"software,omitempty"`
	SoftwareStays bool       `toml:"software_stays,omitempty"`
	Parts         []UnitPart `toml:"part,omitempty"`
}

type UnitPart struct {
	Part    string       `toml:"part"`
	V       int          `toml:"v"`
	Scope   string       `toml:"scope"`
	Zones   []UnitZone   `toml:"zone,omitempty"`
	Effects []UnitEffect `toml:"effect,omitempty"`

	leavesUnset bool
}

type UnitZone struct {
	ID      string `toml:"id"`
	Label   string `toml:"label"`
	Empty   bool   `toml:"empty,omitempty"`
	Untried bool   `toml:"untried,omitempty"`
}

type UnitEffect struct {
	ID         string `toml:"id"`
	Colors     int    `toml:"colors,omitzero"`
	Brightness bool   `toml:"brightness,omitempty"`
}

var unitEffects = []UnitEffect{{ID: LightColor, Colors: 1, Brightness: true}, {ID: LightOff}}

func TakeUnit(u Unit) (out Unit, left []string, err error) {
	if !paths.ValidUnit(u.ID) {
		return Unit{}, nil, fmt.Errorf("the id %.80q isn't valid", u.ID)
	}
	for _, f := range []struct {
		name, text string
		mayMiss    bool
	}{{"name", u.Name, false}, {"maker", u.Maker, false}, {"kind", u.Kind, false}, {"software", u.Software, true}} {
		if f.mayMiss && f.text == "" {
			continue
		}
		if err := checkUnitText(f.text); err != nil {
			return Unit{}, nil, fmt.Errorf("%s: %s %w", u.ID, f.name, err)
		}
	}
	if u.Access != UnitWrites && u.Access != UnitReads {
		return Unit{}, nil, fmt.Errorf("%s: unknown access %.80q", u.ID, u.Access)
	}
	if err := checkUnitList(len(u.Parts), "parts"); err != nil {
		return Unit{}, nil, fmt.Errorf("%s: %w", u.ID, err)
	}
	parts := u.Parts
	u.Parts = nil
	for _, p := range parts {
		if p.Part != unitLighting || p.V != 1 || p.Scope != "profile" {
			left = append(left, fmt.Sprintf("part %.80q version %d of %.80q", p.Part, p.V, p.Scope))
			continue
		}
		if len(u.Parts) > 0 {
			return Unit{}, nil, fmt.Errorf("%s: the lighting is there twice", u.ID)
		}
		part, without, err := takeLighting(p)
		if err != nil {
			return Unit{}, nil, fmt.Errorf("%s: %w", u.ID, err)
		}
		left = append(left, without...)
		if part != nil {
			u.Parts = []UnitPart{*part}
		}
	}
	return u, left, nil
}

func checkUnitText(s string) error {
	switch {
	case strings.TrimSpace(s) == "":
		return errors.New("is empty")
	case !utf8.ValidString(s) || strings.IndexFunc(s, unicode.IsControl) >= 0:
		return errors.New("has a character that isn't text")
	case utf8.RuneCountInString(s) > maxUnitText:
		return fmt.Errorf("is longer than %d characters", maxUnitText)
	}
	return nil
}

func checkUnitList(n int, what string) error {
	if n > maxUnitList {
		return fmt.Errorf("%d %s, more than %d", n, what, maxUnitList)
	}
	return nil
}

func takeLighting(p UnitPart) (part *UnitPart, left []string, err error) {
	if err := errors.Join(checkUnitList(len(p.Zones), "zones"), checkUnitList(len(p.Effects), "effects")); err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	for _, z := range p.Zones {
		if !paths.ValidPart(z.ID) {
			return nil, nil, fmt.Errorf("the zone id %.80q isn't valid", z.ID)
		}
		if seen[z.ID] {
			return nil, nil, fmt.Errorf("the zone %s is there twice", z.ID)
		}
		seen[z.ID] = true
		if err := checkUnitText(z.Label); err != nil {
			return nil, nil, fmt.Errorf("the label of zone %s %w", z.ID, err)
		}
	}
	p.Zones = slices.Clone(p.Zones)
	effects := p.Effects
	p.Effects = nil
	seen = map[string]bool{}
	for _, e := range effects {
		if seen[e.ID] {
			return nil, nil, fmt.Errorf("the effect %.80q is there twice", e.ID)
		}
		seen[e.ID] = true
		if slices.Contains(unitEffects, e) {
			p.Effects = append(p.Effects, e)
		} else {
			left = append(left, fmt.Sprintf("effect %.80q with %d colors", e.ID, e.Colors))
		}
	}
	if len(p.Zones) == 0 || len(p.Effects) < len(unitEffects) {
		return nil, append(left, fmt.Sprintf("part %q: it needs a zone, one color, and off", p.Part)), nil
	}
	return &p, left, nil
}

func (u Unit) Lighting() (UnitPart, bool) {
	for _, p := range u.Parts {
		if p.Part == unitLighting {
			p.leavesUnset = u.Kind == unitController
			return p, true
		}
	}
	return UnitPart{}, false
}

func (u Unit) ReadOnly() bool { return u.Access == UnitReads }

func (u Unit) Shown() bool {
	if u.ReadOnly() {
		return u.Kind == unitKeyboard || u.Kind == unitMouse || u.Kind == unitController
	}
	p, _ := u.Lighting()
	switch u.Kind {
	case unitKeyboard:
		return len(p.Zones) == 1
	case unitMouse:
		return len(p.Zones) > 1
	case unitController:
		return len(p.Zones) <= maxChannels && slices.ContainsFunc(p.Zones, func(z UnitZone) bool { return !z.Untried })
	}
	return false
}

type unitSettings struct {
	Device Unit `toml:"device"`
}

func (u Unit) Encode() ([]byte, error) { return encode(unitSettings{u}) }

func DecodeUnit(data []byte, id string) (Unit, error) {
	var s unitSettings
	md, err := toml.Decode(string(data), &s)
	if err != nil {
		return Unit{}, err
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		k := unknown[0]
		return Unit{}, lightingLine(data, k[len(k)-1], fmt.Errorf("unknown key %q", k.String()))
	}
	s.Device.ID = id
	u, _, err := TakeUnit(s.Device)
	return u, err
}

func LoadUnits(dir string) (list []Unit, errs []error) {
	for _, d := range paths.Units(dir) {
		data, err := fileBytes(dir, d.Settings(), nil)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		u, err := DecodeUnit(data, string(d))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", d.Settings(), err))
			continue
		}
		if u.Shown() {
			list = append(list, u)
		}
	}
	return list, errs
}
