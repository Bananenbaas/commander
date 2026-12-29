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
	In      Injector
	L       Launcher
	Sleep   func(context.Context, time.Duration)
	Plugins Plugins
	Game    func(name string) error

	macro sync.Mutex

	mu   sync.Mutex
	down []downKey
}

type downKey struct {
	key     Key
	buttons int
	macro   bool
}

type holder int

const (
	byButton holder = iota
	byMacro
)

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
	e.macro.Lock()
	defer e.macro.Unlock()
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
		return e.L.Run(s.Program, s.Args)
	case Open:
		return e.L.Open(s.Target)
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
	pressed, err := e.press(c.Keys, byMacro)
	if err == nil {
		e.sleep(ctx, tapHold)
	}
	if rerr := e.release(pressed, byMacro); err == nil {
		err = rerr
	}
	return err
}

func (e *Executor) HoldDown(c Chord) error {
	_, err := e.press(c.Keys, byButton)
	return err
}

func (e *Executor) HoldUp(c Chord) error { return e.release(c.Keys, byButton) }

func (e *Executor) ReleaseAll() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	var first error
	for i := len(e.down) - 1; i >= 0; i-- {
		e.down[i].buttons = 0
		if err := e.upUnlessHeld(e.down[i].key); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (e *Executor) press(keys []Key, by holder) ([]Key, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var pressed []Key
	for _, k := range keys {
		if err := e.In.Down(k); err != nil {
			return pressed, err
		}
		e.take(k, by)
		pressed = append(pressed, k)
	}
	return pressed, nil
}

func (e *Executor) release(keys []Key, by holder) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	var first error
	for _, k := range slices.Backward(keys) {
		e.leave(k, by)
		if err := e.upUnlessHeld(k); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (e *Executor) find(k Key) int {
	return slices.IndexFunc(e.down, func(d downKey) bool { return d.key == k })
}

func (e *Executor) take(k Key, by holder) {
	i := e.find(k)
	if i < 0 {
		i = len(e.down)
		e.down = append(e.down, downKey{key: k})
	}
	if by == byMacro {
		e.down[i].macro = true
	} else {
		e.down[i].buttons++
	}
}

func (e *Executor) leave(k Key, by holder) {
	i := e.find(k)
	switch {
	case i < 0:
	case by == byMacro:
		e.down[i].macro = false
	case e.down[i].buttons > 0:
		e.down[i].buttons--
	}
}

func (e *Executor) upUnlessHeld(k Key) error {
	i := e.find(k)
	if i >= 0 && (e.down[i].macro || e.down[i].buttons > 0) {
		return nil
	}
	if err := e.In.Up(k); err != nil {
		return err
	}
	if i >= 0 {
		e.down = slices.Delete(e.down, i, i+1)
	}
	return nil
}
