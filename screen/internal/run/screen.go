// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// What failed of the screen timeout at a connect: Status.ScreenFailed.
const (
	ScreenReadFailed  = "read"
	ScreenWriteFailed = "write"
)

// screenKeyboard is what the keyboard needs for the screen timeout; the
// keyboard package's *KB provides it.
type screenKeyboard interface {
	ReadScreen() (*proto.Table0d, error)
	WriteScreen(t *proto.Table0d) error
}

// screen is what the loop knows of the KB7's screen timeout, used by Run's
// goroutine only. It is cleared when the keyboard is closed.
type screen struct {
	due     bool   // the keyboard is ready on a profile and the report was not read since it was opened
	minutes int    // what the KB7 has, as read or written since it was opened; 0 when not known
	failed  string // ScreenReadFailed, ScreenWriteFailed or ""
}

// minutes is a count of minutes for the log: "1 minute", "30 minutes".
func minutes(m int) string {
	if m == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", m)
}

// screenStep reads the KB7's screen timeout (report 0x0d) once after the
// keyboard is ready on a profile, and writes the configured one right after
// that read when it differs: the read is the table read the keyboard needs
// between one of its own events and a write (see "No table write directly
// after a keyboard event" in docs/PROTOCOL.md), so nothing is written
// without it. It is called between two lighting sets, not while a lock key
// is held and not while Swarm II has the keyboard.
//
// Each outcome is logged once per connect. A read or write that fails is
// not tried again until the next connect; a keyboard that is gone is
// closed, as after any other such error.
func (l *loop) screenStep(ctx context.Context) {
	sc := &l.scr
	if !sc.due || l.kb == nil || l.paused || l.locked() {
		return
	}
	sc.due = false
	sk, ok := l.kb.(screenKeyboard)
	if !ok {
		return
	}
	t, err := sk.ReadScreen()
	if err != nil {
		l.screenFailed(ctx, ScreenReadFailed, "reading the KB7's screen settings", err)
		return
	}
	had := t.Minutes()
	sc.minutes = had
	want := l.cfg.KB7.ScreenOffAfter
	if want == 0 || want == had {
		l.logf("the KB7's screen turns off after %s", minutes(had))
		l.report(l.last)
		return
	}
	nt, err := t.WithMinutes(want)
	if err == nil {
		err = sk.WriteScreen(nt)
	}
	if err != nil {
		// Whether a write that failed was taken is not known.
		sc.minutes = 0
		l.screenFailed(ctx, ScreenWriteFailed, fmt.Sprintf("setting the KB7's screen to turn off after %s", minutes(want)), err)
		return
	}
	sc.minutes = want
	l.logf("the KB7's screen turned off after %s; now after %s", minutes(had), minutes(want))
	l.report(l.last)
}

// screenFailed handles a read or write of the screen timeout that failed:
// what is ScreenReadFailed or ScreenWriteFailed, doing what was being done.
func (l *loop) screenFailed(ctx context.Context, what, doing string, err error) {
	if errors.Is(err, device.ErrDisconnected) || errors.Is(err, device.ErrClosed) {
		l.logf("%s: %v; opening the keyboard again", doing, err)
		l.drop(ctx)
		return
	}
	l.scr.failed = what
	if device.NoAnswer(err) {
		l.logf("%s: the KB7 did not answer (%v); tried again when it is connected again", doing, err)
	} else {
		l.logf("%s: %v; tried again when the KB7 is connected again", doing, err)
	}
	l.report(l.last)
}
