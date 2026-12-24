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
	healthEvery = time.Minute
	healthRetry = 10 * time.Second
)

const stoppedReason = "the keyboard stopped answering commands"

type health struct {
	at     time.Time
	okAt   time.Time
	reads  int
	missAt time.Time
	silent bool
	other  string
}

func (l *loop) startHealth() {
	now := l.now()
	l.health = health{at: now.Add(healthEvery), okAt: now}
}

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
		l.logOnce(&h.other, "checking that the keyboard answers commands: "+err.Error())
	case h.silent:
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
