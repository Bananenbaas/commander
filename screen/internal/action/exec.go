// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

type Injector interface {
	Down(k Key) error
	Up(k Key) error
}

type Launcher interface {
	Run(program string, args []string) error
	Open(target string) error
}

var ErrStopped = errors.New("stopped before its last step")

const (
	tapHold     = 40 * time.Millisecond
	stepSpacing = 20 * time.Millisecond
)

type Executor struct {
	Keys    *Keys
	L       Launcher
	Sleep   func(context.Context, time.Duration)
	Plugins Plugins
	Game    func(name string) error

	mu   sync.Mutex
	held []heldButton
}

type heldButton struct {
	button string
	keys   *claim
}

func (e *Executor) Fresh() *Executor {
	return &Executor{Keys: e.Keys, L: e.L, Sleep: e.Sleep, Plugins: e.Plugins, Game: e.Game}
}

func (e *Executor) sleep(ctx context.Context, d time.Duration) {
	if e.Sleep != nil {
		e.Sleep(ctx, d)
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

func (e *Executor) Tap(ctx context.Context, steps []Step, p Press) error {
	if ctx.Err() != nil {
		return ErrStopped
	}
	if err := e.mayRun(steps, p); err != nil {
		return err
	}
	for i, s := range steps {
		if i > 0 {
			e.sleep(ctx, stepSpacing)
		}
		if ctx.Err() != nil {
			return ErrStopped
		}
		if err := e.step(ctx, s, p); err != nil {
			return err
		}
	}
	return nil
}

func (e *Executor) step(ctx context.Context, s Step, p Press) error {
	switch s := s.(type) {
	case Chord:
		return e.tapChord(ctx, s)
	case Wait:
		e.sleep(ctx, s.D)
	case Run:
		return leaveBehind(ctx, func() error { return e.L.Run(s.Program, s.Args) })
	case Open:
		return leaveBehind(ctx, func() error { return e.L.Open(s.Target) })
	case Plugin:
		if e.Plugins == nil {
			return errNoPlugins
		}
		return e.Plugins.Action(s, p.confirms(s), p.Report)
	case SwitchGame:
		if e.Game == nil {
			return errNoGames
		}
		return e.Game(s.Name)
	}
	return nil
}

func (e *Executor) tapChord(ctx context.Context, c Chord) error {
	pressed, err := e.Keys.press(c.Keys)
	if err != nil {
		return err
	}
	e.sleep(ctx, tapHold)
	return e.Keys.release(pressed)
}

func (e *Executor) HoldDown(button string, c Chord) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	err := e.letGo(button)
	pressed, perr := e.Keys.press(c.Keys)
	if perr != nil {
		return perr
	}
	e.held = append(e.held, heldButton{button, pressed})
	return err
}

func (e *Executor) HoldUp(button string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.letGo(button)
}

func (e *Executor) letGo(button string) error {
	i := slices.IndexFunc(e.held, func(h heldButton) bool { return h.button == button })
	if i < 0 {
		return nil
	}
	keys := e.held[i].keys
	e.held = slices.Delete(e.held, i, i+1)
	return e.Keys.release(keys)
}

func (e *Executor) ReleaseAll() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	var first error
	for _, h := range slices.Backward(e.held) {
		first = firstOf(first, e.Keys.release(h.keys))
	}
	e.held = nil
	return firstOf(first, e.Keys.retry())
}
