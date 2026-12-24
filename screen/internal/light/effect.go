// SPDX-License-Identifier: GPL-2.0-or-later

package light

import (
	"fmt"
	"image/color"
	"sort"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

type Layer [NumLEDs]color.NRGBA

type Press struct {
	LED int
	At  time.Duration
	N   int
}

type Input struct {
	Presses []Press
	States  map[string]bool
}

type Effect interface {
	Render(l *Layer, t time.Duration, in *Input)
}

type StateDef struct {
	Name   string
	Toggle *action.Chord
	Start  bool
	Hold   time.Duration
}

type Spec struct {
	Name      string
	Help      string
	Settings  []Setting
	NeedsKeys bool
	New       func(v Values) (Effect, error)
}

var registry = map[string]Spec{}

var reserved = map[string]bool{"effect": true, "keys": true, "enabled": true}

func Register(s Spec) {
	if s.Name == "" || s.Name != strings.ToLower(s.Name) {
		panic(fmt.Sprintf("light: effect name %q must be non-empty lower case", s.Name))
	}
	if _, dup := registry[s.Name]; dup {
		panic(fmt.Sprintf("light: effect %q registered twice", s.Name))
	}
	if s.New == nil {
		panic(fmt.Sprintf("light: effect %q has no New", s.Name))
	}
	seen := map[string]bool{}
	for _, st := range s.Settings {
		switch {
		case st.Name == "" || reserved[st.Name]:
			panic(fmt.Sprintf("light: effect %q: setting name %q is not allowed", s.Name, st.Name))
		case seen[st.Name]:
			panic(fmt.Sprintf("light: effect %q: setting %q declared twice", s.Name, st.Name))
		case st.Kind < KindColor || st.Kind > KindName:
			panic(fmt.Sprintf("light: effect %q: setting %q has no valid kind", s.Name, st.Name))
		case st.Kind == KindChoice && len(st.Choices) == 0:
			panic(fmt.Sprintf("light: effect %q: choice %q has no choices", s.Name, st.Name))
		case st.Required && st.Default != nil:
			panic(fmt.Sprintf("light: effect %q: setting %q is required and has a default", s.Name, st.Name))
		case (st.Kind == KindNumber || st.Kind == KindDuration) && st.Max < st.Min:
			panic(fmt.Sprintf("light: effect %q: setting %q has maximum %v below minimum %v",
				s.Name, st.Name, st.Max, st.Min))
		}
		seen[st.Name] = true
		if st.Default != nil {
			if _, err := st.parse(st.Default); err != nil {
				panic(fmt.Sprintf("light: effect %q: default of %s", s.Name, err))
			}
		}
	}
	registry[s.Name] = s
}

func Specs() []Spec {
	out := make([]Spec, 0, len(registry))
	for _, s := range registry {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
