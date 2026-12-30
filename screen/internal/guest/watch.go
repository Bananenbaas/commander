// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"sync"
	"time"
)

const (
	pingEvery     = 5 * time.Second
	pingEveryHeld = time.Second
	lateMost      = 2
	silentMost    = 15 * time.Second
)

func (p *Program) watch(l *life, c *conn) Cause {
	last := p.o.Clock.Now()
	late := 0
	var ping <-chan reply
	for {
		now := p.o.Clock.Now()
		every := pingEvery
		if p.keys.anyDown() {
			every = pingEveryHeld
		}
		var next time.Time
		if ping == nil {
			if next = last.Add(every); !now.Before(next) {
				ping, last, next = p.asks(c, "ping", Use{}, Nothing{}, 0), now, time.Time{}
			}
		}
		if late >= lateMost {
			hung := later(c.heard().Add(silentMost), c.writes.until())
			if !now.Before(hung) {
				return CauseHung
			}
			if next.IsZero() || hung.Before(next) {
				next = hung
			}
		}
		var due <-chan time.Time
		stop := func() {}
		if !next.IsZero() {
			due, stop = p.o.Clock.Timer(next.Sub(now))
		}
		select {
		case <-l.stop:
			stop()
			return ""
		case <-c.ended:
			stop()
			return CauseEnded
		case r := <-ping:
			ping = nil
			if errors.Is(r.err, errLate) || errors.Is(r.err, errFull) {
				late++
				p.keys.pingLate()
			} else {
				late = 0
			}
			c.doubt(late >= lateMost)
		case <-p.keys.first:
		case <-due:
		}
		stop()
	}
}

type limited struct {
	clock Clock
	to    func(string, ...any)

	mu   sync.Mutex
	pace pace
	left int
}

func (l *limited) logf(format string, args ...any) {
	l.mu.Lock()
	if !l.pace.lets(l.clock.Now()) {
		l.left++
		l.mu.Unlock()
		return
	}
	left := l.left
	l.left = 0
	l.mu.Unlock()
	if left > 0 {
		l.to("devices: %d lines were left out", left)
	}
	l.to("devices: "+format, args...)
}
