// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	answerWait  = 500 * time.Millisecond
	lightingGap = 100 * time.Millisecond
	readStep    = 50 * time.Millisecond
	checkEvery  = 5 * time.Second
	lookEvery   = 10 * time.Second
)

func sideName(n byte) string {
	switch n {
	case 0:
		return "none"
	case 1:
		return "right"
	case 2:
		return "left"
	}
	return ""
}

func (l *loop) input(b []byte) {
	if len(b) == reportLen && b[0] == 1 && b[40]&0x80 != 0 && l.partsAt.IsZero() {
		l.partsAt = time.Now().Add(100 * time.Millisecond)
	}
}

func (l *loop) ask(ctx context.Context, r []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := l.port.write(r); err != nil {
		return err
	}
	end := time.Now().Add(answerWait)
	if r[0] == 0x11 && r[3] != 0 {
		end = time.Now().Add(settingsWait)
	}
	for ctx.Err() == nil {
		wait := time.Until(end)
		if wait <= 0 {
			return device.ErrTimeout
		}
		b, err := l.port.read(wait)
		if err != nil {
			return err
		}
		l.input(b)
		if len(b) != reportLen || !bytes.Equal(b[:2], r[:2]) {
			continue
		}
		if r[0] == 0x11 {
			if b[3] != r[3] {
				continue
			}
			if b[3] == 0 && l.partsAt.IsZero() {
				l.seen(bytes.Clone(b))
			}
			return nil
		}
		if bytes.Equal(b[:4], r[:4]) {
			return nil
		}
	}
	return ctx.Err()
}

func (l *loop) light(ctx context.Context, r []byte) error {
	for attempt := 0; attempt < 2; attempt++ {
		if wait := time.Until(l.nextLight); wait > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
		}
		if !l.free() {
			return errHeld
		}
		err := l.ask(ctx, r)
		l.nextLight = time.Now().Add(lightingGap)
		if err == nil {
			l.sent = r
			return nil
		}
		if !errors.Is(err, device.ErrTimeout) {
			return err
		}
	}
	return device.ErrTimeout
}

func (l *loop) drop() {
	if l.port != nil {
		if err := l.port.io.Close(); err != nil {
			l.d.Logf("Everest Max: closing: %v", err)
		}
		l.port = nil
	}
	l.status.Connected = false
	l.status.Dock, l.status.Numpad = "", ""
	l.sent, l.state = nil, nil
	l.volume = -1
	l.partsAt = time.Time{}
}

func (l *loop) weigh(err error) {
	l.status.Refusal = l.judge.Weigh(err, ErrNotFound)
	l.status.Unanswered = l.status.Refusal.Kind == device.Silent
	if l.status.Unanswered {
		l.status.Refusal = device.Refusal{}
	}
}

func (l *loop) failed(err error) {
	l.drop()
	if l.status.Held || l.absent {
		l.dockTried = false
	}
	if !errors.Is(err, errHeld) && !errors.Is(err, context.Canceled) {
		l.weigh(err)
	}
	delay := 2 * time.Second
	if l.absent && !l.judge.Undecided() {
		delay = lookEvery
	}
	l.openAt = time.Now().Add(delay)
	if !errors.Is(err, ErrNotFound) && !errors.Is(err, errHeld) && !errors.Is(err, context.Canceled) {
		l.d.Logf("Everest Max: %v", err)
	}
}

func (l *loop) connect(ctx context.Context) error {
	if l.port == nil {
		t, err := l.d.Open()
		l.absent = errors.Is(err, ErrNotFound)
		l.weigh(err)
		if err != nil {
			return err
		}
		l.port = &port{io: t}
		l.askAt = time.Time{}
	}
	l.asked = false
	now := time.Now()
	change := !l.partsAt.IsZero()
	if change && now.Before(l.partsAt) {
		l.askAt = l.partsAt
		return nil
	}
	if change || !now.Before(l.askAt) {
		l.partsAt = time.Time{}
		before := l.status
		if !l.free() {
			return errHeld
		}
		if err := l.ask(ctx, stateCommand()); err != nil {
			return err
		}
		l.asked = true
		l.askAt = time.Now().Add(l.stateEvery())
		if change || before.Dock != l.status.Dock || before.Numpad != l.status.Numpad {
			l.sent = nil
		}
		l.status.Connected = true
		l.status.Unanswered = false
	}
	return nil
}
