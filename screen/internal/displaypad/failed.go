// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"crypto/sha256"
	"errors"
	"reflect"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const signTime = 2 * time.Second

type token struct {
	key    int
	number uint64
	file   string
}

type outcome struct {
	token
	err error
}

type outcomes struct {
	mu   sync.Mutex
	list []outcome
	wake chan struct{}
}

func (o *outcomes) add(r outcome) {
	o.mu.Lock()
	o.list = append(o.list, r)
	o.mu.Unlock()
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

func (o *outcomes) take() []outcome {
	o.mu.Lock()
	defer o.mu.Unlock()
	list := o.list
	o.list = nil
	return list
}

type sign struct {
	until   time.Time
	settled uint64
}

func (l *loop) reported(k int, p action.Press) action.Press {
	l.presses++
	of, results := token{key: k, number: l.presses, file: l.page()}, &l.results
	p.Report = func(err error) { results.add(outcome{of, err}) }
	return p
}

func (l *loop) showResults() {
	changed := false
	for _, r := range l.results.take() {
		changed = l.took(r) || changed
	}
	if changed {
		l.refresh()
	}
}

func (l *loop) took(r outcome) (changed bool) {
	s := &l.signs[r.key]
	if r.file != l.shown || r.number <= s.settled || errors.Is(r.err, action.ErrNotHeld) {
		return false
	}
	stood := !s.until.IsZero()
	if r.err == nil {
		s.until, s.settled = time.Time{}, r.number-1
		return stood
	}
	from := time.Now()
	if next := l.sentAt[r.key].Add(KeyGap); !stood && next.After(from) {
		from = next
	}
	s.until, s.settled = from.Add(signTime), r.number
	return true
}

func (l *loop) dropSign(k int) { l.signs[k] = sign{settled: l.presses} }

func (l *loop) dropSigns() {
	l.signsOf = l.gameName()
	for k := range l.signs {
		l.dropSign(k)
	}
}

func (l *loop) dropSignsOfChanged(before *Setup) {
	for k := range l.signs {
		if !reflect.DeepEqual(before.button(l.shown, k), l.setup.button(l.shown, k)) {
			l.dropSign(k)
		}
	}
}

func (s *Setup) button(file string, k int) *layout.Button {
	for _, b := range s.Pad.Buttons[file] {
		if b.Position == k {
			return &b
		}
	}
	return nil
}

func (l *loop) nextRedraw() time.Time {
	next := l.redrawAt
	if l.shown == "" {
		return time.Time{}
	}
	for k := range l.signs {
		until := l.signs[k].until
		if !l.down[k] && !until.IsZero() && (next.IsZero() || until.Before(next)) {
			next = until
		}
	}
	return next
}

func (l *loop) signed(k int, d drawing) drawing {
	s := &l.signs[k]
	if s.until.IsZero() {
		return d
	}
	if !l.down[k] && !time.Now().Before(s.until) {
		s.until = time.Time{}
		return d
	}
	d.data = withSign(d.data)
	d.sum = sha256.Sum256(d.data)
	return d
}

func (l *loop) redrawBy(at time.Time) {
	if l.redrawAt.IsZero() || at.Before(l.redrawAt) {
		l.redrawAt = at
	}
}
