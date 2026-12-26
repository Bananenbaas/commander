// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

const (
	longWindows  = 10 * time.Second
	longOther    = 2 * time.Minute
	longShortcut = 2 * time.Second
	upFor        = 3 * time.Second
	roundTo      = 100 * time.Millisecond
)

var heldKeys = [...]struct {
	key  action.Key
	vk   uint16
	name string
	long time.Duration
}{
	{action.LWin, 0x5B, "left Windows", longWindows},
	{action.RWin, 0x5C, "right Windows", longWindows},
	{action.LCtrl, 0xA2, "left Ctrl", longOther},
	{action.RCtrl, 0xA3, "right Ctrl", longOther},
	{action.LAlt, 0xA4, "left Alt", longOther},
	{action.RAlt, 0xA5, "right Alt", longOther},
	{action.LShift, 0xA0, "left Shift", longOther},
	{action.RShift, 0xA1, "right Shift", longOther},
}

type hold struct {
	since, last, up time.Time
	logged          bool
}

type kb7Report struct {
	pressed, released time.Time
	down              bool
}

type work struct {
	what       string
	start, end time.Time
}

type Held struct {
	logf func(string, ...any)
	now  func() time.Time
	down func(vk uint16) bool

	mu      sync.Mutex
	holds   [len(heldKeys)]hold
	reports [len(heldKeys)]kb7Report
	reading time.Time
	looked  time.Time
	worked  *work
}

func NewHeld(logf func(string, ...any), now func() time.Time, down func(vk uint16) bool) *Held {
	return &Held{logf: logf, now: now, down: down}
}

func (h *Held) Reading(on bool) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reading = time.Time{}
	if on {
		h.reading = h.now()
	}
	clear(h.reports[:])
}

func (h *Held) Key(ev Event) {
	if h == nil {
		return
	}
	for i, k := range heldKeys {
		if k.key != ev.Key {
			continue
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		r := &h.reports[i]
		switch {
		case ev.Down && !r.down:
			r.pressed, r.down = ev.At, true
		case !ev.Down:
			r.released, r.down = ev.At, false
		}
		return
	}
}

func (h *Held) Doing(what string) (done func()) {
	if h == nil {
		return func() {}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	w := &work{what: what, start: h.now()}
	h.worked = w
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		w.end = h.now()
	}
}

func (h *Held) Locked(on bool) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	if on && now.Sub(h.looked) <= upFor {
		for i, k := range heldKeys {
			o, r := h.holds[i], h.reports[i]
			letGo := !r.down && !r.released.Before(o.last)
			if k.long == longWindows && !letGo && o.last.Sub(o.since) >= longShortcut {
				h.logf("Windows was locked while the %s key had been down for %v according to Windows; %s", k.name, span(o.last, o.since), h.known(i, now))
			}
		}
	}
	clear(h.reports[:])
	if !h.reading.IsZero() {
		h.reading = now
	}
}

func (h *Held) Look() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now, before := h.now(), h.looked
	if now.Sub(before) > upFor {
		clear(h.holds[:])
	}
	h.looked = now
	for i, k := range heldKeys {
		o := &h.holds[i]
		if !h.down(k.vk) {
			h.lookUp(i, now)
			continue
		}
		if !o.up.IsZero() {
			h.end(i, now)
		}
		if o.since.IsZero() {
			o.since = now
		}
		if p := h.reports[i].pressed; !o.logged && !p.IsZero() && !p.Before(before) {
			o.since = p
		}
		o.last = now
		if !o.logged && now.Sub(o.since) >= k.long {
			o.logged = true
			h.logf("the %s key has been down for %v according to Windows; %s", k.name, span(now, o.since), h.known(i, now))
		}
	}
}

func (h *Held) lookUp(i int, now time.Time) {
	o := &h.holds[i]
	if o.since.IsZero() {
		return
	}
	if o.up.IsZero() {
		o.up = now
	}
	if now.Sub(o.up) >= upFor {
		h.end(i, now)
	}
}

func (h *Held) end(i int, now time.Time) {
	if o := h.holds[i]; o.logged {
		h.logf("the %s key is up again according to Windows, after %v; %s", heldKeys[i].name, span(o.up, o.since), h.known(i, now))
	}
	h.holds[i] = hold{}
}

func (h *Held) known(i int, now time.Time) string {
	r := h.reports[i]
	var s string
	switch {
	case h.reading.IsZero():
		s = "Commander isn't reading the KB7's keys"
	case r.down:
		s = fmt.Sprintf("the KB7 reported the press %v ago and no release since", span(now, r.pressed))
	case !r.released.IsZero():
		s = fmt.Sprintf("the KB7 reported the release %v ago", span(now, r.released))
	default:
		s = fmt.Sprintf("the KB7 hasn't reported this key in the last %v", span(now, h.reading))
	}
	w := h.worked
	if w == nil {
		return s
	}
	s += "; last on the KB7: " + w.what
	switch {
	case w.end.IsZero():
		return s + fmt.Sprintf(", started %v ago and not finished", span(now, w.start))
	case span(w.end, w.start) == 0:
		return s + fmt.Sprintf(", %v ago", span(now, w.end))
	}
	return s + fmt.Sprintf(", finished %v ago after %v", span(now, w.end), span(w.end, w.start))
}

func span(to, from time.Time) time.Duration {
	return to.Sub(from).Round(roundTo)
}

func (h *Held) Watch(ctx context.Context, every time.Duration, on func() bool) {
	if h == nil {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if on() {
				h.Look()
			}
		}
	}
}

func deliver(out chan<- Event, seen func(Event), ev Event) {
	if seen != nil {
		seen(ev)
	}
	select {
	case out <- ev:
	default:
	}
}
