// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// The lines are those of docs/design/commander-gui.md, as written. A count names the picture or
// profile that is being worked on: one more than those done.
func TestProgressText(t *testing.T) {
	cases := []struct {
		p    apply.Progress
		want string
	}{
		{apply.Progress{Stage: apply.StagePictures, Done: 6, Total: 13}, "Sending pictures to the KB7: 7 of 13"},
		{apply.Progress{Stage: apply.StagePictures, Done: 0, Total: 1}, "Sending pictures to the KB7: 1 of 1"},
		{apply.Progress{Stage: apply.StagePictures, Done: 13, Total: 13}, "Sending pictures to the KB7: 13 of 13"},
		{apply.Progress{Stage: apply.StageButtons, Done: 1, Total: 3}, "Saving buttons: profile 2 of 3"},
		{apply.Progress{Stage: apply.StageStored}, "Saving lighting and names"},
		{apply.Progress{Stage: apply.StageDefaults, Done: 1, Total: 5}, "Restoring default settings: profile 2 of 5"},
		{apply.Progress{Stage: apply.StageDefaults, Done: 0, Total: 5}, "Restoring default settings: profile 1 of 5"},
		{apply.Progress{Stage: apply.StageFinishing}, "Finishing"},
		{apply.Progress{}, ""},
		{apply.Progress{Stage: "something new", Done: 1, Total: 2}, ""},
	}
	for _, c := range cases {
		if got := ProgressText(c.p); got != c.want {
			t.Errorf("ProgressText(%+v) = %q, want %q", c.p, got, c.want)
		}
	}
}

// While Commander works on the keyboard the status is the progress line, for
// the title bar and the tray; without progress it is what it was.
func TestStatusTextWithProgress(t *testing.T) {
	none := run.Status{Profile: -1}
	pictures := apply.Progress{Stage: apply.StagePictures, Done: 6, Total: 13}
	st := supervisor.State{Phase: supervisor.Applying, Run: none, Progress: pictures}
	if got, want := StatusText(st), "Sending pictures to the KB7: 7 of 13"; got != want {
		t.Errorf("StatusText of an Apply with progress = %q, want %q", got, want)
	}
	st = supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true, Progress: apply.Progress{Stage: apply.StageDefaults, Done: 1, Total: 5}}
	if got, want := StatusText(st), "Restoring default settings: profile 2 of 5"; got != want {
		t.Errorf("StatusText of the defaults with progress = %q, want %q", got, want)
	}
	// A stage this Commander has no line for leaves the status as it was.
	st.Progress = apply.Progress{Stage: "something new"}
	if got, want := StatusText(st), "Working on the KB7"; got != want {
		t.Errorf("StatusText with an unknown stage = %q, want %q", got, want)
	}
	// Progress means nothing outside the work.
	st = supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "SC"}, Progress: pictures}
	if got, want := StatusText(st), "SC"; got != want {
		t.Errorf("StatusText while running = %q, want %q", got, want)
	}
}

func TestStateCarriesProgress(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	none := run.Status{Profile: -1}

	// Without progress the field is left out.
	s.SetState(supervisor.State{Phase: supervisor.Applying, Run: none})
	m := call(t, s, "state", "")
	if _, has := m["progress"]; has {
		t.Errorf("state without progress has progress: %v", m["progress"])
	}
	v, err := s.Handle(t.Context(), "state", nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := json.Marshal(v); err != nil || json.Valid(b) && containsKey(b, "progress") {
		t.Errorf("state without progress: %s, %v", b, err)
	}

	s.SetState(supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StagePictures, Done: 6, Total: 13}})
	m = call(t, s, "state", "")
	p, ok := m["progress"].(map[string]any)
	if !ok {
		t.Fatalf("progress: %v", m["progress"])
	}
	if p["stage"] != "pictures" || p["done"] != float64(6) || p["total"] != float64(13) || p["text"] != "Sending pictures to the KB7: 7 of 13" {
		t.Errorf("progress: %v", p)
	}
	if len(p) != 4 {
		t.Errorf("progress has %d fields, want stage, done, total and text: %v", len(p), p)
	}
	if m["status"] != "Sending pictures to the KB7: 7 of 13" || m["phase"] != "applying" {
		t.Errorf("status %v, phase %v", m["status"], m["phase"])
	}

	// A stage without a count has a total of 0: the bar is indeterminate.
	s.SetState(supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true, Progress: apply.Progress{Stage: apply.StageFinishing}})
	p = call(t, s, "state", "")["progress"].(map[string]any)
	if p["stage"] != "finishing" || p["done"] != float64(0) || p["total"] != float64(0) || p["text"] != "Finishing" {
		t.Errorf("progress: %v", p)
	}

	// Progress left on a state that is not Applying is not passed on.
	s.SetState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Progress: apply.Progress{Stage: apply.StageFinishing}})
	if m := call(t, s, "state", ""); m["progress"] != nil {
		t.Errorf("progress while running: %v", m["progress"])
	}
}

// containsKey reports whether the JSON object b has key at its top level.
func containsKey(b []byte, key string) bool {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return false
	}
	_, ok := m[key]
	return ok
}
