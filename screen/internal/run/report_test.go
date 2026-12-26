// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

var errGone = errors.New("gone")

type brokenPC struct{ err error }

func (b *brokenPC) Down(action.Key) error      { return b.err }
func (b *brokenPC) Up(action.Key) error        { return b.err }
func (b *brokenPC) Run(string, []string) error { return b.err }
func (b *brokenPC) Open(string) error          { return b.err }

func (b *brokenPC) Danger(p action.Plugin) (bool, error) { return p == eject, nil }

func (b *brokenPC) Action(_ action.Plugin, _ bool, report func(error)) error {
	if b.err == nil {
		report(errPluginOff)
	}
	return b.err
}

func TestEveryPressReportsHowItWent(t *testing.T) {
	chord := action.Chord{Keys: []action.Key{action.A}}
	gear := action.Plugin{Plugin: "sc", Action: "gear"}
	tap := func(steps ...action.Step) func(*Steps, action.Press) {
		return func(s *Steps, p action.Press) { s.Tap(steps, p, "a tap") }
	}
	for name, tt := range map[string]struct {
		do   func(*Steps, action.Press)
		err  error
		want []error
	}{
		"a program":              {tap(action.Run{Program: "x"}), errGone, []error{errGone}},
		"a website":              {tap(action.Open{Target: "x"}), errGone, []error{errGone}},
		"keys":                   {tap(chord), errGone, []error{errGone}},
		"a plugin that is off":   {tap(gear), errGone, []error{errGone}},
		"it works":               {tap(action.Run{Program: "x"}), nil, []error{nil}},
		"a plugin that fails it": {tap(gear), nil, []error{errPluginOff, nil}},
		"not held":               {tap(eject), nil, []error{action.ErrNotHeld}},
		"keys go down":           {func(s *Steps, p action.Press) { s.HoldDown(chord, p, "x") }, errGone, []error{errGone}},
		"keys come up":           {func(s *Steps, p action.Press) { s.HoldUp(chord, p, "x") }, errGone, []error{errGone}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				pc := &brokenPC{tt.err}
				s := StartSteps(&action.Executor{In: pc, L: pc, Sleep: time.Sleep, Plugins: pc}, nil)
				got := make(chan error, 8)
				tt.do(s, action.Press{Report: func(err error) { got <- err }})
				time.Sleep(time.Second)
				if !s.Stop(time.Minute) {
					t.Fatal("the runner did not stop")
				}
				close(got)
				var all []error
				for err := range got {
					all = append(all, err)
				}
				if len(all) != len(tt.want) {
					t.Fatalf("reported %v, want %v", all, tt.want)
				}
				for i, err := range all {
					if !errors.Is(err, tt.want[i]) {
						t.Errorf("reported %v, want %v", all, tt.want)
					}
				}
			})
		})
	}
}
