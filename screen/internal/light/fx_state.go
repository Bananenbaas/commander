// SPDX-License-Identifier: GPL-2.0-or-later

package light

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

func init() {
	Register(Spec{
		Name:      "state",
		Help:      "Lights its keys while its status light is on.",
		NeedsKeys: true,
		Settings: []Setting{
			{Name: "name", Kind: KindName, Required: true, Help: "Name of the status light."},
			{Name: "toggle", Kind: KindChord, Help: "Chord that flips the status light; without it only a screen button does."},
			{Name: "hold", Kind: KindDuration, Min: 0.1, Max: 3, Help: "How long the toggle key must be held; the status light flips when it is released. Without it the status light flips as the key goes down."},
			{Name: "start", Kind: KindChoice, Default: "off", Choices: []string{"on", "off"}, Help: "Value when the profile starts."},
			{Name: "color", Kind: KindColor, Required: true, Help: "Color while on."},
			{Name: "blink", Kind: KindNumber, Default: 0.0, Min: 0, Max: 10, Help: "Blinks per second while on; 0 for steady."},
		},
		New: func(v Values) (Effect, error) {
			s := stateEffect{
				def:   StateDef{Name: v["name"].(string), Start: v["start"].(string) == "on"},
				color: v["color"].(color.NRGBA),
				blink: v["blink"].(float64),
			}
			if c, ok := v["toggle"].(action.Chord); ok {
				if err := checkToggle(c); err != nil {
					return nil, fmt.Errorf("toggle: %w", err)
				}
				s.def.Toggle = &c
				if h, ok := v["hold"].(time.Duration); ok {
					s.def.Hold = h
				}
			}
			if _, ok := v["hold"]; ok && s.def.Toggle == nil {
				return nil, fmt.Errorf("hold: needs a toggle to hold")
			}
			return s, nil
		},
	})
}

// checkToggle refuses a chord whose keys before the last are not all
// modifiers: such a chord can never match a key press on the keyboard.
func checkToggle(c action.Chord) error {
	if len(c.Keys) == 0 {
		return fmt.Errorf("the chord has no key")
	}
	for _, k := range c.Keys[:len(c.Keys)-1] {
		if k < action.LCtrl || k > action.RWin {
			names := make([]string, len(c.Keys))
			for i, k := range c.Keys {
				names[i] = action.KeyName(k)
			}
			return fmt.Errorf("%q: the keys before the last must be modifiers", strings.Join(names, "+"))
		}
	}
	return nil
}

type stateEffect struct {
	def   StateDef
	color color.NRGBA
	blink float64
}

// State declares the state for the stack.
func (s stateEffect) State() StateDef { return s.def }

func (s stateEffect) Render(l *Layer, t time.Duration, in *Input) {
	if in == nil || !in.States[s.def.Name] {
		return
	}
	if s.blink > 0 {
		x := t.Seconds() * s.blink
		if x-math.Floor(x) >= 0.5 {
			return
		}
	}
	for i := range l {
		if _, ok := Pos(i); ok {
			l[i] = s.color
		}
	}
}
