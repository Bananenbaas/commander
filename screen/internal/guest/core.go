// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	restartWindow    = 10 * time.Minute
	overslept        = 5 * time.Second
	oversleptInWrite = 2 * time.Second
)

var restartAfter = []time.Duration{time.Second, 5 * time.Second, 30 * time.Second}

var errStillThere = errors.New("it is still there")

type setup struct {
	level    Level
	families []string
	keeps    bool
	encode   func(message, side) ([]byte, error)
}

type life int

const (
	idle life = iota
	lives
	waits
	off
)

type core struct {
	o     setup
	now   time.Time
	deeds []deed
	wakes time.Time

	life      life
	says      Now
	cause     Cause
	again     time.Time
	restarts  []time.Time
	skip      []string
	runs      runNo
	run       *run
	stops     []waiter
	ran       bool
	takenOver bool
	over      bool

	gen   Count
	keys  holding
	asked int
	told  int
	logs  pace
	left  int
}

type waiter struct {
	who caller
	due time.Time
}

func newCore(o setup) *core {
	c := &core{o: o, says: Now{Phase: module.Stopped}, logs: pace{most: maxLogs}}
	c.keys = newHolding(&c.deeds)
	return c
}

func (c *core) step(now time.Time, what happened) []deed {
	c.now, c.deeds = later(c.now, now), c.deeds[:0]
	slept := c.oversleeps()
	c.handle(what)
	at := c.next().at
	if !at.IsZero() {
		at = later(at, c.now)
	}
	if slept || !at.Equal(c.wakes) {
		c.wakes = at
		c.do(wakeAt{at})
	}
	return c.deeds
}

func (c *core) oversleeps() bool {
	if c.run == nil || c.wakes.IsZero() {
		return false
	}
	slept, unseen := c.now.Sub(c.wakes), overslept
	if c.run.writes.until(true).After(c.wakes) {
		unseen = oversleptInWrite
	}
	if slept <= unseen {
		return false
	}
	c.run.ping.late, c.run.ping.heard, c.run.unsentAt = 0, c.now, c.now
	c.run.line.asksAgain(c.run.ping.id, c.now)
	c.run.writes.oversleeps(slept, c.now, c.run.line.last)
	c.keys.letGoOfWhatIsDown("the PC slept")
	return true
}

func (c *core) do(d deed) { c.deeds = append(c.deeds, d) }

func (c *core) answers(who caller, got any, err error) {
	if who != nil {
		c.do(answerTo{who, reply{got, err}})
	}
}

type job struct {
	at  time.Time
	do  func(*core, int)
	arg int
}

func (j *job) offer(at time.Time, do func(*core, int), arg int) {
	if !at.IsZero() && (j.do == nil || at.Before(j.at)) {
		*j = job{at, do, arg}
	}
}

func (c *core) next() job {
	var j job
	if c.life == waits {
		j.offer(c.again, (*core).triesAgain, 0)
	}
	for i := range c.stops {
		j.offer(c.stops[i].due, (*core).stopIsLate, i)
	}
	if c.run != nil {
		c.nextInRun(&j)
	}
	return j
}

func (c *core) handle(what happened) {
	switch w := what.(type) {
	case tick:
		for j := c.next(); j.do != nil && !j.at.After(c.now); j = c.next() {
			j.do(c, j.arg)
		}
	case keysTold:
		c.told = max(c.told, w.n)
		c.sleepersGo()
	case startAsked:
		if c.life == idle {
			c.begins()
		}
	case againAsked:
		c.restarts = nil
		if c.life == waits || c.life == off {
			c.begins()
		}
	case takeOverAsked:
		if !c.ran && c.says.Off && c.says.Cause.nothingRan() {
			c.takenOver = true
		}
		c.answers(w.who, c.takenOver, nil)
	case stopAsked:
		c.stop(w)
	case closeAsked:
		c.closes(w.who)
	case useAsked:
		c.use(w)
	case listAsked:
		c.lists()
	case skipAsked:
		c.skip = w.numbers
	case letGoAsked:
		c.letGo(w)
	case callAsked:
		c.calls(w)
	case interface{ number() runNo }:
		if c.run != nil && c.run.n == w.number() {
			c.inRun(what)
		}
	}
}

func (c *core) closes(who caller) {
	if c.life != idle {
		c.answers(who, nil, errStillThere)
		return
	}
	c.over = true
	c.answers(who, nil, nil)
	c.do(quit{})
}

func (c *core) becomes(n Now) {
	if c.says != n {
		c.says = n
		c.do(tellNow{n})
	}
}

func (c *core) triesAgain(int) { c.begins() }

func (c *core) begins() {
	if c.takenOver || c.over {
		return
	}
	c.life = lives
	c.runs++
	c.run = newRun(c.runs, c.now)
	c.keys = newHolding(&c.deeds)
	c.becomes(Now{Phase: module.Starting, Cause: c.cause})
	c.do(checkFile{inRun{c.runs}})
}

func (c *core) stop(w stopAsked) {
	if c.life == idle {
		c.answers(w.who, nil, nil)
		return
	}
	c.stops = append(c.stops, waiter{w.who, c.now.Add(w.wait)})
	if c.run == nil {
		c.stopped()
		return
	}
	c.stopRun(w.why)
}

func (c *core) stopIsLate(i int) {
	who := c.stops[i].who
	c.stops = append(c.stops[:i], c.stops[i+1:]...)
	c.answers(who, nil, errStillThere)
}

func (c *core) stopped() {
	c.life, c.cause, c.restarts = idle, "", nil
	c.becomes(Now{Phase: module.Stopped})
	for _, w := range c.stops {
		c.answers(w.who, nil, nil)
	}
	c.stops = nil
}

func (c *core) finishes(cause Cause) {
	stop := c.run.stop
	blamed := c.run.blames()
	c.run = nil
	if stop {
		c.stopped()
		return
	}
	c.note("devices: %s", cause)
	c.cause, c.life = cause, off
	if !cause.nothingRan() {
		restarts, wait, never := nextRestart(c.restarts, c.now)
		if c.restarts = restarts; !never {
			c.life, c.again = waits, c.now.Add(wait)
		}
	}
	if c.life == off {
		c.restarts = nil
	}
	if blamed != "" {
		c.do(tellBlamed{blamed})
	}
	c.becomes(Now{Phase: module.Stopped, Cause: cause, Off: c.life == off})
}

func nextRestart(before []time.Time, now time.Time) (restarts []time.Time, wait time.Duration, never bool) {
	for _, t := range before {
		if now.Sub(t) < restartWindow {
			restarts = append(restarts, t)
		}
	}
	if len(restarts) >= len(restartAfter) {
		return restarts, 0, true
	}
	return append(restarts, now), restartAfter[len(restarts)], false
}

func (c *core) note(format string, args ...any) { c.do(note{fmt.Sprintf(format, args...)}) }

func (c *core) limited(format string, args ...any) {
	if !c.logs.lets(c.now) {
		c.left++
		return
	}
	if c.left > 0 {
		c.note("devices: %d lines were left out", c.left)
		c.left = 0
	}
	c.note("devices: "+format, args...)
}
