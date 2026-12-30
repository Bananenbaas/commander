// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const maxQueue = 1024

var (
	errLate   = errors.New("no answer in time")
	errUnsent = fmt.Errorf("%w, and it was never sent", errLate)
	errEnded  = errors.New("the connection has ended")
	errFull   = fmt.Errorf("the queue is full: %w", failure(CodeBusy, "the program doesn't read"))
)

type connOptions struct {
	clock  Clock
	logf   func(format string, args ...any)
	event  func(Event)
	answer func(answered)
	lost   func()
	ended  func()
	keep   func(ctx context.Context, of Use, p Piece) error
}

type answered struct {
	id   Count
	name callName
	of   Use
	got  any
	err  error
}

type conn struct {
	o      connOptions
	in     io.WriteCloser
	queue  chan outgoing
	ended  chan struct{}
	ctx    context.Context
	end    context.CancelFunc
	work   sync.WaitGroup
	writes *writing

	asking sync.Mutex

	mu       sync.Mutex
	closing  bool
	leaving  bool
	doubtful bool
	err      error
	last     Count
	waiting  map[Count]*waiter
	givenUp  map[Count]*waiter
	open     map[Unit]int
	theirs   map[Unit]int
	heardAt  time.Time
}

type outgoing struct {
	line  []byte
	call  Count
	close bool
}

type waiter struct {
	name   callName
	of     Use
	wait   time.Duration
	sent   bool
	answer chan answered
}

func connect(in io.WriteCloser, out io.Reader, o connOptions) *conn {
	c := newConn(in, o)
	c.start(out)
	return c
}

func newConn(in io.WriteCloser, o connOptions) *conn {
	c := &conn{
		o: o, in: in, queue: make(chan outgoing, maxQueue), ended: make(chan struct{}), writes: newWriting(),
		waiting: map[Count]*waiter{}, givenUp: map[Count]*waiter{}, open: map[Unit]int{}, theirs: map[Unit]int{},
		heardAt: o.clock.Now(),
	}
	c.ctx, c.end = context.WithCancel(context.Background())
	return c
}

func (c *conn) start(out io.Reader) {
	c.goes(func() { c.readAll(out) })
	c.goes(c.writeAll)
}

func (c *conn) goes(f func()) {
	c.work.Add(1)
	panics.Go(func() {
		defer c.work.Done()
		f()
	})
}

func (c *conn) wait() { c.work.Wait() }

func (c *conn) fail(err error) {
	c.mu.Lock()
	first := c.err == nil
	if first {
		c.err = err
		c.end()
		close(c.ended)
	}
	c.mu.Unlock()
	if first && c.o.ended != nil {
		c.o.ended()
	}
}

func (c *conn) why() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *conn) heard() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.heardAt
}

func (c *conn) noMoreSaves() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.leaving = true
}

func (c *conn) doubt(doubtful bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.doubtful = doubtful
}

func (c *conn) noSave(name callName) error {
	switch {
	case name != "save":
		return nil
	case c.leaving:
		return failure(CodeStopping, "the program is told to stop")
	case c.doubtful:
		return failure(CodeBusy, "the program is late")
	}
	return nil
}

func (c *conn) call(name callName, of Use, args any, wait time.Duration) (any, error) {
	_, await := c.send(name, of, args, wait)
	return await()
}

func (c *conn) send(name callName, of Use, args any, wait time.Duration) (id Count, await func() (any, error)) {
	if wait == 0 {
		wait = calls[name].within
	}
	due, stop := c.o.clock.Timer(wait)
	id, w, err := c.ask(name, of, args, wait)
	if err != nil {
		stop()
		return id, func() (any, error) { return nil, err }
	}
	return id, func() (any, error) {
		defer stop()
		return c.await(id, w, due)
	}
}

func (c *conn) await(id Count, w *waiter, due <-chan time.Time) (any, error) {
	err := errLate
	select {
	case a := <-w.answer:
		return a.got, a.err
	case <-due:
	case <-c.ended:
		err = errEnded
	}
	given, sent := c.giveUp(id)
	if !given {
		a := <-w.answer
		return a.got, a.err
	}
	if !sent && err == errLate {
		err = errUnsent
	}
	return nil, fmt.Errorf("%s: %w", w.name, err)
}

func (c *conn) ask(name callName, of Use, args any, wait time.Duration) (Count, *waiter, error) {
	c.asking.Lock()
	defer c.asking.Unlock()
	id, w, err := c.reserve(name, of, wait)
	if err != nil {
		return id, nil, fmt.Errorf("%s: %w", name, err)
	}
	line, err := write(call{id, name, of, within(wait.Milliseconds()), args}, fromGo)
	if err == nil {
		err = c.put(outgoing{line: line, call: id})
	}
	if err != nil {
		c.take(id)
		return id, nil, fmt.Errorf("%s: %w", name, err)
	}
	return id, w, nil
}

func (c *conn) reserve(name callName, of Use, wait time.Duration) (Count, *waiter, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last++
	if c.err != nil {
		return c.last, nil, errEnded
	}
	if err := c.noSave(name); err != nil {
		return c.last, nil, err
	}
	if of.Unit != "" && c.open[of.Unit] >= maxOpenCalls {
		return c.last, nil, failure(CodeBusy, fmt.Sprintf("%d calls of %s are open", maxOpenCalls, of.Unit))
	}
	w := &waiter{name: name, of: of, wait: wait, answer: make(chan answered, 1)}
	c.waiting[c.last] = w
	c.open[of.Unit]++
	return c.last, w, nil
}

func (c *conn) put(o outgoing) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil || c.closing {
		return errEnded
	}
	select {
	case c.queue <- o:
		c.closing = o.close
		return nil
	default:
		return errFull
	}
}

func (c *conn) take(id Count) (w *waiter, inTime bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if w = c.takeLocked(id); w != nil {
		return w, true
	}
	w = c.givenUp[id]
	delete(c.givenUp, id)
	return w, false
}

func (c *conn) takeLocked(id Count) *waiter {
	w := c.waiting[id]
	if w != nil {
		delete(c.waiting, id)
		less(c.open, w.of.Unit)
	}
	return w
}

func (c *conn) giveUp(id Count) (given, sent bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	w := c.takeLocked(id)
	if w == nil || !w.sent {
		return w != nil, false
	}
	if len(c.givenUp) >= maxQueue {
		oldest := id
		for other := range c.givenUp {
			oldest = min(oldest, other)
		}
		delete(c.givenUp, oldest)
	}
	c.givenUp[id] = w
	return true, true
}

func less(open map[Unit]int, unit Unit) {
	if open[unit]--; open[unit] == 0 {
		delete(open, unit)
	}
}

func (c *conn) closeInput() {
	if err := c.put(outgoing{close: true}); err != nil && !errors.Is(err, errEnded) {
		c.o.logf("the input of the program stays open: %v", err)
	}
}

func (c *conn) writeAll() {
	for {
		select {
		case o := <-c.queue:
			if o.close {
				c.in.Close()
				return
			}
			if !c.goesOut(o) {
				continue
			}
			_, err := c.in.Write(o.line)
			c.isOut(o)
			if err != nil {
				c.fail(fmt.Errorf("writing: %w", err))
				return
			}
		case <-c.ended:
			return
		}
	}
}

func (c *conn) goesOut(o outgoing) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return false
	}
	if o.call == 0 {
		return true
	}
	w := c.waiting[o.call]
	if w == nil {
		return false
	}
	if err := c.noSave(w.name); err != nil {
		c.takeLocked(o.call)
		w.answer <- answered{o.call, w.name, w.of, nil, err}
		return false
	}
	w.sent = true
	c.protect(o.call, w)
	return true
}

func (c *conn) isOut(o outgoing) {
	c.mu.Lock()
	defer c.mu.Unlock()
	w := c.waiting[o.call]
	if w == nil {
		w = c.givenUp[o.call]
	}
	if w != nil {
		c.protect(o.call, w)
	}
}

func (c *conn) protect(id Count, w *waiter) {
	if w.name == "save" {
		c.writes.sent(id, c.o.clock.Now(), w.wait)
	}
}

func (c *conn) readAll(out io.Reader) {
	l := newLines(out)
	for {
		line, err := l.next()
		if errors.Is(err, errLineTooLong) {
			c.unreadable(&refused{fail: failure(CodeBadArgs, err.Error())})
			continue
		}
		if err != nil {
			c.fail(err)
			io.Copy(io.Discard, out)
			return
		}
		m, wrong := read(line, fromRust)
		if wrong != nil {
			c.unreadable(wrong)
			continue
		}
		c.mu.Lock()
		c.heardAt = c.o.clock.Now()
		c.mu.Unlock()
		switch m := m.(type) {
		case Event:
			if c.o.event != nil {
				c.o.event(m)
			}
		case answer:
			c.answered(m)
		case call:
			c.serve(m)
		}
	}
}

func (c *conn) unreadable(wrong *refused) {
	if c.o.lost != nil {
		c.o.lost()
	}
	if !wrong.isError {
		c.reply(answer{id: wrong.id, fail: &wrong.fail})
	}
	c.o.logf("a line of the program can't be read: %q", wrong.Error())
}

func (c *conn) answered(a answer) {
	w, inTime := c.take(a.id)
	if w == nil {
		c.unasked(a)
		return
	}
	got, err := a.to(w.name)
	all := answered{a.id, w.name, w.of, got, err}
	switch alive, isAlive := got.(Alive); {
	case w.name == "save":
		c.writes.done(a.id)
	case isAlive:
		c.writes.said(a.id, c.o.clock.Now(), time.Duration(alive.CriticalMS)*time.Millisecond)
	}
	if c.o.answer != nil {
		c.o.answer(all)
	}
	if inTime {
		w.answer <- all
		return
	}
	c.o.logf("the answer to call %d came too late", a.id)
}

func (c *conn) unasked(a answer) {
	c.mu.Lock()
	made := a.id <= c.last
	c.mu.Unlock()
	switch {
	case a.id == 0:
		c.o.logf("the program refused a line: %q", a.fail.Error())
	case made:
		c.o.logf("a second answer to call %d", a.id)
	default:
		c.o.logf("an answer to call %d, which nobody made", a.id)
	}
}

func (c *conn) serve(m call) {
	piece, ok := m.args.(Piece)
	if !ok || c.o.keep == nil {
		c.reply(failed(m.id, failure(CodeNotAllowed, string(m.name)+" isn't possible now")))
		return
	}
	c.mu.Lock()
	busy := c.theirs[m.of.Unit] >= maxOpenCalls
	if !busy {
		c.theirs[m.of.Unit]++
	}
	c.mu.Unlock()
	if busy {
		c.reply(failed(m.id, failure(CodeBusy, fmt.Sprintf("%d calls are open", maxOpenCalls))))
		return
	}
	c.goes(func() {
		err := c.o.keep(c.ctx, m.of, piece)
		c.mu.Lock()
		less(c.theirs, m.of.Unit)
		c.mu.Unlock()
		if err != nil {
			c.reply(failed(m.id, err))
			return
		}
		c.reply(answer{id: m.id, result: []byte("{}")})
	})
}

func failed(id Count, err error) answer {
	var f Fail
	if !errors.As(err, &f) {
		f = failure(CodeFailed, err.Error())
	}
	return answer{id: id, fail: &f}
}

func (c *conn) reply(a answer) {
	line, err := write(a, fromGo)
	if err == nil {
		err = c.put(outgoing{line: line})
	}
	if err != nil && !errors.Is(err, errEnded) {
		c.o.logf("an answer to the program is lost: %v", err)
	}
}
