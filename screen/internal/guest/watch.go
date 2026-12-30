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
	writingMost   = maxWithin * time.Millisecond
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
			hung := later(c.heard().Add(silentMost), p.writing.until())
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
			p.o.Logf("devices: the connection ended: %v", c.why())
			return CauseEnded
		case r := <-ping:
			ping = nil
			if errors.Is(r.err, errLate) {
				late++
				p.keys.pingLate()
				break
			}
			late = 0
			if alive, ok := r.got.(Alive); ok {
				p.writing.told(r.sent, p.o.Clock.Now(), time.Duration(alive.CriticalMS)*time.Millisecond)
			}
		case <-p.keys.first:
		case <-due:
		}
		stop()
	}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

type writing struct {
	mu    sync.Mutex
	end   time.Time
	saved time.Time
}

func (w *writing) until() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.end
}

func (w *writing) asked(now time.Time, wait time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.end, w.saved = later(w.end, now.Add(min(wait, writingMost))), now
}

func (w *writing) told(sent, now time.Time, left time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	end := now.Add(min(left, writingMost))
	if !w.saved.Before(sent) {
		end = later(end, w.end)
	}
	w.end = end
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
