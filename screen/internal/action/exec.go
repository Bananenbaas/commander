// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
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

const (
	tapHold     = 40 * time.Millisecond
	stepSpacing = 20 * time.Millisecond
)

type Executor struct {
	In      Injector
	L       Launcher
	Sleep   func(time.Duration)
	Plugins Plugins
	Game    func(name string) error

	mu   sync.Mutex
	held []Key
}

func (e *Executor) sleep(d time.Duration) {
	if e.Sleep != nil {
		e.Sleep(d)
		return
	}
	time.Sleep(d)
}

func (e *Executor) Tap(steps []Step, p Press) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.mayRun(steps, p); err != nil {
		return err
	}
	for i, s := range steps {
		if i > 0 {
			e.sleep(stepSpacing)
		}
		var err error
		switch s := s.(type) {
		case Chord:
			err = e.tapChord(s)
		case Wait:
			e.sleep(s.D)
		case Run:
			err = e.L.Run(s.Program, s.Args)
		case Open:
			err = e.L.Open(s.Target)
		case Plugin:
			if e.Plugins == nil {
				err = errNoPlugins
			} else {
				err = e.Plugins.Action(s, p.confirms(s), p.Report)
			}
		case SwitchGame:
			if e.Game == nil {
				err = errNoGames
			} else {
				err = e.Game(s.Name)
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (e *Executor) tapChord(c Chord) error {
	pressed, err := e.press(c.Keys)
	if err == nil {
		e.sleep(tapHold)
	}
	if rerr := e.release(pressed); err == nil {
		err = rerr
	}
	return err
}

func (e *Executor) press(keys []Key) ([]Key, error) {
	var pressed []Key
	for _, k := range keys {
		if err := e.In.Down(k); err != nil {
			return pressed, err
		}
		pressed = append(pressed, k)
	}
	return pressed, nil
}

func (e *Executor) release(keys []Key) error {
	var first error
	for i := len(keys) - 1; i >= 0; i-- {
		if err := e.In.Up(keys[i]); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (e *Executor) HoldDown(c Chord) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	pressed, err := e.press(c.Keys)
	e.held = append(e.held, pressed...)
	return err
}

func (e *Executor) HoldUp(c Chord) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	var first error
	for i := len(c.Keys) - 1; i >= 0; i-- {
		if err := e.In.Up(c.Keys[i]); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		e.forget(c.Keys[i])
	}
	return first
}

func (e *Executor) forget(k Key) {
	for i, h := range e.held {
		if h == k {
			e.held = append(e.held[:i], e.held[i+1:]...)
			return
		}
	}
}

func (e *Executor) ReleaseAll() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	keys := e.held
	e.held = nil
	return e.release(keys)
}
