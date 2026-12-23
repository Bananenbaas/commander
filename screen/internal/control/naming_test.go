// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// myBoard is a KB7 the user named My board.
var myBoard = module.DeviceName{Name: "My board", Given: true}

// TestStatusTextNamesTheKB7: every status that names the KB7 names it by the
// rule of module.DeviceName. With the product's name each text is the one
// StatusText gives; with a name the user gave, the label takes the name and
// the sentence drops "the".
func TestStatusTextNamesTheKB7(t *testing.T) {
	none := run.Status{Profile: -1}
	cases := []struct {
		st            supervisor.State
		product, mine string
	}{
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}},
			"KB7 not connected", "My board not connected"},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: run.WaitReplug}},
			"KB7 not responding", "My board not responding"},
		{supervisor.State{Phase: supervisor.Running, Run: none, Reloading: true},
			"Working on the KB7", "Working on My board"},
		{supervisor.State{Phase: supervisor.Applying, Run: none},
			"Saving to the KB7", "Saving to My board"},
		{supervisor.State{Phase: supervisor.Applying, Run: none, Defaults: true},
			"Working on the KB7", "Working on My board"},
		{supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StagePictures, Done: 6, Total: 13}},
			"Sending pictures to the KB7: 7 of 13", "Sending pictures to My board: 7 of 13"},
		{supervisor.State{Phase: supervisor.Failed, Run: none},
			"KB7 error", "My board error"},
		{supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, RestKind: defaults.RestDefaults},
			"KB7 on default settings", "My board on default settings"},
		{supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, RestKind: defaults.RestAsIs},
			"KB7 not in use by Commander", "My board not in use by Commander"},
		{supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, RestKind: defaults.RestFactory},
			"KB7 on factory settings", "My board on factory settings"},
		// Texts without the KB7 stay as they are.
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "Swarm II"}},
			"Waiting for Swarm II to close", "Waiting for Swarm II to close"},
		{supervisor.State{Phase: supervisor.Applying, Run: none, Progress: apply.Progress{Stage: apply.StageButtons, Done: 1, Total: 5}},
			"Saving buttons: profile 2 of 5", "Saving buttons: profile 2 of 5"},
	}
	for _, c := range cases {
		if got := StatusText(c.st); got != c.product {
			t.Errorf("StatusText(%+v) = %q, want %q", c.st, got, c.product)
		}
		if got := StatusTextFor(c.st, kb7ProductName); got != c.product {
			t.Errorf("StatusTextFor(%+v, KB7) = %q, want %q", c.st, got, c.product)
		}
		if got := StatusTextFor(c.st, myBoard); got != c.mine {
			t.Errorf("StatusTextFor(%+v, My board) = %q, want %q", c.st, got, c.mine)
		}
	}
	p := apply.Progress{Stage: apply.StagePictures, Done: 0, Total: 3}
	if got := ProgressText(p); got != "Sending pictures to the KB7: 1 of 3" {
		t.Errorf("ProgressText = %q", got)
	}
	if got := ProgressTextFor(p, myBoard); got != "Sending pictures to My board: 1 of 3" {
		t.Errorf("ProgressTextFor(My board) = %q", got)
	}
}

// TestKB7RefusalsNameTheKB7: the refusals that name the KB7 name it by the
// rule: "the KB7" in a sentence, a given name bare, also at the start.
func TestKB7RefusalsNameTheKB7(t *testing.T) {
	cases := []struct{ got, want string }{
		{kb7BusyText(kb7ProductName), "Could not switch off the KB7. Commander is saving to it. Nothing has been changed."},
		{kb7BusyText(myBoard), "Could not switch off My board. Commander is saving to it. Nothing has been changed."},
		{switchFailedText(false, kb7ProductName, errors.New("unknown")), "Could not switch off the KB7. The reason is in the log."},
		{switchFailedText(true, myBoard, errors.New("unknown")), "Could not switch on My board. The reason is in the log."},
		{switchFailedText(false, kb7ProductName, &appdata.SettingsError{Err: errors.New("full")}), "Could not switch off the KB7. Commander can't save its settings."},
		{switchFailedText(false, myBoard, &appdata.SettingsError{Err: errors.New("full")}), "Could not switch off My board. Commander can't save its settings."},
		{switchFailedText(true, kb7ProductName, &appdata.SettingsError{Read: true, Err: errors.New("bad")}), "Could not switch on the KB7. Commander can't read its settings."},
		{switchFailedText(true, myBoard, &appdata.SettingsError{Read: true, Err: errors.New("bad")}), "Could not switch on My board. Commander can't read its settings."},
		{replugText(kb7ProductName), "KB7 not responding"},
		{replugText(myBoard), "My board not responding"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// TestStoreRefusalsNameTheKB7: the two refusals of package store that name
// the KB7 reach the window with the KB7 named as it is named now; their own
// text is the product's, and any other error stays as it is.
func TestStoreRefusalsNameTheKB7(t *testing.T) {
	s, reg, _ := kb7Service(t, writeFolder(t))
	pictures := &store.PicturesError{Max: 15, Want: 16}
	other := errors.New("profiles/sc.toml: something else")
	product := map[error]string{
		store.ErrProfilesFull: "The KB7 has five profiles and all five are in use.",
		pictures:              "The KB7 holds 15 different pictures; this would be 16.",
		other:                 "profiles/sc.toml: something else",
	}
	for err, want := range product {
		if err.Error() != want {
			t.Errorf("the store's own text is %q, want %q", err.Error(), want)
		}
		if got := s.storeErrorText(err); got != want {
			t.Errorf("storeErrorText(%v) = %q, want %q", err, got, want)
		}
	}
	if err := reg.Rename("kb7", "My board"); err != nil {
		t.Fatal(err)
	}
	given := map[error]string{
		store.ErrProfilesFull: "My board has five profiles and all five are in use.",
		pictures:              "My board holds 15 different pictures; this would be 16.",
		other:                 "profiles/sc.toml: something else",
	}
	for err, want := range given {
		if got := s.storeErrorText(err); got != want {
			t.Errorf("renamed: storeErrorText(%v) = %q, want %q", err, got, want)
		}
	}
}

// TestRenameShowsInTheNextStatus: a rename shows in the very next state the
// window gets, without a new Service: the status line, the progress line and
// the refusal of a call while the KB7 is not listed.
func TestRenameShowsInTheNextStatus(t *testing.T) {
	s, reg, _ := kb7Service(t, writeFolder(t))
	failed := supervisor.State{Phase: supervisor.Failed, Run: run.Status{Profile: -1}}
	sending := supervisor.State{Phase: supervisor.Applying, Run: run.Status{Profile: -1},
		Progress: apply.Progress{Stage: apply.StagePictures, Done: 1, Total: 4}}
	status := func(st supervisor.State) (string, string) {
		out := s.state(st)
		text := ""
		if out.Progress != nil {
			text = out.Progress.Text
		}
		return out.Status, text
	}
	if got, _ := status(failed); got != "KB7 error" {
		t.Fatalf("before: %q", got)
	}
	if got, line := status(sending); got != "Sending pictures to the KB7: 2 of 4" || line != got {
		t.Fatalf("before: %q, %q", got, line)
	}
	if err := reg.Rename("kb7", "My board"); err != nil {
		t.Fatal(err)
	}
	if got, _ := status(failed); got != "My board error" {
		t.Fatalf("after the rename: %q", got)
	}
	if got, line := status(sending); got != "Sending pictures to My board: 2 of 4" || line != got {
		t.Fatalf("after the rename: %q, %q", got, line)
	}
	// Back to the product's name, back to the product's texts.
	if err := reg.Rename("kb7", ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := status(failed); got != "KB7 error" {
		t.Fatalf("named back: %q", got)
	}
}

// TestUnavailableCallNamesTheKB7: a call on the KB7 while it is not listed
// is refused with the KB7 named as it is named now.
func TestUnavailableCallNamesTheKB7(t *testing.T) {
	s, reg, _ := kb7Service(t, writeFolder(t), "kb7")
	refusal := func() string {
		_, err := s.kb7Call("deviceProfile", func() (any, error) { return nil, nil })
		if err == nil {
			t.Fatal("a call on a KB7 that is switched off was carried out")
		}
		return err.Error()
	}
	if got, want := refusal(), fmt.Sprintf("deviceProfile: %s is not available", "the KB7"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if err := reg.Rename("kb7", "My board"); err != nil {
		t.Fatal(err)
	}
	if got, want := refusal(), "deviceProfile: My board is not available"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
