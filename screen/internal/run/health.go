// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"context"
	"errors"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	// healthEvery is the time between two reads that check whether the
	// keyboard still answers commands.
	healthEvery = time.Minute
	// healthRetry is how long after a read that timed out the next one comes.
	// The keyboard was seen not answering for about 5 s and then going on;
	// only a second timeout counts as a keyboard that stopped answering.
	healthRetry = 10 * time.Second
)

// stoppedReason is what the trace is written to the log for.
const stoppedReason = "the keyboard stopped answering commands"

// health follows whether the open keyboard still answers commands. It stands
// apart from the count of failed connects and switches (loop.failures): any
// input read ends that count, and a keyboard that stopped answering commands
// still sends its touches.
type health struct {
	at     time.Time // when the next read is due
	okAt   time.Time // when the last read that answered began, or the keyboard was opened
	reads  int       // reads that answered since the keyboard was opened
	missAt time.Time // when the read that timed out began, while the second one is awaited; zero otherwise
	silent bool      // two reads in a row timed out and none has answered since
	other  string    // another read error, as last logged
}

// startHealth begins the checks of a keyboard that was just opened: the first
// read comes healthEvery from now.
func (l *loop) startHealth() {
	now := l.now()
	l.health = health{at: now.Add(healthEvery), okAt: now}
}

// healthStep reads the active profile's button table when a read is due, to
// see whether the keyboard still answers commands; without it that shows only
// at the next switch or mixer write, which can be hours later. It is called
// between two lighting sets and waits while a lock key is held (see
// lockWait).
//
// A read that answers is not logged. A read that times out is followed by one
// more after healthRetry; when that times out too, it is logged with the
// trace and the status asks for a replug, until a read answers. The keyboard
// stays open meanwhile, as lighting and touches may go on, and the reads go
// on every healthEvery. A keyboard that is gone is closed, as after any other
// such error.
func (l *loop) healthStep(ctx context.Context) {
	h := &l.health
	if l.kb == nil || l.now().Before(h.at) || l.locked() {
		return
	}
	began := l.now()
	_, err := l.kb.ReadButtons(l.active)
	h.at = l.now().Add(healthEvery)
	switch {
	case err == nil:
		h.reads++
		h.okAt, h.missAt, h.other = began, time.Time{}, ""
		if h.silent {
			h.silent = false
			l.logf("the keyboard answers commands again")
			l.ready()
		}
	case errors.Is(err, device.ErrDisconnected) || errors.Is(err, device.ErrClosed):
		l.logf("reading the buttons of profile %d: %v; opening the keyboard again", l.active, err)
		l.drop(ctx)
	case !device.NoAnswer(err):
		// The keyboard answered, though not with the table: that says
		// nothing either way.
		l.logOnce(&h.other, "checking that the keyboard answers commands: "+err.Error())
	case h.silent:
		// Already reported; the reads go on to see it answer again.
	case h.missAt.IsZero():
		h.missAt = began
		h.at = l.now().Add(healthRetry)
		appdata.Detailf("checking that the keyboard answers commands: the read of the buttons of profile %d timed out; one more read in %v", l.active, healthRetry)
	default:
		h.silent = true
		reads := "reads"
		if h.reads == 1 {
			reads = "read"
		}
		l.logf("the keyboard stopped answering commands between %s and %s (%d %s answered since it was opened); "+
			"lighting and typing may go on, but profile switches and the mixer will not: unplug it and plug it back in",
			h.okAt.Format("15:04:05"), h.missAt.Format("15:04:05"), h.reads, reads)
		h.missAt = time.Time{}
		l.trace.Dump(stoppedReason)
		l.ready()
	}
}
