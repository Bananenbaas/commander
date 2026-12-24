// SPDX-License-Identifier: GPL-2.0-or-later

package battery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

const Every = 5 * time.Minute

const Retry = 20 * time.Second

const settle = 2 * time.Second

var (
	ErrNotConnected = errors.New("battery: the device is not connected")
	ErrSkipped      = errors.New("battery: skipped while the device's own software runs")
)

type Level struct {
	Percent  int
	Charging bool
}

var Unknown = Level{Percent: -1}

func (l Level) Known() bool { return l.Percent >= 0 }

type Device struct {
	ID     string
	Name   string
	Read   func() (Level, error)
	Listen func(report func(Level))
}

type State struct {
	ID    string
	Name  string
	Level Level
	Seen  bool
}

type Reader struct {
	Devices  []Device
	OnChange func([]State)
	Logf     func(format string, args ...any)

	mu      sync.Mutex
	last    map[string]time.Time
	skipped map[string]bool
	states  []State
	wake    chan struct{}
	again   chan struct{}
}

func (r *Reader) logf(format string, args ...any) {
	if r.Logf != nil {
		r.Logf(format, args...)
	}
}

func (r *Reader) init() {
	if r.last != nil {
		return
	}
	r.last = map[string]time.Time{}
	r.skipped = map[string]bool{}
	r.wake = make(chan struct{}, 1)
	r.again = make(chan struct{}, 1)
	for _, d := range r.Devices {
		r.states = append(r.states, State{ID: d.ID, Name: d.Name, Level: Unknown})
		r.listen(d)
	}
}

func (r *Reader) listen(d Device) {
	if d.Listen != nil {
		id := d.ID
		d.Listen(func(l Level) { r.Report(id, l) })
	}
}

func (r *Reader) every(id string) time.Duration {
	if r.skipped[id] {
		return Every
	}
	for _, s := range r.states {
		if s.ID == id && !s.Level.Known() {
			return Retry
		}
	}
	return Every
}

func (r *Reader) Report(id string, level Level) {
	if level.Percent < 0 || level.Percent > 100 {
		return
	}
	r.mu.Lock()
	r.init()
	i := slices.IndexFunc(r.states, func(s State) bool { return s.ID == id })
	if i < 0 {
		r.mu.Unlock()
		return
	}
	before := r.states[i]
	r.states[i].Level, r.states[i].Seen = level, true
	r.last[id] = time.Now()
	r.skipped[id] = false
	changed := r.states[i] != before
	name := before.Name
	again := r.again
	r.mu.Unlock()
	if !changed {
		return
	}
	r.logf("battery of the %s: %s", name, describe(level))
	select {
	case again <- struct{}{}:
	default:
	}
	if r.OnChange != nil {
		r.OnChange(r.States())
	}
}

func (r *Reader) States() []State {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.init()
	return slices.Clone(r.states)
}

func (r *Reader) due(id string, now time.Time) bool {
	last, ok := r.last[id]
	return !ok || now.Sub(last) >= r.every(id)
}

func (r *Reader) next(now time.Time) time.Time {
	at := now.Add(Every)
	for _, d := range r.Devices {
		last, ok := r.last[d.ID]
		if !ok {
			return now
		}
		if t := last.Add(r.every(d.ID)); t.Before(at) {
			at = t
		}
	}
	return at
}

func (r *Reader) Poll(now time.Time, all bool) {
	r.mu.Lock()
	r.init()
	var todo []Device
	for _, d := range r.Devices {
		if all || r.due(d.ID, now) {
			todo = append(todo, d)
			r.last[d.ID] = now
		}
	}
	r.mu.Unlock()
	changed := false
	for _, d := range todo {
		level, err := read(d)
		r.mu.Lock()
		i := slices.IndexFunc(r.states, func(s State) bool { return s.ID == d.ID })
		if i < 0 {
			r.mu.Unlock()
			continue
		}
		before := r.states[i]
		s := before
		s.Level = level
		r.skipped[d.ID] = errors.Is(err, ErrSkipped)
		switch {
		case err == nil:
			s.Seen = true
		case errors.Is(err, ErrNotConnected), errors.Is(err, ErrSkipped):
		default:
			r.logf("battery of the %s not read: %v", d.Name, err)
		}
		r.states[i] = s
		r.mu.Unlock()
		if s != before {
			changed = true
			if err == nil || before.Level.Known() {
				r.logf("battery of the %s: %s", d.Name, describe(level))
			}
		}
	}
	if changed && r.OnChange != nil {
		r.OnChange(r.States())
	}
}

func read(d Device) (Level, error) {
	if d.Read == nil {
		return Unknown, ErrNotConnected
	}
	level, err := d.Read()
	if err != nil {
		return Unknown, err
	}
	if level.Percent < 0 || level.Percent > 100 {
		return Unknown, fmt.Errorf("battery: level %d is not believable", level.Percent)
	}
	return level, nil
}

func describe(l Level) string {
	if !l.Known() {
		return "not known"
	}
	return LevelText(l)
}

func (r *Reader) SetDevices(devices []Device) {
	r.mu.Lock()
	r.init()
	states := make([]State, 0, len(devices))
	for _, d := range devices {
		if i := slices.IndexFunc(r.states, func(s State) bool { return s.ID == d.ID }); i >= 0 {
			states = append(states, r.states[i])
		} else {
			states = append(states, State{ID: d.ID, Name: d.Name, Level: Unknown})
		}
		r.listen(d)
	}
	for id := range r.last {
		if !slices.ContainsFunc(devices, func(d Device) bool { return d.ID == id }) {
			delete(r.last, id)
			delete(r.skipped, id)
		}
	}
	changed := !slices.Equal(states, r.states)
	r.Devices, r.states = slices.Clone(devices), states
	again := r.again
	r.mu.Unlock()
	select {
	case again <- struct{}{}:
	default:
	}
	if changed && r.OnChange != nil {
		r.OnChange(r.States())
	}
}

func (r *Reader) Changed() {
	r.mu.Lock()
	r.init()
	wake := r.wake
	r.mu.Unlock()
	select {
	case wake <- struct{}{}:
	default:
	}
}

func (r *Reader) Run(ctx context.Context) {
	r.mu.Lock()
	r.init()
	wake, again := r.wake, r.again
	r.mu.Unlock()
	timer := time.NewTimer(0)
	defer timer.Stop()
	var settled <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
			if settled == nil {
				settled = time.After(settle)
			}
			continue
		case <-again:
		case <-settled:
			settled = nil
			r.Poll(time.Now(), true)
		case <-timer.C:
			r.Poll(time.Now(), false)
		}
		r.mu.Lock()
		now := time.Now()
		wait := r.next(now).Sub(now)
		r.mu.Unlock()
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(wait)
	}
}
