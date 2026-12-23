// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// TestUnplugTextFor: the advice to unplug the KB7 names it by the rule of
// module.DeviceName, byte for byte the tray's notification title before it
// came from here.
func TestUnplugTextFor(t *testing.T) {
	if got := UnplugTextFor(kb7ProductName); got != "Unplug the KB7 and plug it back in." {
		t.Errorf("KB7: %q", got)
	}
	if got := UnplugTextFor(myBoard); got != "Unplug My board and plug it back in." {
		t.Errorf("My board: %q", got)
	}
}

// TestUnplugAdviceInTheState: while the KB7's error is one that unplugging it
// solves, the window's state carries the advice, with the KB7 named as it is
// named now, until the KB7 is in use again; a state without that error ends
// it, so the next such error is advised again. Any other error has none.
func TestUnplugAdviceInTheState(t *testing.T) {
	s, reg, _ := kb7Service(t, writeFolder(t))
	upload := "Could not save to the KB7. Apply: keyboard: the picture upload was interrupted."
	away := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}, Err: upload, ErrUnplug: true}
	failed := supervisor.State{Phase: supervisor.Failed, Run: run.Status{Profile: -1}, Err: upload, ErrUnplug: true}
	inUse := away
	inUse.Run = run.Status{Profile: 0}
	other := away
	other.Err, other.ErrUnplug = "Could not save to the KB7. Apply: profile 2: no free picture slot.", false
	plain := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}}
	advice := func(st supervisor.State) string {
		t.Helper()
		s.SetState(st)
		return s.state(st).Keyboard.Unplug
	}
	steps := []struct {
		name string
		st   supervisor.State
		want string
	}{
		{"the KB7 away", away, "Unplug the KB7 and plug it back in."},
		{"no loop", failed, "Unplug the KB7 and plug it back in."},
		{"another error", other, ""},
		{"the error again", away, "Unplug the KB7 and plug it back in."},
		{"the KB7 in use", inUse, ""},
		{"away after it was in use", away, ""},
		{"no error", plain, ""},
		{"a new error", away, "Unplug the KB7 and plug it back in."},
	}
	for _, c := range steps {
		if got := advice(c.st); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if err := reg.Rename("kb7", "My board"); err != nil {
		t.Fatal(err)
	}
	if got := advice(away); got != "Unplug My board and plug it back in." {
		t.Errorf("renamed: %q", got)
	}
	// In the state call's JSON, and left out without the advice.
	kb := call(t, s, "state", "")["keyboard"].(map[string]any)
	if kb["unplug"] != "Unplug My board and plug it back in." {
		t.Errorf("state call: keyboard %v", kb)
	}
	s.SetState(plain)
	if kb := call(t, s, "state", "")["keyboard"].(map[string]any); kb["unplug"] != nil {
		t.Errorf("without the error: keyboard %v", kb)
	}
}

// TestSavedTexts: the tray's title after a save that worked and the window's
// line for it name the KB7 by the rule of module.DeviceName; the line is the
// title and the note as sentences, and the title alone without a note.
func TestSavedTexts(t *testing.T) {
	cases := []struct{ got, want string }{
		{SavedTitleFor(kb7ProductName), "Saved to the KB7"},
		{SavedTitleFor(myBoard), "Saved to My board"},
		{SavedTextFor(kb7ProductName, "3 pictures sent, 9 unchanged."), "Saved to the KB7. 3 pictures sent, 9 unchanged."},
		{SavedTextFor(myBoard, "3 pictures sent, 9 unchanged."), "Saved to My board. 3 pictures sent, 9 unchanged."},
		{SavedTextFor(kb7ProductName, "1 picture sent, 0 unchanged, 2 notes in the log."), "Saved to the KB7. 1 picture sent, 0 unchanged, 2 notes in the log."},
		{SavedTextFor(kb7ProductName, ""), "Saved to the KB7."},
		{SavedTextFor(myBoard, ""), "Saved to My board."},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// TestSavedLineInTheState: the note of a save to the KB7 that worked stays in
// the window's state after the one state that carried it, until new work on
// the KB7 starts; each such save counts. The notes of work for the defaults,
// of a save asked at rest and of a save with an error are not a save that
// worked, as in the tray.
func TestSavedLineInTheState(t *testing.T) {
	s, reg, _ := kb7Service(t, writeFolder(t))
	note := "3 pictures sent, 9 unchanged."
	none := run.Status{Profile: -1}
	applying := supervisor.State{Phase: supervisor.Applying, Run: none}
	saved := supervisor.State{Phase: supervisor.Running, Run: none, Note: note}
	inUse := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}}
	withErr := saved
	withErr.Err = "Could not save to the KB7. Apply: profile 2: no free picture slot."
	forDefaults := supervisor.State{Phase: supervisor.Running, Run: none, Note: "The KB7 has been restored to its default settings.", Defaults: true}
	atRest := supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, Note: supervisor.RestNote}
	line := func(st supervisor.State) (string, int) {
		t.Helper()
		s.SetState(st)
		kb := s.state(st).Keyboard
		return kb.Saved, kb.SavedCount
	}
	steps := []struct {
		name  string
		st    supervisor.State
		want  string
		count int
	}{
		{"before any save", inUse, "", 0},
		{"saving", applying, "", 0},
		{"saved", saved, "Saved to the KB7. 3 pictures sent, 9 unchanged.", 1},
		{"the next status", inUse, "Saved to the KB7. 3 pictures sent, 9 unchanged.", 1},
		{"new work", applying, "", 1},
		{"a save with an error", withErr, "", 1},
		{"saving again", applying, "", 1},
		{"saved again", saved, "Saved to the KB7. 3 pictures sent, 9 unchanged.", 2},
		{"work for the defaults", applying, "", 2},
		{"the defaults restored", forDefaults, "", 2},
		{"a save at rest", atRest, "", 2},
	}
	for _, c := range steps {
		if got, n := line(c.st); got != c.want || n != c.count {
			t.Errorf("%s: %q, %d; want %q, %d", c.name, got, n, c.want, c.count)
		}
	}
	line(applying)
	line(saved)
	if err := reg.Rename("kb7", "My board"); err != nil {
		t.Fatal(err)
	}
	s.SetState(inUse)
	kb := call(t, s, "state", "")["keyboard"].(map[string]any)
	if kb["saved"] != "Saved to My board. 3 pictures sent, 9 unchanged." || kb["savedCount"] != float64(3) {
		t.Errorf("renamed, state call: keyboard %v", kb)
	}
	s.SetState(applying)
	if kb := call(t, s, "state", "")["keyboard"].(map[string]any); kb["saved"] != nil {
		t.Errorf("new work, state call: keyboard %v", kb)
	}
}
