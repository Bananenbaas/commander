// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"fmt"
	"sync"
)

type holding struct {
	press   func(Use, Press)
	release func(unit Unit, why string)
	logf    func(string, ...any)
	first   chan struct{}

	mu      sync.Mutex
	from    *conn
	units   map[Unit]*unitKeys
	stopped bool
	resting rest
	calls   []func()
	telling bool
	told    *sync.Cond
}

type unitKeys struct {
	gen   Count
	n     Count
	ready bool
	left  bool
	down  map[Key]bool
}

type rest struct {
	asleep bool
	until  Count
	heard  Count
}

func newHolding(press func(Use, Press), release func(Unit, string), logf func(string, ...any)) *holding {
	h := &holding{press: press, release: release, logf: logf, first: make(chan struct{}, 1), units: map[Unit]*unitKeys{}}
	h.told = sync.NewCond(&h.mu)
	return h
}

func (h *holding) change(f func()) {
	h.mu.Lock()
	f()
	h.mu.Unlock()
	h.tell()
}

func (h *holding) tell() {
	h.mu.Lock()
	if h.telling {
		h.mu.Unlock()
		return
	}
	h.telling = true
	for len(h.calls) > 0 {
		next := h.calls[0]
		h.calls = h.calls[1:]
		h.mu.Unlock()
		next()
		h.mu.Lock()
	}
	h.telling = false
	h.told.Broadcast()
	h.mu.Unlock()
}

func (h *holding) wait() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for h.telling {
		h.told.Wait()
	}
}

func (h *holding) letGo(unit Unit, u *unitKeys, why string) {
	clear(u.down)
	if u.gen > 0 {
		h.calls = append(h.calls, func() { h.release(unit, why) })
	}
}

func (h *holding) shut(why string) {
	for unit, u := range h.units {
		u.ready = false
		h.letGo(unit, u, why)
	}
}

func (h *holding) begin(from *conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.from, h.stopped, h.resting = from, false, rest{}
	clear(h.units)
}

func (h *holding) take(of Use) (known bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.units[of.Unit]
	if u == nil || of.Gen <= u.gen {
		return false
	}
	if len(u.down) > 0 {
		h.letGo(of.Unit, u, "the device is taken again")
	}
	u.gen, u.ready, u.left = of.Gen, false, false
	return true
}

func (h *holding) leave(of Use) {
	h.change(func() {
		if u := h.units[of.Unit]; u != nil && u.gen == of.Gen && !u.left {
			u.ready, u.left = false, true
			if !h.stopped {
				h.letGo(of.Unit, u, "the device is let go")
			}
		}
	})
}

func (h *holding) event(from *conn, e Event) (ignored bool) {
	var note string
	h.change(func() { ignored, note = h.follow(from, e) })
	if note != "" {
		h.logf("%s", note)
	}
	return ignored
}

func (h *holding) follow(from *conn, e Event) (ignored bool, note string) {
	if from != h.from {
		return true, ""
	}
	if e.Unit == "" {
		if _, broke := e.Data.(Fault); broke {
			h.shut("a thread of the program failed")
		}
		return false, ""
	}
	u := h.units[e.Unit]
	if u == nil {
		switch {
		case e.Name != "found":
			return true, fmt.Sprintf("%s of %s, which isn't there", e.Name, e.Unit)
		case len(h.units) >= maxUnits:
			return true, fmt.Sprintf("%s is left out: %d devices are there already", e.Unit, maxUnits)
		}
		h.units[e.Unit] = &unitKeys{n: e.N, down: map[Key]bool{}}
		return false, ""
	}
	why := ""
	switch {
	case e.N <= u.n:
		why = "an event came again"
	case e.N > u.n+1:
		why = "events are missing"
	}
	ignored = e.N <= u.n || e.Gen != 0 && e.Gen != u.gen
	u.n = max(u.n, e.N)
	if !ignored {
		if reason := h.obey(e, u); reason != "" {
			why = reason
		}
	}
	if why != "" {
		h.letGo(e.Unit, u, why)
	}
	if p, ok := e.Data.(Press); ok && !ignored && u.ready {
		h.pass(e.Use, u, p)
	}
	return ignored, ""
}

func (h *holding) obey(e Event, u *unitKeys) (why string) {
	switch data := e.Data.(type) {
	case Status:
		if data.State != StateReady {
			u.ready = false
			return "the device is " + string(data.State)
		}
		u.ready = !u.left && !h.stopped && h.resting.over()
	case Fault:
		u.ready = false
		return "the thread of the device failed"
	case Nothing:
		delete(h.units, e.Unit)
		return "the device was unplugged"
	}
	return ""
}

func (h *holding) pass(of Use, u *unitKeys, p Press) {
	key := Key{p.Control, p.Index}
	if p.Down {
		if !h.anyDownLocked() {
			select {
			case h.first <- struct{}{}:
			default:
			}
		}
		u.down[key] = true
	} else {
		delete(u.down, key)
	}
	h.calls = append(h.calls, func() { h.press(of, p) })
}

func (h *holding) anyDown() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.anyDownLocked()
}

func (h *holding) anyDownLocked() bool {
	for _, u := range h.units {
		if len(u.down) > 0 {
			return true
		}
	}
	return false
}

func (h *holding) letGoOfWhatIsDown(why string) {
	h.change(func() {
		for unit, u := range h.units {
			if len(u.down) > 0 {
				h.letGo(unit, u, why)
			}
		}
	})
}

func (h *holding) pingLate() { h.letGoOfWhatIsDown("the program is late") }

func (h *holding) lost() { h.letGoOfWhatIsDown("a line can't be read") }

func (h *holding) sleep(from *conn) {
	h.change(func() {
		if from == h.from {
			h.resting.asleep, h.resting.until = true, maxNumber
			h.shut("the PC goes to sleep")
		}
	})
}

func (h *holding) sleepIs(from *conn, id Count) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if from == h.from {
		h.resting.until = id
	}
}

func (h *holding) answered(from *conn, id Count) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if from == h.from {
		h.resting.heard = max(h.resting.heard, id)
	}
}

func (r *rest) over() bool {
	if r.asleep && r.heard >= r.until {
		r.asleep = false
	}
	return !r.asleep
}

func (h *holding) stop(from *conn) {
	h.change(func() {
		if from == h.from && !h.stopped {
			h.stopped = true
			h.shut("the program is told to stop")
		}
	})
}

func (h *holding) end(from *conn) {
	h.change(func() {
		if from == h.from {
			h.shut("the program ended")
			clear(h.units)
			h.from = nil
		}
	})
}
