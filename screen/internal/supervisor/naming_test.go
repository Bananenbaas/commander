// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/access"
	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

// myBoard is a KB7 the user named My board.
var myBoard = module.DeviceName{Name: "My board", Given: true}

// TestTextsNameTheKB7: every text for the user that names the KB7 names it
// by the rule of module.DeviceName. With the product's name each is the
// text as it always was; with a name the user gave, it stands bare.
func TestTextsNameTheKB7(t *testing.T) {
	dir := t.TempDir() // no defaults.toml: the defaults are those Commander found
	cases := []struct {
		what          string
		of            func(module.DeviceName) string
		product, mine string
	}{
		{"the note at rest", RestNoteFor,
			RestNote,
			"Commander is not using My board. Nothing goes to it until you restore your Commander settings."},
		{"the note after a factory reset", FactoryResetNoteFor,
			FactoryResetNote,
			"My board is on factory settings."},
		{"an unreadable rest marker", func(n module.DeviceName) string { return restErrFor(n, "x") },
			"Commander can't tell whether it may use the KB7: x; it does not use the KB7",
			"Commander can't tell whether it may use My board: x; it does not use My board"},
		{"nothing written", func(n module.DeviceName) string { return defaultsSummary(apply.Report{}, n) },
			"Commander never changed the KB7, so its current settings are saved as its default settings.",
			"Commander never changed My board, so its current settings are saved as its default settings."},
		{"defaults restored", func(n module.DeviceName) string {
			return defaultsSummary(apply.Report{Written: []byte{0}, Notes: []string{"a"}}, n)
		},
			"The KB7 has been restored to its default settings. 1 note is in the log.",
			"My board has been restored to its default settings. 1 note is in the log."},
		{"defaults saved", func(n module.DeviceName) string { return savedLine(dir, n) },
			access.DefaultsSavedFound,
			"Default settings saved (My board as Commander found it)"},
	}
	for _, c := range cases {
		if got := c.of(productName); got != c.product {
			t.Errorf("%s: %q, want %q", c.what, got, c.product)
		}
		if got := c.of(myBoard); got != c.mine {
			t.Errorf("%s, renamed: %q, want %q", c.what, got, c.mine)
		}
	}
	if RestNote != "Commander is not using the KB7. Nothing goes to it until you restore your Commander settings." ||
		FactoryResetNote != "The KB7 is on factory settings." ||
		access.DefaultsSavedFound != "Default settings saved (the KB7 as Commander found it)" {
		t.Error("a text with the product's name changed")
	}
}

// namer is an Options.Naming whose name the test changes, as a rename in
// Settings does.
type namer struct {
	mu sync.Mutex
	n  module.DeviceName
}

func (m *namer) name() module.DeviceName {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.n
}

func (m *namer) rename(n module.DeviceName) {
	m.mu.Lock()
	m.n = n
	m.mu.Unlock()
}

// TestNamingWithoutAName: without Options.Naming, and while it gives no
// name, the texts name the KB7 by its product's name.
func TestNamingWithoutAName(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	defer s.Close()
	if got := s.name(); got != productName {
		t.Fatalf("no Naming: %+v", got)
	}
	m := &namer{}
	s.naming = m.name
	if got := s.name(); got != productName {
		t.Fatalf("an empty name: %+v", got)
	}
	m.rename(myBoard)
	if got := s.name(); got != myBoard {
		t.Fatalf("named: %+v", got)
	}
	s.restWhy = "x"
	if got := s.restErr(); got != "Commander can't tell whether it may use My board: x; it does not use My board" {
		t.Fatalf("restErr = %q", got)
	}
}

// TestRenameShowsInTheNextError: a save that failed says so with the KB7
// named as it is named when the save ended; after a rename the next one
// takes the new name, from the same supervisor.
func TestRenameShowsInTheNextError(t *testing.T) {
	f := newFake()
	f.applyErr = errors.New("x")
	m := &namer{}
	o := f.options()
	o.Naming = m.name
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	eventually(t, "the failed save", func() bool { return f.last().Phase == Running && f.last().Err != "" })
	if got, want := f.last().Err, "Could not save to the KB7. X."; got != want {
		t.Fatalf("Err = %q, want %q", got, want)
	}
	m.rename(myBoard)
	s.Apply()
	eventually(t, "the second failed save", func() bool { return f.nStarts() == 3 && f.last().Phase == Running })
	if got, want := f.last().Err, "Could not save to My board. X."; got != want {
		t.Fatalf("after the rename: Err = %q, want %q", got, want)
	}
	// The factory reset that was sent and not answered names it too.
	f.set(func() { f.defaultsErr = errors.New("timeout") })
	s.FactoryReset()
	eventually(t, "the failed factory reset", func() bool {
		return f.last().Defaults && f.last().Err != "" && f.last().Phase != Applying
	})
	if got, want := f.last().Err, "The factory reset was sent, but My board isn't responding."; got != want {
		t.Fatalf("factory reset: Err = %q, want %q", got, want)
	}
}

// TestDeviceReasonNamesTheKB7: a save and work for the defaults that fail
// because the KB7 is not connected, or does not answer, say so in plain
// words with the KB7 named as the user named it; a save that failed so is
// in the reason of the work dialog too, without "Profile 2:".
func TestDeviceReasonNamesTheKB7(t *testing.T) {
	f := newFake()
	f.applyErr = fmt.Errorf("profile 2: %w", device.ErrTimeout)
	m := &namer{n: myBoard}
	o := f.options()
	o.Naming = m.name
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	eventually(t, "the failed save", func() bool { return f.last().Phase == Running && f.last().Err != "" })
	if st := f.last(); st.Err != "Could not save to My board. My board isn't responding." || st.SaveErr != "My board isn't responding." || !st.NoAnswer {
		t.Fatalf("state %+v, want My board not responding", st)
	}
	f.set(func() { f.defaultsErr = fmt.Errorf("open: %w", device.ErrNotFound) })
	s.RestoreDefaults()
	eventually(t, "the failed restore", func() bool {
		return f.last().Defaults && f.last().Err != "" && f.last().Phase != Applying
	})
	if got, want := f.last().Err, "Could not restore the default settings. My board isn't connected."; got != want {
		t.Fatalf("restore: Err = %q, want %q", got, want)
	}
}

// TestRenameShowsInTheNoteAtRest: an Apply asked at rest has the note with
// the KB7 named as it is named now.
func TestRenameShowsInTheNoteAtRest(t *testing.T) {
	f := newFake()
	m := &namer{n: myBoard}
	o := f.options()
	o.Naming = m.name
	dir := t.TempDir()
	if err := defaults.SetRest(dir, defaults.RestDefaults); err != nil {
		t.Fatal(err)
	}
	s, err := New(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "Resting", f.resting)
	s.Apply()
	want := "Commander is not using My board. Nothing goes to it until you restore your Commander settings."
	eventually(t, "the note", func() bool { return f.last().Note == want })
}
