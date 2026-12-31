// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"fmt"
	"reflect"
	"regexp"
	"strconv"
)

const (
	protocol     = 1
	maxLine      = 64 << 10
	maxEnd       = 1 << 20
	maxNumber    = 1<<53 - 1
	maxUnits     = 256
	maxOpenCalls = 4
	maxPresses   = 200
	maxLogs      = 20
	maxPiece     = 32 << 10
	maxPieces    = 64
	maxWithin    = 180_000
)

type (
	Count   uint64
	Number  uint64
	Percent uint8
	Unit    string
	Color   string
	Bytes   []byte

	within uint32
)

type Use struct {
	Unit Unit
	Gen  Count
}

var colorForm = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func inRange(n, least, most uint64) error {
	if n < least || n > most {
		return fmt.Errorf("%d isn't a number from %d to %d", n, least, most)
	}
	return nil
}

func (n Count) check() error   { return inRange(uint64(n), 1, maxNumber) }
func (n Number) check() error  { return inRange(uint64(n), 0, maxNumber) }
func (n Percent) check() error { return inRange(uint64(n), 0, 100) }
func (n within) check() error  { return inRange(uint64(n), 1, maxWithin) }

func (u Unit) check() error {
	if len(u) > 1 {
		n, err := strconv.ParseUint(string(u[1:]), 10, 32)
		if err == nil && n > 0 && string(u) == "u"+strconv.FormatUint(n, 10) {
			return nil
		}
	}
	return fmt.Errorf("%.40q isn't a device number, such as u3", string(u))
}

func (c Color) check() error {
	if !colorForm.MatchString(string(c)) {
		return fmt.Errorf("%.40q isn't a color, such as #ff8800", string(c))
	}
	return nil
}

type (
	Part       interface{ offered() }
	PartNow    interface{ now() }
	PartWanted interface{ wanted() }

	LightingPart struct {
		Part    PartName `json:"part"`
		V       uint8    `json:"v"`
		Scope   Scope    `json:"scope"`
		Zones   []Zone   `json:"zones"`
		Effects []Effect `json:"effects"`
	}
	ButtonsPart struct {
		Part    PartName     `json:"part"`
		V       uint8        `json:"v"`
		Scope   Scope        `json:"scope"`
		Rows    uint8        `json:"rows"`
		Columns uint8        `json:"columns"`
		Picture *PictureSize `json:"picture,omitzero"`
	}
	ScreenPart struct {
		Part       PartName `json:"part"`
		V          uint8    `json:"v"`
		Scope      Scope    `json:"scope"`
		Brightness bool     `json:"brightness"`
	}
	BatteryPart struct {
		Part PartName `json:"part"`
		V    uint8    `json:"v"`
	}
	DPIPart struct {
		Part  PartName `json:"part"`
		V     uint8    `json:"v"`
		Scope Scope    `json:"scope"`
		Most  uint32   `json:"most"`
	}
	SoftwarePart struct {
		Part PartName `json:"part"`
		V    uint8    `json:"v"`
	}

	Zone struct {
		ID      string `json:"id"`
		Label   string `json:"label"`
		Untried bool   `json:"untried,omitzero"`
	}
	Effect struct {
		ID         EffectName `json:"id"`
		Colors     uint8      `json:"colors,omitzero"`
		Brightness bool       `json:"brightness,omitzero"`
	}
	PictureSize struct {
		Width  uint16 `json:"width"`
		Height uint16 `json:"height"`
	}

	BatteryNow struct {
		Part     PartName `json:"part"`
		Percent  Percent  `json:"percent"`
		Charging bool     `json:"charging"`
	}
	DPINow struct {
		Part PartName `json:"part"`
		X    uint32   `json:"x"`
		Y    uint32   `json:"y"`
	}

	LightingNow struct {
		Part  PartName `json:"part"`
		Zones []string `json:"zones"`
	}

	LightingWanted struct {
		Part  PartName     `json:"part"`
		Zones []ZoneWanted `json:"zones"`
	}
	ScreenWanted struct {
		Part       PartName `json:"part"`
		Brightness Percent  `json:"brightness"`
	}
	ZoneWanted struct {
		ID         string     `json:"id"`
		Effect     EffectName `json:"effect"`
		Colors     []Color    `json:"colors,omitzero"`
		Brightness *Percent   `json:"brightness,omitzero"`
	}
)

func (LightingPart) offered() {}
func (ButtonsPart) offered()  {}
func (ScreenPart) offered()   {}
func (BatteryPart) offered()  {}
func (DPIPart) offered()      {}
func (SoftwarePart) offered() {}

func (BatteryNow) now()  {}
func (DPINow) now()      {}
func (LightingNow) now() {}

func (LightingWanted) wanted() {}
func (ScreenWanted) wanted()   {}

type partForm struct {
	name PartName
	form reflect.Type
}

type partForms []partForm

func form[T any](name PartName) partForm { return partForm{name, reflect.TypeFor[T]()} }

var (
	partsOffered = partForms{
		form[LightingPart](PartLighting), form[ButtonsPart](PartButtons), form[ScreenPart](PartScreen),
		form[BatteryPart](PartBattery), form[DPIPart](PartDPI), form[SoftwarePart](PartSoftware),
	}
	partsNow    = partForms{form[BatteryNow](PartBattery), form[DPINow](PartDPI), form[LightingNow](PartLighting)}
	partsWanted = partForms{form[LightingWanted](PartLighting), form[ScreenWanted](PartScreen)}

	formsOf = map[reflect.Type]partForms{
		reflect.TypeFor[Part]():       partsOffered,
		reflect.TypeFor[PartNow]():    partsNow,
		reflect.TypeFor[PartWanted](): partsWanted,
	}
)

func (l partForms) names() []PartName {
	var out []PartName
	for _, f := range l {
		out = append(out, f.name)
	}
	return out
}

func (l partForms) find(name PartName) (reflect.Type, error) {
	for _, f := range l {
		if f.name == name {
			return f.form, nil
		}
	}
	return nil, fmt.Errorf("no part is called %.40q here", string(name))
}
