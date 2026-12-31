// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"context"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

type link struct {
	p    program
	at   guest.Place
	name string
	logf func(string, ...any)

	mu sync.Mutex
	i  instance

	hears     hears
	saidReads bool
}

func (l *link) using() instance {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.i
}

func (l *link) uses(i instance) {
	l.mu.Lock()
	l.i = i
	l.mu.Unlock()
}

func (l *link) Use(_ context.Context, see func(unit.Status)) error {
	i, err := l.p.Use(l.at, func(s guest.Status) { see(l.status(s)) })
	if err == nil {
		l.uses(i)
	}
	return err
}

func (l *link) status(s guest.Status) unit.Status {
	st := l.hears.status(s)
	if st.Ready() && st.OnlyReads && !l.saidReads {
		l.saidReads = true
		l.logf("%s: firmware %s was never tried, so nothing is changed on it", l.name, st.Read.Firmware)
	}
	return st
}

func (l *link) Apply(ctx context.Context, rev int64, looks []layout.UnitLight) error {
	return l.using().Apply(ctx, wantedOf(rev, looks))
}

func (l *link) Release(wait time.Duration) bool {
	i := l.using()
	if i != nil && !i.Stop(wait) {
		return false
	}
	l.uses(nil)
	return true
}
