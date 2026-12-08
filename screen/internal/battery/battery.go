// SPDX-License-Identifier: GPL-2.0-or-later

// Package battery reads the battery of Commander's wireless devices every
// few minutes, read only, and says what is known of each: for the tooltip
// of Commander's icon and for the battery icon of the notification area.
// It knows no device itself: each comes with a function that reads it.
package battery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// Every is how often a device's battery is read.
const Every = 5 * time.Minute

// Retry is how soon a device is read again while its level is not known:
// a wireless device that slept at a read is back within seconds of use.
const Retry = 20 * time.Second

// settle is how long a read waits after Windows reported a device change,
// so the device has its collections ready.
const settle = 2 * time.Second

var (
	// ErrNotConnected: the device is not there. Its level is not known.
	ErrNotConnected = errors.New("battery: the device is not connected")
	// ErrSkipped: the device's own software runs, so nothing was sent to
	// it. Its level is not known.
	ErrSkipped = errors.New("battery: skipped while the device's own software runs")
)

// Level is what a read of a battery gave.
type Level struct {
	Percent  int  // 0 to 100; -1: not known
	Charging bool // the battery charges
}

// Unknown is a level that is not known.
var Unknown = Level{Percent: -1}

// Known reports whether the level is known.
func (l Level) Known() bool { return l.Percent >= 0 }

// Device is a wireless device with a battery.
type Device struct {
	ID   string // as in the window's calls: "g703"
	Name string // as the user reads it: "G703"
	// Read reads the level; it must only read. ErrNotConnected (wrapped)
	// when the device is not there, ErrSkipped (wrapped) when nothing was
	// sent because the device's own software runs.
	Read func() (Level, error)
	// Listen, when set, is given the function to call with a level that
	// was read elsewhere (the window read the device), so the reader knows
	// it at once. The function may be called from any goroutine.
	Listen func(report func(Level))
}

// State is what is known of one device.
type State struct {
	ID    string
	Name  string
	Level Level // Unknown until a read gave it
	// Seen: a read found the device since Commander started.
	Seen bool
}

// Reader reads the devices' batteries: each right away when Run starts,
// then every Every, and all of them shortly after Changed.
type Reader struct {
	Devices []Device
	// OnChange, when set, gets every device's state after a read changed
	// one. It runs on Run's goroutine and must not wait for Run.
	OnChange func([]State)
	Logf     func(format string, args ...any) // nil discards

	mu   sync.Mutex
	last map[string]time.Time // when each device was read last
	// skipped: the last read sent nothing, as the device's own software
	// runs. Such a device is not read sooner.
	skipped map[string]bool
	states  []State
	wake    chan struct{}
	again   chan struct{} // SetDevices changed the devices
}

func (r *Reader) logf(format string, args ...any) {
	if r.Logf != nil {
		r.Logf(format, args...)
	}
}

// init sets up the reader's fields; r.mu is held.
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

// listen has d report the levels read elsewhere.
func (r *Reader) listen(d Device) {
	if d.Listen != nil {
		id := d.ID
		d.Listen(func(l Level) { r.Report(id, l) })
	}
}

// every is how long after a read device id is read again: Retry while its
// level is not known, else Every, and Every too while the device's own
// software runs. r.mu is held.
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

// Report takes a level of device id that was read elsewhere, as a read of
// the reader's own that went well. A level that is not known, or of a
// device that is not read, is dropped. It may be called from any goroutine.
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
	// Run works out its wait anew: the device is no longer read every Retry.
	select {
	case again <- struct{}{}:
	default:
	}
	if r.OnChange != nil {
		r.OnChange(r.States())
	}
}

// States returns what is known of every device, in the order of Devices.
func (r *Reader) States() []State {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.init()
	return slices.Clone(r.states)
}

// due reports whether device id is to be read at now: never read yet, or
// read Every or longer ago, or Retry while its level is not known. r.mu is
// held.
func (r *Reader) due(id string, now time.Time) bool {
	last, ok := r.last[id]
	return !ok || now.Sub(last) >= r.every(id)
}

// next is when the next device is due, after now. r.mu is held.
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

// Poll reads each device that is due at now, or every device when all is
// set, one after the other. OnChange gets the states when one changed.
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
			// SetDevices took the device away while it was read.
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
			// A level read, and a level that was known and no longer is.
			if err == nil || before.Level.Known() {
				r.logf("battery of the %s: %s", d.Name, describe(level))
			}
		}
	}
	if changed && r.OnChange != nil {
		r.OnChange(r.States())
	}
}

// read reads d; a level outside 0 to 100, or any error, is not known.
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

// describe is a level for the log.
func describe(l Level) string {
	switch {
	case !l.Known():
		return "not known"
	case l.Charging:
		return fmt.Sprintf("%d%%, charging", l.Percent)
	}
	return fmt.Sprintf("%d%%", l.Percent)
}

// SetDevices replaces the devices read, as device support is switched on or
// off. What is known of a device that stays is kept; a device that is new
// is read as soon as Run comes to it, and one that went is no longer read.
// OnChange gets the states when the list changed. It may be called from any
// goroutine.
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

// Changed asks for a read of every device shortly: Windows reported that a
// device came or went. It may be called from any goroutine and never waits.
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

// Run reads the devices until ctx ends: right away, then each when it is
// due, and all of them settle after Changed.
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
			// The devices changed: only the wait is worked out anew, so a
			// device that is new is read now.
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
