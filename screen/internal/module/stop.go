// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const askAgain = time.Hour

type live struct {
	inst Instance
	name string
	logf func(string, ...any)
}

type ending struct {
	settled chan struct{}
	over    bool
	left    bool
}

func (r *Registry) halt(id ID, wait time.Duration) *ending {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.stopping[id]; e != nil {
		return e
	}
	s, ok := r.running[id]
	if !ok {
		return nil
	}
	delete(r.running, id)
	e := &ending{settled: make(chan struct{})}
	r.stopping[id] = e
	panics.Go(func() { r.finish(id, s, e, wait) })
	return e
}

func (r *Registry) haltAll(wait time.Duration) []*ending {
	var out []*ending
	for _, m := range r.mods {
		if e := r.halt(m.Info().ID, wait); e != nil {
			out = append(out, e)
		}
	}
	return out
}

func (r *Registry) finish(id ID, s live, e *ending, wait time.Duration) {
	asked := time.Now()
	if !s.inst.Stop(wait) {
		s.logf("%s: did not stop within %v; it starts again only once it has stopped", s.name, wait)
		for !s.inst.Stop(askAgain) {
		}
		s.logf("%s: stopped after %v", s.name, time.Since(asked).Round(time.Millisecond))
	}
	r.smu.Lock()
	r.mu.Lock()
	delete(r.stopping, id)
	r.mu.Unlock()
	r.startDue(id)
	r.smu.Unlock()
	r.mu.Lock()
	e.over = true
	left := e.left
	r.mu.Unlock()
	close(e.settled)
	if left {
		r.switched()
	}
}

func (r *Registry) settled(list []*ending, wait time.Duration) bool {
	t := time.NewTimer(wait)
	defer t.Stop()
	for _, e := range list {
		select {
		case <-e.settled:
		case <-t.C:
			return r.leave(list)
		}
	}
	return true
}

func (r *Registry) leave(list []*ending) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := true
	for _, e := range list {
		if !e.over {
			e.left, all = true, false
		}
	}
	return all
}

func (r *Registry) startDue(id ID) {
	m, ok := r.module(id)
	if !ok {
		return
	}
	r.mu.Lock()
	_, runs := r.running[id]
	due := r.started && !r.stopped && !r.paused && !runs && r.stopping[id] == nil && !slices.Contains(r.set.Off, string(id))
	r.mu.Unlock()
	if due {
		r.start(m)
	}
}

func (r *Registry) startAllDue() {
	for _, m := range r.mods {
		r.startDue(m.Info().ID)
	}
}

func (r *Registry) Stop(wait time.Duration) bool {
	if r == nil {
		return true
	}
	r.smu.Lock()
	r.mu.Lock()
	r.stopped = true
	r.mu.Unlock()
	list := r.haltAll(wait)
	r.smu.Unlock()
	return r.settled(list, wait)
}

func (r *Registry) Pause(wait time.Duration) bool {
	r.smu.Lock()
	r.mu.Lock()
	r.paused = true
	r.mu.Unlock()
	list := r.haltAll(wait)
	r.smu.Unlock()
	all := r.settled(list, wait)
	r.switched()
	return all
}

func (r *Registry) Resume() {
	r.smu.Lock()
	r.mu.Lock()
	r.paused = false
	r.mu.Unlock()
	r.startAllDue()
	r.smu.Unlock()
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
