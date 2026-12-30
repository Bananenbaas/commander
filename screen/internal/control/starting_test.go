// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func TestTheKB7StartsUntilItsLoopSaysSomething(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	for _, c := range []struct {
		name      string
		st        supervisor.State
		phase     string
		connected bool
	}{
		{"a loop that said nothing yet", supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1}}, "starting", false},
		{"one that starts again after a save", supervisor.State{Phase: supervisor.Running, Reloading: true, Run: run.Status{Profile: -1}}, "running", false},
		{"away", supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}}, "running", false},
		{"in use", running, "running", true},
	} {
		got := s.state(c.st)
		if got.Phase != c.phase || got.Keyboard.Connected != c.connected || entryOf(t, got, "kb7").Connected != c.connected {
			t.Errorf("%s: phase %q, keyboard %+v, entry %+v", c.name, got.Phase, got.Keyboard, entryOf(t, got, "kb7"))
		}
	}
}
