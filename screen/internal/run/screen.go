// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

const (
	ScreenReadFailed  = "read"
	ScreenWriteFailed = "write"
)

type screenKeyboard interface {
	ReadScreen() (*proto.Table0d, error)
	WriteScreen(t *proto.Table0d) error
}

type screen struct {
	due     bool
	minutes int
	failed  string
}

func minutes(m int) string {
	if m == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", m)
}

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
		sc.minutes = 0
		l.screenFailed(ctx, ScreenWriteFailed, fmt.Sprintf("setting the KB7's screen to turn off after %s", minutes(want)), err)
		return
	}
	sc.minutes = want
	l.logf("the KB7's screen turned off after %s; now after %s", minutes(had), minutes(want))
	l.report(l.last)
}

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
