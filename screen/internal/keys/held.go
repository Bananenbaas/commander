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
	longFunction = time.Minute
	upFor        = 3 * time.Second
	roundTo      = 100 * time.Millisecond
)

var heldKeys = [...]struct {
	key  action.Key
	vk   uint16
	name string
	long time.Duration

	function bool
}{
	{action.LWin, 0x5B, "left Windows", longWindows, false},
	{action.RWin, 0x5C, "right Windows", longWindows, false},
	{action.LCtrl, 0xA2, "left Ctrl", longOther, false},
	{action.RCtrl, 0xA3, "right Ctrl", longOther, false},
	{action.LAlt, 0xA4, "left Alt", longOther, false},
	{action.RAlt, 0xA5, "right Alt", longOther, false},
	{action.LShift, 0xA0, "left Shift", longOther, false},
	{action.RShift, 0xA1, "right Shift", longOther, false},
	{action.F13, 0x7C, "F13", longFunction, true},
	{action.F14, 0x7D, "F14", longFunction, true},
	{action.F15, 0x7E, "F15", longFunction, true},
	{action.F16, 0x7F, "F16", longFunction, true},
	{action.F17, 0x80, "F17", longFunction, true},
	{action.F18, 0x81, "F18", longFunction, true},
	{action.F19, 0x82, "F19", longFunction, true},
	{action.F20, 0x83, "F20", longFunction, true},
	{action.F21, 0x84, "F21", longFunction, true},
	{action.F22, 0x85, "F22", longFunction, true},
	{action.F23, 0x86, "F23", longFunction, true},
	{action.F24, 0x87, "F24", longFunction, true},
}

type hold struct {
	since, last, up time.Time
	higherAt        time.Time
	logged          bool
}

type report struct {
	pressed              map[source]time.Time
	last                 source
	at, up, release      time.Time
	kb7Press, kb7Release time.Time
}

func (r report) isDown(from source) bool {
	_, ok := r.pressed[from]
	return ok
}

func (r report) missed(now time.Time) bool {
	return !r.release.IsZero() && len(r.pressed) == 0 && now.Sub(r.release) >= upFor
}

type work struct {
	what       string
	start, end time.Time
}

type Held struct {
	logf   func(string, ...any)
	now    func() time.Time
	down   func(vk uint16) bool
	higher func() bool

	history  func(time.Time)
	mu       sync.Mutex
	holds    [len(heldKeys)]hold
	reports  [len(heldKeys)]report
	reading  time.Time
	looked   time.Time
	higherAt time.Time
	worked   *work
}

func NewHeld(logf func(string, ...any), now func() time.Time, down func(vk uint16) bool, higher func() bool) *Held {
	return &Held{logf: logf, now: now, down: down, higher: higher}
}

func (h *Held) OnHold(history func(time.Time)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.history = history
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

func heldIndex(key action.Key) int {
	for i, k := range heldKeys {
		if k.key == key {
			return i
		}
	}
	return -1
}

func (h *Held) Key(ev Event) {
	if h == nil {
		return
	}
	i := heldIndex(ev.Key)
	if i < 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	r := &h.reports[i]
	if ev.Down {
		if p, isDown := r.pressed[ev.from]; isDown && !r.up.After(p) {
			return
		}
		if r.pressed == nil {
			r.pressed = map[source]time.Time{}
		}
		r.pressed[ev.from] = ev.At
		r.last, r.at, r.release = ev.from, ev.At, time.Time{}
	} else {
		delete(r.pressed, ev.from)
		if ev.from == r.last {
			r.release = ev.At
		}
	}
	if ev.from != kb7 {
		return
	}
	if ev.Down {
		r.kb7Press = ev.At
	} else {
		r.kb7Release = ev.At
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

func (h *Held) unlockAndReport(presses []time.Time) {
	history := h.history
	h.mu.Unlock()
	if history != nil {
		for _, press := range presses {
			history(press)
		}
	}
}

func (h *Held) Locked(on bool) {
	if h == nil {
		return
	}
	var presses []time.Time
	h.mu.Lock()
	defer func() { h.unlockAndReport(presses) }()
	now := h.now()
	if on && now.Sub(h.looked) <= upFor {
		for i, k := range heldKeys {
			o, r := h.holds[i], h.reports[i]
			letGo := !r.isDown(kb7) && !r.kb7Release.Before(o.last)
			if k.long == longWindows && !letGo && o.last.Sub(o.since) >= longShortcut {
				h.logf("Windows was locked while the %s key had been down for %v according to Windows; %s", k.name, span(o.last, o.since), h.known(i, now))
				presses = append(presses, o.since)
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
	var presses []time.Time
	h.mu.Lock()
	defer func() { h.unlockAndReport(presses) }()
	now, before := h.now(), h.looked
	if now.Sub(before) > upFor {
		clear(h.holds[:])
	}
	h.looked = now
	if h.higher() {
		h.higherAt = now
		return
	}
	for i, k := range heldKeys {
		o := &h.holds[i]
		if !h.down(k.vk) {
			h.reports[i].up = now
			h.lookUp(i, now)
			continue
		}
		if !o.up.IsZero() {
			h.end(i, now)
		}
		if o.since.IsZero() {
			o.since = now
		}
		if p := h.reports[i].kb7Press; !o.logged && !p.IsZero() && !p.Before(before) {
			o.since = p
		}
		o.last = now
		if !o.logged && (now.Sub(o.since) >= k.long || k.function && h.reports[i].missed(now)) {
			o.logged = true
			h.logf("the %s key has been down for %v according to Windows; %s", k.name, span(now, o.since), h.known(i, now))
			if !k.function {
				presses = append(presses, o.since)
			}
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
		o.higherAt = h.higherAt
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

func (h *Held) reported(r report, now time.Time) string {
	switch {
	case h.reading.IsZero():
		return "Commander isn't reading keys"
	case r.at.IsZero():
		return "Commander saw no press of it"
	case r.isDown(r.last):
		return fmt.Sprintf("%s reported the press %v ago and no release since", r.last, span(now, r.at))
	}
	return fmt.Sprintf("%s reported the release %v ago", r.last, span(now, r.release))
}

func (h *Held) known(i int, now time.Time) string {
	r := h.reports[i]
	if heldKeys[i].function {
		return h.reported(r, now) + h.inFront(i, now)
	}
	var s string
	switch {
	case h.reading.IsZero():
		s = "Commander isn't reading the KB7's keys"
	case r.isDown(kb7):
		s = fmt.Sprintf("the KB7 reported the press %v ago and no release since", span(now, r.kb7Press))
	case !r.kb7Release.IsZero():
		s = fmt.Sprintf("the KB7 reported the release %v ago", span(now, r.kb7Release))
	default:
		s = fmt.Sprintf("the KB7 hasn't reported this key in the last %v", span(now, h.reading))
	}
	switch {
	case r.at.IsZero():
		s += "; Commander saw no press of it"
	case r.last != kb7 || !r.isDown(kb7) || h.reading.IsZero():
		from := r.last.String()
		if r.last == program {
			from += ","
		}
		s += fmt.Sprintf("; the last press came from %s %v ago", from, span(now, r.at))
	}
	s += h.inFront(i, now)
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

func (h *Held) inFront(i int, now time.Time) string {
	o := h.holds[i]
	higherAt := h.higherAt
	if !o.up.IsZero() {
		higherAt = o.higherAt
	}
	if higherAt.IsZero() || o.since.Sub(higherAt) > time.Minute {
		return ""
	}
	when := "is in front now"
	if !higherAt.Equal(h.looked) {
		when = fmt.Sprintf("was in front until %v ago", span(now, higherAt))
	}
	return "; a program run as administrator " + when + ", so Commander may have missed keys"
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
	if ev.from != kb7 {
		if seen != nil && heldIndex(ev.Key) >= 0 {
			seen(ev)
		}
		return
	}
	if seen != nil {
		seen(ev)
	}
	select {
	case out <- ev:
	default:
	}
}
