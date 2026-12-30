// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"fmt"
	"maps"
	"slices"
)

type holding struct {
	to      *[]deed
	units   map[Unit]*unitKeys
	stopped bool
	rest    rest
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

func newHolding(to *[]deed) holding {
	return holding{to: to, units: map[Unit]*unitKeys{}}
}

func (h *holding) sorted() []Unit { return slices.Sorted(maps.Keys(h.units)) }

func (h *holding) letGo(unit Unit, u *unitKeys, why string) {
	clear(u.down)
	if u.gen > 0 {
		*h.to = append(*h.to, tellRelease{unit, why})
	}
}

func (h *holding) shut(why string) {
	for _, unit := range h.sorted() {
		u := h.units[unit]
		u.ready = false
		h.letGo(unit, u, why)
	}
}

func (h *holding) letGoOfWhatIsDown(why string) {
	for _, unit := range h.sorted() {
		if u := h.units[unit]; len(u.down) > 0 {
			h.letGo(unit, u, why)
		}
	}
}

func (h *holding) anyDown() bool {
	for _, u := range h.units {
		if len(u.down) > 0 {
			return true
		}
	}
	return false
}

func (h *holding) take(of Use) (known bool) {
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
	u := h.units[of.Unit]
	if u == nil || u.gen != of.Gen || u.left {
		return
	}
	u.ready, u.left = false, true
	if !h.stopped {
		h.letGo(of.Unit, u, "the device is let go")
	}
}

func (h *holding) follow(e Event) (ignored bool, note string) {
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
			u.left = u.left || data.State == StateClosed
			return "the device is " + string(data.State)
		}
		u.ready = !u.left && !h.stopped && h.rest.over()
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
		u.down[key] = true
	} else {
		delete(u.down, key)
	}
	*h.to = append(*h.to, tellPress{of, p})
}

func (h *holding) sleeps() {
	h.rest.asleep, h.rest.until = true, maxNumber
	h.shut("the PC goes to sleep")
}

func (h *holding) answered(id Count) { h.rest.heard = max(h.rest.heard, id) }

func (r *rest) over() bool {
	if r.asleep && r.heard >= r.until {
		r.asleep = false
	}
	return !r.asleep
}

func (h *holding) stop() {
	if !h.stopped {
		h.stopped = true
		h.shut("the program is told to stop")
	}
}

func (h *holding) end() {
	h.shut("the program ended")
	clear(h.units)
}
