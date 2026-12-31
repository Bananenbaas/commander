// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

const busyWait = 100 * time.Millisecond

var ErrInUse = errors.New("the device is in use already")

type used struct {
	of       Use
	to       *Instance
	state    State
	stopping bool
	release  Count
	again    time.Time
	told     bool
	closes   bool
	stops    []waiter
}

func (r *run) usedBy(unit Unit, gen Count) *used {
	for _, u := range r.uses {
		if u.of.Unit == unit && (gen == 0 || gen == u.of.Gen) {
			return u
		}
	}
	return nil
}

func (r *run) releasing() bool {
	return slices.ContainsFunc(r.uses, func(u *used) bool { return u.release != 0 || !u.again.IsZero() || u.closes })
}

func (c *core) use(w useAsked) {
	r := c.run
	of := Use{w.at.Unit, c.gen + 1}
	var err error
	switch {
	case r == nil || !r.talks():
		err = errEnded
	case r.stop:
		err = failure(CodeStopping, "the program is told to stop")
	case int(r.n) != w.at.Run:
		err = failure(CodeNotConnected, fmt.Sprintf("%s of an earlier program", of.Unit))
	case r.usedBy(of.Unit, 0) != nil:
		err = fmt.Errorf("%s: %w", of.Unit, ErrInUse)
	case !c.keys.take(of):
		err = failure(CodeNotConnected, string(of.Unit))
	}
	if err != nil {
		c.answers(w.who, nil, err)
		return
	}
	c.gen++
	u := &used{of: of, to: w.to}
	r.uses = append(r.uses, u)
	c.becomesIn(u, Status{State: StateOpening})
	if _, err := c.ask(ask{name: "use", of: of, args: Nothing{}, who: w.who}); err != nil {
		c.closesUse(u, StateClosed)
		c.answers(w.who, nil, err)
	}
}

func (c *core) useAnswered(a asked, err error, refused bool) {
	u := c.run.usedBy(a.of.Unit, a.of.Gen)
	switch {
	case err == nil:
	case errors.Is(err, errEnded):
		c.answers(a.who, nil, err)
		return
	case errors.Is(err, errUnsent), refused:
		if u != nil {
			c.closesUse(u, StateClosed)
		}
		c.answers(a.who, nil, err)
		return
	default:
		c.note("devices: %s: %v", a.of.Unit, err)
		if u != nil && u.state == StateOpening {
			c.becomesIn(u, Status{State: StateSilent})
		}
	}
	c.answers(a.who, a.of, nil)
}

func (c *core) becomesIn(u *used, s Status) {
	u.state = s.State
	c.do(tellStatus{u.of.Unit, u.to, s})
}

func (c *core) usedStops(u *used) {
	if u.stopping {
		return
	}
	u.stopping = true
	if u.state != StateStillStopping {
		c.becomesIn(u, Status{State: StateStopping})
	}
}

func (c *core) letGo(w letGoAsked) {
	var u *used
	if c.run != nil {
		u = c.run.usedBy(w.of.Unit, w.of.Gen)
	}
	if u == nil {
		c.answers(w.who, nil, nil)
		return
	}
	c.usedStops(u)
	c.keys.leave(u.of)
	u.stops = append(u.stops, waiter{w.who, c.now.Add(w.wait)})
	c.askRelease(u)
}

func (c *core) askRelease(u *used) {
	if u.release != 0 || !u.again.IsZero() {
		return
	}
	id, err := c.ask(ask{name: "release", of: u.of, args: Nothing{}})
	if u.release = id; err != nil {
		c.releaseAnswered(asked{of: u.of}, err)
	}
}

func (c *core) asksReleases() {
	for _, u := range c.run.uses {
		c.askRelease(u)
	}
}

func (c *core) releaseAnswered(a asked, err error) {
	u := c.run.usedBy(a.of.Unit, a.of.Gen)
	if u == nil {
		return
	}
	code := codeIn(err)
	refused := code == CodeBusy || code == CodeTooLate
	if refused && a.id != 0 {
		u.told, c.run.writes.limit = false, time.Time{}
	}
	switch {
	case err == nil, code == CodeNotConnected:
		c.closesUse(u, StateClosed)
		return
	case u.release != 0 && u.release != a.id:
		return
	case refused, errors.Is(err, errUnsent):
		u.again = c.now.Add(busyWait)
	default:
		c.note("devices: %s is still in use: %v", a.of.Unit, err)
		u.closes = errors.Is(err, errLate) || code == CodeNoAnswer
	}
	u.release = 0
}

func (c *core) nextUse(j *job) {
	for i, u := range c.run.uses {
		j.offer(u.again, (*core).releasesAgain, i)
		for k := range u.stops {
			j.offer(u.stops[k].due, (*core).letGoIsLate, i)
		}
	}
}

func (c *core) releasesAgain(i int) {
	u := c.run.uses[i]
	u.again = time.Time{}
	c.askRelease(u)
}

func (c *core) letGoIsLate(i int) {
	u := c.run.uses[i]
	late := func(w waiter) bool { return !w.due.After(c.now) }
	c.becomesIn(u, Status{State: StateStillStopping})
	for _, w := range u.stops {
		if late(w) {
			c.answers(w.who, nil, errStillThere)
		}
	}
	u.stops = slices.DeleteFunc(u.stops, late)
}

func (c *core) closesUse(u *used, state State) {
	r := c.run
	c.keys.leave(u.of)
	r.uses = slices.DeleteFunc(r.uses, func(other *used) bool { return other == u })
	if u.stopping {
		state = StateClosed
	}
	c.becomesIn(u, Status{State: state})
	for _, w := range u.stops {
		c.answers(w.who, nil, nil)
	}
}

func (c *core) event(e Event) {
	ignored, text := c.keys.follow(e)
	if text != "" {
		c.limited("%s", text)
	}
	switch data := e.Data.(type) {
	case Log:
		c.limited("%s: %q", data.Level, data.Text)
	case Health:
		c.limited("%d bytes, %d handles, %d threads", data.Memory, data.Handles, data.Threads)
	case Fault:
		c.limited("the %s thread %s failed: %q", data.Thread, e.Unit, data.Detail)
	}
	if _, isPress := e.Data.(Press); isPress || ignored || e.Unit == "" {
		return
	}
	if s, ok := e.Data.(Status); ok && (s.State == StateReady || s.State == StateClosed) {
		c.run.writes.isBack(e.Use)
	}
	c.tellsUse(e)
	e.Run = int(c.run.n)
	c.do(tellEvent{e})
}

func (c *core) tellsUse(e Event) {
	u := c.run.usedBy(e.Unit, e.Gen)
	if u == nil {
		return
	}
	switch data := e.Data.(type) {
	case Status:
		switch {
		case data.State == StateClosed:
			c.closesUse(u, StateClosed)
		case !u.stopping || data.State == StateStopping || data.State == StateStillStopping:
			c.becomesIn(u, data)
		}
	case Nothing:
		c.closesUse(u, StateClosed)
	}
}

func codeIn(err error) Code {
	var f Fail
	errors.As(err, &f)
	return f.Code
}
