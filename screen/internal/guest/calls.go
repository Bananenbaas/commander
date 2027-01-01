// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

const maxQueue = 1024

var (
	errLate    = errors.New("no answer in time")
	errUnsent  = fmt.Errorf("%w, and it was never sent", errLate)
	errEnded   = errors.New("the connection has ended")
	errFull    = fmt.Errorf("the queue is full: %w", failure(CodeBusy, "the program doesn't read"))
	errFaulted = failure(CodeFailed, "a thread of the program failed")
)

type line struct {
	last     Count
	open     []asked
	late     []asked
	queue    []outgoing
	writing  bool
	out      Count
	closing  bool
	sleepers []sleeper
}

type ask struct {
	name callName
	of   Use
	args any
	wait time.Duration
	who  caller
}

type asked struct {
	id   Count
	name callName
	of   Use
	who  caller
	wait time.Duration
	due  time.Time
	sent bool
}

type outgoing struct {
	id    Count
	m     message
	line  []byte
	close bool
	final bool
}

type sleeper struct {
	who   caller
	due   time.Time
	fence int
}

func (a asked) matters() bool {
	return slices.Contains([]callName{"ping", "use", "release", "save", "sleep", "wake"}, a.name)
}

func (l *line) opened(unit Unit) (n int) {
	for _, a := range l.open {
		if a.of.Unit == unit {
			n++
		}
	}
	for _, a := range l.late {
		if a.of.Unit == unit && a.name == "save" {
			n++
		}
	}
	return n
}

func (l *line) forgetsSaves(before Count) {
	l.late = slices.DeleteFunc(l.late, func(a asked) bool { return a.name == "save" && a.id < before })
}

func (l *line) asksAgain(id Count, now time.Time) {
	for i := range l.open {
		if a := &l.open[i]; a.id == id {
			a.due = now.Add(a.wait)
		}
	}
}

func (l *line) take(id Count) (a asked, inTime, known bool) {
	same := func(a asked) bool { return a.id == id }
	if i := slices.IndexFunc(l.open, same); i >= 0 {
		a = l.open[i]
		l.open = slices.Delete(l.open, i, i+1)
		return a, true, true
	}
	if i := slices.IndexFunc(l.late, same); i >= 0 {
		a = l.late[i]
		l.late = slices.Delete(l.late, i, i+1)
		return a, false, true
	}
	return a, false, false
}

func (c *core) calls(w callAsked) {
	a := ask{w.name, w.of, w.args, w.wait, w.who}
	if c.run == nil || !c.run.talks() {
		c.answers(w.who, nil, fmt.Errorf("%s: %w", w.name, errEnded))
		return
	}
	switch w.name {
	case "apply":
		if c.run.usedBy(a.of.Unit, a.of.Gen) == nil {
			c.answers(w.who, nil, failure(CodeNotConnected, string(a.of.Unit)))
			return
		}
	case "sleep":
		c.sleeps(a)
		return
	case "wake":
		c.sleepersEnd(errUnsent)
	}
	if _, err := c.ask(a); err != nil {
		c.answers(w.who, nil, err)
	}
}

func (c *core) lists() {
	err := error(errEnded)
	if c.run != nil && c.run.talks() {
		if _, err = c.ask(ask{name: "devices_changed", args: Changed{c.skip}}); err == nil {
			return
		}
	} else {
		err = fmt.Errorf("devices_changed: %w", err)
	}
	c.do(tellListed{int(c.runs), err})
}

func (c *core) mayAsk(a ask) error {
	r := c.run
	switch {
	case !r.sends() || r.line.closing:
		return errEnded
	case a.name == "save" && r.writes.ends:
		return failure(CodeStopping, "the program is told to stop")
	case a.name == "save" && r.faulted:
		return errFaulted
	case a.name == "save" && r.ping.late >= lateMost:
		return failure(CodeBusy, "the program is late")
	case a.of.Unit != "" && a.name != "release" && r.line.opened(a.of.Unit) >= maxOpenCalls-1:
		return failure(CodeBusy, fmt.Sprintf("%d calls of %s are open", maxOpenCalls-1, a.of.Unit))
	case len(r.line.queue) >= maxQueue:
		return errFull
	}
	return nil
}

func (c *core) ask(a ask) (Count, error) {
	l := &c.run.line
	if a.wait == 0 {
		a.wait = calls[a.name].within
	}
	id := l.last + 1
	m := call{id, a.name, a.of, within(a.wait.Milliseconds()), a.args}
	err := c.mayAsk(a)
	var text []byte
	if err == nil {
		text, err = c.o.encode(m, fromGo)
	}
	if err != nil {
		return 0, fmt.Errorf("%s: %w", a.name, err)
	}
	l.last = id
	l.open = append(l.open, asked{id: id, name: a.name, of: a.of, who: a.who, wait: a.wait, due: c.now.Add(a.wait)})
	c.queues(outgoing{id: id, m: m, line: text, final: a.name == "stop"})
	return id, nil
}

func (c *core) queues(o outgoing) {
	c.run.line.queue = append(c.run.line.queue, o)
	c.writes()
}

func (c *core) writes() {
	r := c.run
	l := &r.line
	if !r.sends() || l.writing || len(l.queue) == 0 {
		return
	}
	o := l.queue[0]
	if o.final && r.until().After(c.now) {
		if !o.close {
			c.takesStopBack(o.id)
		}
		return
	}
	l.queue = slices.Delete(l.queue, 0, 1)
	l.writing, l.out = true, 0
	if o.close {
		c.do(closeInput{inRun{r.n}})
		return
	}
	if i := slices.IndexFunc(l.open, func(a asked) bool { return a.id == o.id }); i >= 0 {
		l.out = o.id
		l.open[i].sent = true
		switch a := l.open[i]; {
		case a.name == "save":
			r.writes.begins(a.id, c.now, a.wait)
		case a.name == "release":
			if u := r.usedBy(a.of.Unit, a.of.Gen); u != nil {
				r.writes.releases(a.id, u.told)
				u.told = true
			}
		}
	}
	c.do(writeLine{inRun{r.n}, l.out, o.m, o.line})
}

func (c *core) isWritten(err error) {
	r := c.run
	r.writes.isWritten(r.line.out, c.now)
	c.saysThatItWaits()
	r.line.writing = false
	if err != nil {
		c.sendsNoMore(err)
		return
	}
	c.writes()
}

func (l *line) holdsTheEnd() bool { return !l.writing && len(l.queue) > 0 && l.queue[0].final }

func (c *core) goesOn(int) { c.writes() }

func (c *core) takesStopBack(id Count) {
	l := &c.run.line
	l.take(id)
	l.queue, l.closing = nil, false
	c.run.enters(quieting, c.now)
	c.asksReleases()
}

func (c *core) closesInput() {
	c.run.line.closing = true
	c.queues(outgoing{close: true, final: true})
}

func (c *core) nextCall(j *job) {
	l := &c.run.line
	for i := range l.open {
		j.offer(l.open[i].due, (*core).callIsLate, i)
	}
	for i := range l.sleepers {
		j.offer(l.sleepers[i].due, (*core).sleeperIsLate, i)
	}
}

func (c *core) callIsLate(i int) {
	l := &c.run.line
	a := l.open[i]
	l.open = slices.Delete(l.open, i, i+1)
	if !a.sent {
		c.unqueues(a.id)
		c.concludes(a, nil, fmt.Errorf("%s: %w", a.name, errUnsent), nil)
		return
	}
	c.concludes(a, nil, fmt.Errorf("%s: %w", a.name, errLate), nil)
	c.remembers(a)
}

func (c *core) unqueues(id Count) {
	l := &c.run.line
	l.queue = slices.DeleteFunc(l.queue, func(o outgoing) bool { return o.id == id && !o.close })
}

func (c *core) remembers(a asked) {
	r := c.run
	if !a.matters() {
		return
	}
	a.who = nil
	r.line.late = append(r.line.late, a)
	if len(r.line.late) >= maxQueue && r.stage < ending {
		c.endBegins(CauseHung)
	}
}

func (c *core) dropSaves(why error) {
	l := &c.run.line
	for i := 0; i < len(l.open); {
		a := l.open[i]
		if a.name != "save" || a.sent {
			i++
			continue
		}
		l.open = slices.Delete(l.open, i, i+1)
		c.unqueues(a.id)
		c.answers(a.who, nil, fmt.Errorf("%s: %w", a.name, why))
	}
}

func (c *core) endCalls() {
	r := c.run
	l := &r.line
	l.queue = nil
	open := l.open
	l.open = nil
	for _, a := range open {
		c.concludes(a, nil, fmt.Errorf("%s: %w", a.name, errEnded), nil)
		if a.sent {
			c.remembers(a)
		}
	}
}

func (c *core) reads(w lineRead) {
	r := c.run
	if w.wrong != nil {
		c.keys.letGoOfWhatIsDown("a line can't be read")
		if !w.wrong.isError {
			c.replies(answer{id: w.wrong.id, fail: &w.wrong.fail})
		}
		c.limited("a line of the program can't be read: %q", w.wrong.Error())
		return
	}
	r.ping.heard = c.now
	switch m := w.m.(type) {
	case Event:
		if _, broke := m.Data.(Fault); broke && m.Unit == "" {
			c.faults()
		}
		if r.stage < ending {
			c.event(m)
		}
	case answer:
		c.answered(m)
	case call:
		c.serves(m)
	}
}

func (c *core) answered(m answer) {
	r := c.run
	a, inTime, known := r.line.take(m.id)
	if !known {
		r.writes.done(m.id)
		c.unasked(m)
		return
	}
	got, err := m.to(a.name)
	if saved, ok := got.(Saved); ok && saved.Outcome == OutcomeUnknown {
		r.writes.isUnknown(m.id, a.of)
	}
	r.writes.done(m.id)
	if alive, ok := got.(Alive); ok {
		r.writes.said(m.id, c.now, time.Duration(alive.CriticalMS)*time.Millisecond)
		if alive.CriticalMS == 0 {
			r.line.forgetsSaves(m.id)
		}
		c.saysThatItWaits()
	}
	if !inTime {
		c.limited("the answer to call %d came too late", m.id)
	}
	c.concludes(a, got, err, &m)
}

func (c *core) unasked(m answer) {
	switch {
	case m.id == 0:
		c.limited("the program refused a line: %q", m.fail.Error())
	case m.id <= c.run.line.last:
		c.limited("the answer to call %d came too late, or twice", m.id)
	default:
		c.limited("an answer to call %d, which nobody made", m.id)
	}
}

func (c *core) concludes(a asked, got any, err error, m *answer) {
	r := c.run
	switch a.name {
	case "hello":
		c.greeted(got, err)
	case "ping":
		if m != nil {
			r.ping.late = 0
			r.writes.heard(a.id, c.now)
		}
		if a.id != r.ping.id {
			break
		}
		if r.ping.id = 0; m == nil {
			c.pingIsLate()
		}
	case "sleep", "wake":
		if m != nil {
			c.keys.answered(a.id)
		}
	case "use":
		c.useAnswered(a, err, m != nil && m.fail != nil)
		return
	case "release":
		c.releaseAnswered(a, err)
	case "devices_changed":
		c.do(tellListed{int(r.n), err})
	case "stop":
		if err != nil {
			c.note("devices: %v", err)
		}
	}
	c.answers(a.who, got, err)
}

func (c *core) sleeps(a ask) {
	l := &c.run.line
	if a.wait == 0 {
		a.wait = calls[a.name].within
	}
	c.keys.sleeps()
	c.asked++
	c.do(tellWhenDone{c.asked})
	l.sleepers = append(l.sleepers, sleeper{a.who, c.now.Add(a.wait), c.asked})
}

func (c *core) sleepersGo() {
	if c.run == nil {
		return
	}
	l := &c.run.line
	for len(l.sleepers) > 0 && c.told >= l.sleepers[0].fence {
		s := l.sleepers[0]
		if l.sleepers = slices.Delete(l.sleepers, 0, 1); len(l.sleepers) == 0 {
			c.keys.rest.until = l.last + 1
		}
		wait := max(s.due.Sub(c.now), time.Millisecond)
		if _, err := c.ask(ask{name: "sleep", args: Nothing{}, wait: wait, who: s.who}); err != nil {
			c.answers(s.who, nil, err)
		}
	}
}

func (c *core) sleeperIsLate(i int) {
	l := &c.run.line
	who := l.sleepers[i].who
	l.sleepers = slices.Delete(l.sleepers, i, i+1)
	if len(l.sleepers) == 0 {
		c.keys.rest.until = l.last + 1
	}
	c.answers(who, nil, fmt.Errorf("sleep: %w", errUnsent))
}

func (c *core) sleepersEnd(err error) {
	l := &c.run.line
	if len(l.sleepers) == 0 {
		return
	}
	for _, s := range l.sleepers {
		c.answers(s.who, nil, fmt.Errorf("sleep: %w", err))
	}
	l.sleepers = nil
	c.keys.rest.until = l.last + 1
}

func (c *core) serves(m call) {
	r := c.run
	piece, ok := m.args.(Piece)
	switch {
	case !r.sends():
	case !ok || !c.o.keeps:
		c.replies(failed(m.id, failure(CodeNotAllowed, string(m.name)+" isn't possible now")))
	case r.theirs[m.of.Unit] >= maxOpenCalls:
		c.replies(failed(m.id, failure(CodeBusy, fmt.Sprintf("%d calls are open", maxOpenCalls))))
	default:
		r.theirs[m.of.Unit]++
		c.do(keepPiece{inRun{r.n}, m.id, m.of, piece})
	}
}

func (c *core) kept(w pieceKept) {
	r := c.run
	if r.theirs[w.of.Unit]--; r.theirs[w.of.Unit] == 0 {
		delete(r.theirs, w.of.Unit)
	}
	if w.err != nil {
		c.replies(failed(w.id, w.err))
		return
	}
	c.replies(answer{id: w.id, result: []byte("{}")})
}

func failed(id Count, err error) answer {
	var f Fail
	if !errors.As(err, &f) {
		f = failure(CodeFailed, err.Error())
	}
	return answer{id: id, fail: &f}
}

func (c *core) replies(a answer) {
	r := c.run
	if !r.sends() || r.line.closing {
		return
	}
	text, err := c.o.encode(a, fromGo)
	if err == nil && len(r.line.queue) >= maxQueue {
		err = errFull
	}
	if err != nil {
		c.limited("an answer to the program is lost: %v", err)
		return
	}
	c.queues(outgoing{m: a, line: text})
}
