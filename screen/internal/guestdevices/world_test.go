// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

type wrong string

type mood struct{ no, trouble, stops int }

type world struct {
	r     *rand.Rand
	c     *core
	mood  mood
	j     judge
	trace func(string, ...any)
	steps int

	now, wake, began time.Time

	plugged  map[uint16]int
	plugs    int
	hasFile  bool
	on       map[string]bool
	rows     map[string]bool
	switches bool
	asked    []string

	looks   int
	ends    int
	life    life
	why     guest.Cause
	retryAt time.Time
	crashes int
	run     int
	units   map[guest.Unit]connected
	last    int
	lists   int
	news    []happened
	badness
}

type life int

const (
	idle life = iota
	starting
	running
	waiting
	off
	ending
)

type connected struct {
	product uint16
	plug    int
}

const twin uint16 = 0xff22

var models = map[uint16]guest.Found{keyboard: theKeyboard, twin: theTwin(), mouse: theMouse, pad: thePad}

func theTwin() guest.Found {
	f := theKeyboard
	f.USB = fmt.Sprintf("1532:%04x", twin)
	return f
}

func newWorld(seed uint64) *world {
	r := rand.New(rand.NewPCG(seed, 11))
	pick := func(list ...int) int { return list[r.IntN(len(list))] }
	at := time.Unix(1_000_000, 0)
	w := &world{
		r: r, c: newCore("devices.exe"), now: at, began: at, trace: func(string, ...any) {},
		mood:    mood{no: pick(0, 3, 20), trouble: pick(0, 3, 15), stops: pick(0, 0, 1)},
		plugged: map[uint16]int{}, on: map[string]bool{}, rows: map[string]bool{}, hasFile: pick(0, 1, 1, 1) == 1,
		units: map[guest.Unit]connected{}, j: newJudge(), badness: newBadness(pick),
	}
	return w
}

func (w *world) chance(percent int) bool { return w.r.IntN(100) < percent }

func (w *world) upTo(d time.Duration) time.Duration { return time.Duration(w.r.Int64N(int64(d) + 1)) }

func (w *world) feed(what happened) {
	w.steps++
	w.trace("%12v  %T%+v", w.now.Sub(w.began), what, what)
	w.judgeBefore(what)
	for _, d := range w.c.step(w.now, what) {
		w.trace("%12s    > %T %s%+v", "", d, text(d), d)
		w.judgeDeed(d)
		w.does(d)
	}
	w.judgeBlameAfter(what)
	if _, isTick := what.(tick); isTick && !w.wake.IsZero() && !w.wake.After(w.now) {
		w.finds("after the timer something is still due")
	}
	w.judgeAfter()
}

func (w *world) tells(what happened) { w.news = append(w.news, what) }

func (w *world) does(d deed) {
	switch d := d.(type) {
	case wakeAt:
		w.wake = d.at
	case look:
		w.looks++
	case start:
		if w.life == idle {
			w.starts()
		}
	case skip:
		w.skip = d.numbers
	case take:
		delete(w.links, d.id)
	case lose:
		delete(w.links, d.id)
	case again:
		w.startsAnew()
		if w.life == waiting || w.life == off {
			w.starts()
		}
	case list:
		if w.life != running {
			w.tells(listed{w.run, errNo})
			return
		}
		w.lists++
	case end:
		w.ends++
		w.breaks()
	case put:
		w.links[d.unit.ID] = d.at
		w.rows[d.unit.ID] = true
		if _, isKnown := w.on[d.unit.ID]; !isKnown {
			w.on[d.unit.ID] = w.chance(80)
		}
		w.switches = true
	}
}

func (w *world) starts() {
	w.life = starting
	w.run++
	w.tells(became{guest.Now{Phase: module.Starting}})
}

func (w *world) breaks() {
	clear(w.units)
	for ; w.lists > 0; w.lists-- {
		w.tells(listed{w.run, errNo})
	}
	if w.life != idle {
		w.life = ending
	}
}

func (w *world) dies(cause guest.Cause, who ...blamed) {
	w.breaks()
	w.tells(became{guest.Now{Phase: module.Stopping, Cause: cause}})
	w.why = cause
	w.crashes++
	w.life = waiting
	w.retryAt = w.now.Add(time.Second)
	if w.crashes > 3 || cause == guest.CauseMissing || cause == guest.CauseRefused {
		w.life, w.crashes = off, 0
	}
	if len(who) == 0 {
		w.nameless++
	}
	for _, b := range who {
		w.tells(b)
	}
	w.tells(became{guest.Now{Phase: module.Stopped, Cause: cause, Off: w.life == off}})
}

func (w *world) programGoes() bool {
	switch w.life {
	case starting:
		switch {
		case !w.hasFile:
			w.dies(guest.CauseMissing)
		case w.chance(w.mood.no):
			w.dies([]guest.Cause{guest.CauseRefused, guest.CauseNoHello, guest.CauseOtherCopy}[w.r.IntN(3)])
		default:
			w.life, w.last = running, 0
			w.tells(became{guest.Now{Phase: module.Running}})
			if !w.listEndsIt() {
				w.makesAList()
			}
		}
	case running:
		if w.lists == 0 {
			return false
		}
		if w.listEndsIt() {
			return true
		}
		w.lists--
		if w.chance(w.mood.no) {
			w.tells(listed{w.run, errNo})
			return true
		}
		w.makesAList()
		w.tells(listed{w.run, nil})
	case waiting:
		if w.retryAt.After(w.now) {
			return false
		}
		w.starts()
	default:
		return false
	}
	return true
}

func (w *world) makesAList() {
	for _, unit := range slices.Sorted(maps.Keys(w.units)) {
		if one := w.units[unit]; w.plugged[one.product] != one.plug || slices.Contains(w.skip, numberText(one.product)) {
			delete(w.units, unit)
			w.tells(gone{guest.Place{Run: w.run, Unit: unit}})
		}
	}
	for _, product := range slices.Sorted(maps.Keys(w.plugged)) {
		one := connected{product, w.plugged[product]}
		f, isKnown := models[product]
		if !isKnown || slices.Contains(w.skip, numberText(product)) || slices.Contains(slices.Collect(maps.Values(w.units)), one) {
			continue
		}
		w.last++
		unit := guest.Unit(fmt.Sprintf("u%d", w.last))
		w.units[unit] = one
		w.tells(found{guest.Place{Run: w.run, Unit: unit}, f})
	}
}

func (w *world) newsGoes() bool {
	if len(w.news) == 0 {
		return false
	}
	what := w.news[0]
	w.news = w.news[1:]
	w.feed(what)
	return true
}

func (w *world) looked() bool {
	if w.looks == 0 {
		return false
	}
	w.looks--
	if w.chance(w.mood.no) {
		w.feed(plugged{nil, errNo})
		return true
	}
	var l []device.Plugged
	for _, n := range slices.Sorted(maps.Keys(w.plugged)) {
		l = append(l, device.Plugged{Vendor: 0x1532, Product: n})
	}
	w.feed(plugged{l, nil})
	return true
}

func (w *world) switchGoes() bool {
	if !w.switches {
		return false
	}
	w.switches = false
	on := map[string]bool{}
	for id := range w.rows {
		on[id] = w.on[id]
	}
	w.feed(switched{on})
	return true
}

func (w *world) endGoes() bool {
	if w.ends == 0 {
		return false
	}
	w.ends--
	if w.life == ending && w.chance(w.mood.no) {
		w.feed(stopEnded{false})
		return true
	}
	if w.life != idle {
		w.life = idle
		w.startsAnew()
		w.tells(became{guest.Now{Phase: module.Stopped}})
	}
	w.feed(stopEnded{true})
	return true
}

func (w *world) timePasses() {
	d := w.upTo(100 * time.Millisecond)
	switch n := w.r.IntN(10); {
	case n < 5 && w.wake.After(w.now):
		d = w.wake.Sub(w.now)
	case n < 6:
		d = w.upTo(90 * time.Second)
	}
	if !w.wake.IsZero() {
		d = min(d, max(0, w.wake.Sub(w.now)))
	}
	w.now = w.now.Add(d)
	if !w.wake.IsZero() && !w.wake.After(w.now) {
		w.feed(tick{})
	}
}

func (w *world) userActs() {
	switch n := w.r.IntN(100); {
	case n < 45:
		products := []uint16{keyboard, twin, mouse, pad, headset}
		product := products[w.r.IntN(len(products))]
		if _, there := w.plugged[product]; there {
			delete(w.plugged, product)
		} else {
			w.plugs++
			w.plugged[product] = w.plugs
		}
		w.feed(pluggedChanged{})
	case n < 55:
		w.feed(pluggedChanged{})
	case n < 75:
		for _, id := range slices.Sorted(maps.Keys(w.rows)) {
			if w.chance(50) {
				w.on[id] = !w.on[id]
				w.switches = true
			}
		}
	case n < 80:
		w.hasFile = w.chance(70)
	case n < 86:
		w.hasFile = true
		w.feed(fileThere{})
	case n < 92 && !w.j.paused:
		w.feed(pauseAsked{})
	case n < 98 && w.j.paused:
		w.feed(resumed{})
	case n < 98+w.mood.stops:
		w.feed(stopAsked{})
	}
}

func (w *world) moves() {
	if w.chance(2) {
		w.somethingBreaksOrHeals()
	}
	for range 8 {
		did := false
		switch n := w.r.IntN(100); {
		case n < 25:
			w.timePasses()
			did = true
		case n < 50:
			did = w.newsGoes()
		case n < 62:
			did = w.programGoes()
		case n < 72:
			did = w.looked()
		case n < 78:
			did = w.switchGoes()
		case n < 84:
			did = w.endGoes()
		case n < 92:
			w.userActs()
			did = true
		case n < 95:
			did = w.deviceGoes()
		case w.chance(w.mood.trouble) && w.life == running:
			w.somebodyEndsIt()
			did = true
		}
		if did {
			return
		}
	}
	w.timePasses()
}

func (w *world) quietly(most time.Duration) {
	for end := w.now.Add(most); w.now.Before(end); {
		if w.newsGoes() || w.programGoes() || w.looked() || w.switchGoes() || w.endGoes() || w.deviceGoes() {
			continue
		}
		next := end
		for _, at := range []time.Time{w.wake, w.retryAt} {
			if at.After(w.now) && at.Before(next) {
				next = at
			}
		}
		w.now = next
		if !w.wake.IsZero() && !w.wake.After(w.now) {
			w.feed(tick{})
		}
	}
}

func (w *world) plays(moves int) (problem string) {
	defer func() {
		switch p := recover().(type) {
		case nil:
		case wrong:
			problem = string(p)
		default:
			panic(p)
		}
	}()
	for _, id := range []string{keyboardID, mouseID, padID} {
		if w.chance(30) {
			w.rows[id], w.on[id] = true, w.chance(70)
		}
	}
	if w.chance(60) {
		w.plugs++
		w.plugged[[]uint16{keyboard, twin, mouse, pad, headset}[w.r.IntN(5)]] = w.plugs
	}
	var units []known
	for _, id := range slices.Sorted(maps.Keys(w.rows)) {
		units = append(units, known{id, w.on[id]})
	}
	w.feed(begun{units})
	for range moves {
		w.moves()
	}
	w.mood = mood{}
	w.quietly(5 * time.Minute)
	w.judgeQuiet()
	return ""
}
