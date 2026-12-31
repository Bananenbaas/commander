// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	askAgain = time.Hour
	askPause = time.Second
)

type live struct {
	inst Instance
	name string
	logf func(string, ...any)
}

type change struct {
	settled chan struct{}
	phase   Phase
	until   time.Time
	over    bool
	left    bool
}

func (r *Registry) due(id ID) bool {
	return r.started && !r.stopped && !r.paused && !slices.Contains(r.set.Off, string(id))
}

func (r *Registry) change(m Module, stop bool, wait time.Duration) *change {
	id := m.Info().ID
	r.mu.Lock()
	defer r.mu.Unlock()
	if c := r.changing[id]; c != nil {
		if !stop {
			c.left = true
			return nil
		}
		return c
	}
	old, runs := r.running[id]
	if runs && !stop || !runs && !r.due(id) {
		return nil
	}
	delete(r.running, id)
	c := &change{settled: make(chan struct{}), phase: Starting, until: time.Now().Add(wait)}
	if runs {
		c.phase = Stopping
	}
	r.changing[id] = c
	panics.Go(func() { r.carryOut(m, c, old, wait) })
	return c
}

func (r *Registry) carryOut(m Module, c *change, s live, wait time.Duration) {
	id := m.Info().ID
	for {
		if s.inst != nil {
			s.stop(wait, c.until, func() { r.stillStopping(c) })
		}
		if !r.begin(id, c) {
			break
		}
		s = r.start(m)
		if r.publish(id, c, s, wait) {
			break
		}
	}
	close(c.settled)
	r.mu.Lock()
	left := c.left
	r.mu.Unlock()
	if left {
		r.switched()
	}
}

func (s live) stop(wait time.Duration, until time.Time, late func()) {
	asked := until.Add(-wait)
	for {
		if s.inst.Stop(max(0, time.Until(until))) {
			return
		}
		left := time.Until(until)
		if left <= 0 {
			break
		}
		time.Sleep(min(askPause, left))
	}
	late()
	s.logf("%s: did not stop within %v; it starts again only once it has stopped", s.name, wait)
	for !s.ask(askAgain) {
	}
	s.logf("%s: stopped after %v", s.name, time.Since(asked).Round(time.Millisecond))
}

func (s live) ask(wait time.Duration) bool {
	asked := time.Now()
	if s.inst.Stop(wait) {
		return true
	}
	time.Sleep(askPause - time.Since(asked))
	return false
}

func (r *Registry) begin(id ID, c *change) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.due(id) {
		c.phase = Starting
		return true
	}
	r.end(id, c)
	return false
}

func (r *Registry) publish(id ID, c *change, s live, wait time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s.inst != nil {
		if !r.due(id) {
			c.phase, c.until = Stopping, time.Now().Add(wait)
			return false
		}
		r.running[id] = s
	}
	r.end(id, c)
	return true
}

func (r *Registry) end(id ID, c *change) {
	delete(r.changing, id)
	c.over = true
}

func (r *Registry) settled(list []*change, wait time.Duration) bool {
	t := time.NewTimer(wait)
	defer t.Stop()
	for _, c := range list {
		select {
		case <-c.settled:
		case <-t.C:
			return r.leave(list)
		}
	}
	return true
}

func (r *Registry) leave(list []*change) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := true
	for _, c := range list {
		if c.over {
			continue
		}
		c.left, all = true, false
		if c.phase == Stopping && !time.Now().Before(c.until) {
			c.phase = StillStopping
		}
	}
	return all
}

func (r *Registry) startAll(wait time.Duration) {
	until := time.Now().Add(wait)
	for _, m := range r.modules() {
		if c := r.change(m, false, wait); c != nil {
			r.settled([]*change{c}, max(0, time.Until(until)))
		}
	}
}

func (r *Registry) stopAll(wait time.Duration) bool {
	var list []*change
	for _, m := range r.modules() {
		if c := r.change(m, true, wait); c != nil {
			list = append(list, c)
		}
	}
	return r.settled(list, wait)
}

func (r *Registry) Stop(wait time.Duration) bool {
	if r == nil {
		return true
	}
	r.mu.Lock()
	r.stopped = true
	r.mu.Unlock()
	return r.stopAll(wait)
}

func (r *Registry) Pause(wait time.Duration) bool {
	r.mu.Lock()
	r.paused = true
	r.mu.Unlock()
	all := r.stopAll(wait)
	r.switched()
	return all
}

func (r *Registry) Resume() {
	r.mu.Lock()
	r.paused = false
	r.mu.Unlock()
	r.startAll(StopWait)
	r.switched()
}

func (r *Registry) switched() {
	r.wmu.Lock()
	defer r.wmu.Unlock()
	r.mu.Lock()
	watch := r.watch
	r.mu.Unlock()
	if watch != nil {
		watch()
	}
}
