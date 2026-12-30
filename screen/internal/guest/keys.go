// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import "sync"

type holding struct {
	press   func(Use, Press)
	release func(unit Unit, why string)
	logf    func(string, ...any)
	first   chan struct{}

	mu    sync.Mutex
	units map[Unit]*unitKeys
}

type unitKeys struct {
	gen   Count
	n     Count
	ready bool
	left  bool
	down  map[Key]bool
}

func newHolding(press func(Use, Press), release func(Unit, string), logf func(string, ...any)) *holding {
	return &holding{press: press, release: release, logf: logf, first: make(chan struct{}, 1), units: map[Unit]*unitKeys{}}
}

func (h *holding) letGo(unit Unit, u *unitKeys, why string) {
	clear(u.down)
	if u.gen > 0 {
		h.release(unit, why)
	}
}

func (h *holding) use(of Use) {
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.units[of.Unit]
	if u == nil {
		u = &unitKeys{n: 1, down: map[Key]bool{}}
		h.units[of.Unit] = u
	}
	if len(u.down) > 0 {
		h.letGo(of.Unit, u, "the device is taken again")
	}
	u.gen, u.ready, u.left = of.Gen, false, false
}

func (h *holding) knows(unit Unit) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.units[unit] != nil
}

func (h *holding) leave(of Use) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if u := h.units[of.Unit]; u != nil && u.gen == of.Gen {
		h.letGo(of.Unit, u, "the device is let go")
		u.left = true
	}
}

func (h *holding) event(e Event) (ignored bool) {
	if e.Unit == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.units[e.Unit]
	if u == nil {
		if e.Name != "found" {
			h.logf("%s of %s, which isn't there", e.Name, e.Unit)
			return true
		}
		if len(h.units) >= maxUnits {
			h.logf("%s is left out: %d devices are there already", e.Unit, maxUnits)
			return true
		}
		h.units[e.Unit] = &unitKeys{n: e.N, down: map[Key]bool{}}
		return false
	}
	ignored = e.Gen != 0 && e.Gen != u.gen
	isNew, why := e.N > u.n, ""
	if e.N != u.n+1 {
		why = "events are missing"
	}
	u.n = e.N
	if !ignored {
		switch data := e.Data.(type) {
		case Status:
			u.ready = data.State == StateReady && !u.left
			if !u.ready {
				why = "the device is " + string(data.State)
			}
		case Nothing:
			why = "the device was unplugged"
			delete(h.units, e.Unit)
		}
	}
	if why != "" {
		h.letGo(e.Unit, u, why)
	}
	if p, ok := e.Data.(Press); ok && isNew && !ignored && u.ready {
		h.pass(e.Use, u, p)
	}
	return ignored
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
	h.press(of, p)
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

func (h *holding) letGoWhere(why string, where func(*unitKeys) bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.letGoLocked(why, where)
}

func (h *holding) letGoLocked(why string, where func(*unitKeys) bool) {
	for unit, u := range h.units {
		if where(u) {
			h.letGo(unit, u, why)
		}
	}
}

func everyUnit(*unitKeys) bool { return true }

func hasOneDown(u *unitKeys) bool { return len(u.down) > 0 }

func (h *holding) sleep() { h.letGoWhere("the PC goes to sleep", everyUnit) }

func (h *holding) stop() { h.letGoWhere("the program is told to stop", everyUnit) }

func (h *holding) pingLate() { h.letGoWhere("the program is late", hasOneDown) }

func (h *holding) lost() { h.letGoWhere("a line can't be read", hasOneDown) }

func (h *holding) end() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.letGoLocked("the program ended", everyUnit)
	clear(h.units)
}
