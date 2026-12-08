// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// reloading is the state while the keyboard is away because of a reload:
// the loop looks for it again.
var reloading = supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}, Reloading: true}

// While the keyboard is away because of a reload, the status says that
// Commander works on it, not that it is not connected.
func TestStatusTextWhileReloading(t *testing.T) {
	if got, want := StatusText(reloading), "Working on the KB7"; got != want {
		t.Errorf("StatusText while reloading = %q, want %q", got, want)
	}
	st := reloading
	st.Run = run.Status{Profile: -1}
	if got, want := StatusText(st), "Working on the KB7"; got != want {
		t.Errorf("StatusText of the reload's first state = %q, want %q", got, want)
	}
	st.Reloading = false
	if got, want := StatusText(st), "Starting"; got != want {
		t.Errorf("StatusText without a reload = %q, want %q", got, want)
	}
}

func TestStateSaysTheKB7IsReloading(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	s.SetState(reloading)
	m := call(t, s, "state", "")
	if m["reloading"] != true || m["phase"] != "running" || m["status"] != "Working on the KB7" {
		t.Errorf("state while reloading: reloading %v, phase %v, status %v", m["reloading"], m["phase"], m["status"])
	}
	if _, ok := m["progress"]; ok {
		t.Errorf("state while reloading has a progress: %v", m["progress"])
	}
	// Left out otherwise, so every other state is as it was.
	s.SetState(running)
	if m := call(t, s, "state", ""); m["reloading"] != nil {
		t.Errorf("state without a reload: reloading %v, want it left out", m["reloading"])
	}
}

// Nothing of a reload shows while the KB7 is not listed, and only while
// the loop runs.
func TestStateReloadingOnlyWhereItBelongs(t *testing.T) {
	s := newService(t, (&fake{}).deps(t.TempDir()))
	if got := s.state(reloading); got.Reloading {
		t.Errorf("reloading of a KB7 that is not listed")
	}
	s = newService(t, (&fake{}).deps(writeFolder(t)))
	st := reloading
	st.Phase = supervisor.Failed
	if got := s.state(st); got.Reloading {
		t.Errorf("reloading while Failed")
	}
}
