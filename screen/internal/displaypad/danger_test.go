// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

var eject = action.Plugin{Plugin: "sc", Action: "eject"}

type ejectPlugin struct {
	mu   sync.Mutex
	done []string
}

func (e *ejectPlugin) Danger(p action.Plugin) (bool, error) { return p == eject, nil }

func (e *ejectPlugin) Action(p action.Plugin, confirmed bool, _ func(error)) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.done = append(e.done, p.Action)
	return nil
}

func (e *ejectPlugin) list() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.done)
}

func TestADangerousKeyOfTheDisplayPad(t *testing.T) {
	const most = 10 * time.Second
	for name, tt := range map[string]struct {
		off  []action.Plugin
		held time.Duration
		want []string
	}{
		"one tap":               {nil, 0, []string{"gear"}},
		"held":                  {nil, most, []string{"eject", "gear"}},
		"one tap, switched off": {[]action.Plugin{eject}, 0, []string{"eject", "gear"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := &ejectPlugin{}
			steps := run.StartSteps(&action.Executor{Sleep: time.Sleep, Plugins: p}, t.Logf)
			defer steps.Stop(time.Second)
			b := tapButton(2, "")
			b.Action, b.ConfirmOff = []action.Step{eject}, tt.off
			gear := tapButton(5, "")
			gear.Action = []action.Step{action.Plugin{Plugin: "sc", Action: "gear"}}
			h := start(t, setupWith(map[string][]layout.Button{"desktop.toml": {b, gear}}), func(h *harness) { h.steps = steps })
			h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
			began := time.Now()
			h.pad.press(2)
			for time.Since(began) < tt.held && len(p.list()) == 0 {
				time.Sleep(5 * time.Millisecond)
			}
			if took := time.Since(began); tt.held > 0 && took < action.DangerHold {
				t.Errorf("it ran after %v", took)
			}
			h.pad.press()
			h.pad.press(5)
			h.pad.press()
			h.until("the harmless key", func() bool { return slices.Contains(p.list(), "gear") })
			if got := p.list(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ran %q, want %q", got, tt.want)
			}
		})
	}
}
