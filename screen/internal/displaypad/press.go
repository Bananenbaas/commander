// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

type pending struct {
	key   int
	b     layout.Button
	since time.Time
	need  time.Duration
	done  bool
}

type heldKey struct {
	chord action.Chord
	press action.Press
}

func (l *loop) press(k int) {
	if l.locked || len(l.d.Locks) > 0 {
		return
	}
	b := l.buttonAt(k)
	if b == nil {
		return
	}
	l.tell(b, k, true)
	switch {
	case len(b.Action) == 0:
	case b.Mode == layout.Hold:
		c, ok := b.Action[0].(action.Chord)
		if _, held := l.held[k]; ok && !held {
			h := heldKey{c, l.reported(k, b.Press())}
			l.held[k] = h
			l.d.Steps.HoldDown(h.chord, h.press, where(k))
		}
	default:
		if need := l.d.Steps.HoldFor(b.Action, b.Press()); need > 0 {
			l.confirm = &pending{key: k, b: *b, since: time.Now(), need: need}
			return
		}
		l.d.Steps.Tap(b.Action, l.reported(k, b.Press()), where(k))
	}
}

func (l *loop) release(k int) {
	s := &l.signs[k]
	if !s.until.IsZero() {
		if until := time.Now().Add(signTime); until.After(s.until) {
			s.until = until
		}
	}
	if l.confirm != nil && l.confirm.key == k {
		l.confirm = nil
	}
	if l.due != nil && l.due.key == k {
		l.due = nil
	}
	if !l.locked {
		if b := l.buttonAt(k); b != nil {
			l.tell(b, k, false)
		}
	}
	if h, ok := l.held[k]; ok {
		delete(l.held, k)
		l.d.Steps.HoldUp(h.chord, h.press, where(k))
	}
}

func (l *loop) confirmDue() (time.Duration, bool) {
	c := l.confirm
	if c == nil || c.done {
		return 0, false
	}
	left := time.Until(c.since.Add(c.need))
	if left > 0 {
		return left, true
	}
	l.due = c
	until := time.Now().Add(confirmRead)
	for l.read(time.Millisecond) {
		if l.due != c {
			return l.confirmDue()
		}
		if !time.Now().Before(until) {
			l.due = nil
			if l.confirm != c {
				return l.confirmDue()
			}
			l.confirm = nil
			return 0, false
		}
	}
	l.due = nil
	if len(l.d.Locks) > 0 {
		return 0, true
	}
	c.done = true
	press := l.reported(c.key, c.b.Press())
	press.Held = time.Since(c.since)
	l.d.Steps.Tap(c.b.Action, press, where(c.key))
	return l.confirmDue()
}
