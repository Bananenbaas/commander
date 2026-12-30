// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"
)

var (
	eject    = Plugin{"sc", "eject"}
	destruct = Plugin{"sc", "destruct"}
	gear     = Plugin{"sc", "gear"}
	errOff   = errors.New("the plugin is off")
)

type fakePlugins struct {
	dangerous []Plugin
	down      error
	log       *recorder
	confirmed []bool
}

func (f *fakePlugins) Danger(p Plugin) (bool, error) {
	return slices.Contains(f.dangerous, p), f.down
}

func (f *fakePlugins) Action(p Plugin, confirmed bool, _ func(error)) error {
	if f.down != nil {
		return f.down
	}
	f.log.log = append(f.log.log, "action "+p.Action)
	f.confirmed = append(f.confirmed, confirmed)
	return nil
}

func dangerExec() (*Executor, *recorder, *fakePlugins) {
	r := &recorder{}
	f := &fakePlugins{dangerous: []Plugin{eject, destruct}, log: r}
	return &Executor{Keys: NewKeys(r), L: r, Sleep: func(context.Context, time.Duration) {}, Plugins: f}, r, f
}

func TestHowLongAButtonIsHeld(t *testing.T) {
	e, _, _ := dangerExec()
	run := Run{Program: "x"}
	for name, tt := range map[string]struct {
		steps []Step
		press Press
		want  time.Duration
	}{
		"harmless":                        {[]Step{run, gear}, Press{}, 0},
		"harmless with a hold":            {[]Step{gear}, Press{Confirm: 200 * time.Millisecond}, 200 * time.Millisecond},
		"dangerous":                       {[]Step{eject}, Press{}, 1500 * time.Millisecond},
		"dangerous between other steps":   {[]Step{run, eject, run}, Press{}, 1500 * time.Millisecond},
		"dangerous, too short a hold":     {[]Step{eject}, Press{Confirm: 200 * time.Millisecond}, time.Second},
		"dangerous, a longer hold":        {[]Step{eject}, Press{Confirm: 4 * time.Second}, 4 * time.Second},
		"switched off":                    {[]Step{eject}, Press{Off: []Plugin{eject}}, 0},
		"switched off for another":        {[]Step{eject}, Press{Off: []Plugin{destruct}}, 1500 * time.Millisecond},
		"one of two switched off":         {[]Step{eject, destruct}, Press{Off: []Plugin{eject}}, 1500 * time.Millisecond},
		"both switched off":               {[]Step{eject, destruct}, Press{Off: []Plugin{destruct, eject}}, 0},
		"switched off and a hold":         {[]Step{eject}, Press{Off: []Plugin{eject}, Confirm: 300 * time.Millisecond}, time.Second},
		"named as off, not known, a hold": {[]Step{gear}, Press{Off: []Plugin{gear}, Confirm: 300 * time.Millisecond}, time.Second},
	} {
		if got := e.HoldFor(tt.steps, tt.press); got != tt.want {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
	if got := (&Executor{}).HoldFor([]Step{eject}, Press{}); got != 0 {
		t.Errorf("without plugins: %v", got)
	}
}

func TestADangerousButtonRunsOnlyWhenHeld(t *testing.T) {
	all := []Step{Run{Program: "before"}, eject, Run{Program: "after"}}
	ran := []string{"run before []", "action eject", "run after []"}
	for name, tt := range map[string]struct {
		press Press
		down  error
		want  error
	}{
		"held long enough":               {Press{Held: 1500 * time.Millisecond}, nil, nil},
		"a press that tells nothing":     {Press{}, nil, ErrNotHeld},
		"let go too soon":                {Press{Held: 1499 * time.Millisecond}, nil, ErrNotHeld},
		"its own time":                   {Press{Confirm: 2 * time.Second, Held: 2 * time.Second}, nil, nil},
		"too short for its own time":     {Press{Confirm: 2 * time.Second, Held: 1900 * time.Millisecond}, nil, ErrNotHeld},
		"a file that asks too little":    {Press{Confirm: 200 * time.Millisecond, Held: 300 * time.Millisecond}, nil, ErrNotHeld},
		"switched off":                   {Press{Off: []Plugin{eject}}, nil, nil},
		"switched off for another":       {Press{Off: []Plugin{destruct}}, nil, ErrNotHeld},
		"switched off, a hold set too":   {Press{Off: []Plugin{eject}, Confirm: time.Second}, nil, ErrNotHeld},
		"waited for other steps":         {Press{Held: 2 * time.Second, Waited: 1100 * time.Millisecond}, nil, ErrLate},
		"switched off, waited":           {Press{Off: []Plugin{eject}, Waited: 1100 * time.Millisecond}, nil, ErrLate},
		"the plugin is off":              {Press{Held: 2 * time.Second}, errOff, errOff},
		"switched off, plugin off":       {Press{Off: []Plugin{eject}}, errOff, errOff},
		"waited no longer than a second": {Press{Held: 2 * time.Second, Waited: time.Second}, nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			e, r, f := dangerExec()
			f.down = tt.down
			err := e.Tap(context.Background(), all, tt.press)
			if !errors.Is(err, tt.want) || (tt.want == nil) != (err == nil) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if tt.want == nil {
				check(t, r, ran...)
				if !reflect.DeepEqual(f.confirmed, []bool{true}) {
					t.Errorf("confirmed %v", f.confirmed)
				}
			} else {
				check(t, r)
			}
		})
	}
}

func TestAHarmlessButtonRunsAsToday(t *testing.T) {
	steps := []Step{Run{Program: "before"}, gear, Run{Program: "after"}}
	e, r, f := dangerExec()
	if err := e.Tap(context.Background(), steps, Press{Waited: time.Minute}); err != nil {
		t.Fatal(err)
	}
	check(t, r, "run before []", "action gear", "run after []")
	if !reflect.DeepEqual(f.confirmed, []bool{false}) {
		t.Errorf("confirmed %v", f.confirmed)
	}
	e, r, f = dangerExec()
	f.down = errOff
	if err := e.Tap(context.Background(), steps, Press{}); !errors.Is(err, errOff) {
		t.Fatalf("with the plugin off: %v", err)
	}
	check(t, r, "run before []")
}

func TestAnActionKnownOnlyByItsButton(t *testing.T) {
	e, r, f := dangerExec()
	f.down = errOff
	steps := []Step{Run{Program: "before"}, gear}
	if err := e.Tap(context.Background(), steps, Press{Off: []Plugin{gear}}); !errors.Is(err, errOff) {
		t.Fatalf("err = %v", err)
	}
	check(t, r)
}
