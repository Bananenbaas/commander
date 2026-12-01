// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"errors"
	"fmt"
	"testing"
)

// The text of an error counts the profile from 0, as kb7screen does;
// ForPlayer counts it from 1, as the window and the tray do, also when the
// error is wrapped or joined, and keeps the rest of the text.
func TestForPlayerCountsProfilesFromOne(t *testing.T) {
	base := errors.New("x")
	for _, c := range []struct {
		err          error
		text, player string
	}{
		{profileErr(byte(0), base), "profile 0: x", "profile 1: x"},
		{profileErr(4, fmt.Errorf("stored lighting: %w", base)), "profile 4: stored lighting: x", "profile 5: stored lighting: x"},
		{fmt.Errorf("outer: %w", profileErr(byte(2), base)), "outer: profile 2: x", "outer: profile 3: x"},
		{errors.Join(profileErr(byte(1), base), errors.New("saving the ledger: y")), "profile 1: x\nsaving the ledger: y", "profile 2: x\nsaving the ledger: y"},
		{errors.New("profile 0: not apply's"), "profile 0: not apply's", "profile 0: not apply's"},
	} {
		if got := c.err.Error(); got != c.text {
			t.Errorf("Error() = %q, want %q", got, c.text)
		}
		if got := ForPlayer(c.err); got != c.player {
			t.Errorf("ForPlayer = %q, want %q", got, c.player)
		}
	}
	if !errors.Is(profileErr(byte(3), base), base) {
		t.Error("a profile error does not wrap its cause")
	}
	if got := ForPlayer(nil); got != "" {
		t.Errorf("ForPlayer(nil) = %q", got)
	}
}

// A failed switch names the profile: from 0 in the error, from 1 for the
// player.
func TestSwitchErrorNamesTheProfile(t *testing.T) {
	f := newFake(t)
	if err := f.EnableNotifications(); err != nil {
		t.Fatal(err)
	}
	f.switchErr = func(byte) error { return errors.New("no answer") }
	err := newSession(f, noProfile).switchTo(2)
	if err == nil {
		t.Fatal("the switch did not fail")
	}
	if got, want := err.Error(), "profile 2: no answer"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if got, want := ForPlayer(err), "profile 3: no answer"; got != want {
		t.Errorf("ForPlayer = %q, want %q", got, want)
	}
}
