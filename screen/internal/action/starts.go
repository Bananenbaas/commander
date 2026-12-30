// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"context"
	"errors"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const MaxStarts = 8

var ErrStarts = errors.New("Windows hasn't answered the starts before this one")

type limited struct {
	l     Launcher
	slots chan struct{}
}

func Limited(l Launcher) Launcher { return &limited{l, make(chan struct{}, MaxStarts)} }

func (m *limited) Run(program string, args []string) error {
	return m.do(func() error { return m.l.Run(program, args) })
}

func (m *limited) Open(target string) error {
	return m.do(func() error { return m.l.Open(target) })
}

func (m *limited) do(start func() error) error {
	select {
	case m.slots <- struct{}{}:
	default:
		return ErrStarts
	}
	defer func() { <-m.slots }()
	return start()
}

func leaveBehind(ctx context.Context, start func() error) error {
	done := make(chan error, 1)
	panics.Go(func() { done <- start() })
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ErrStopped
	}
}
