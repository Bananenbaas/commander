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
	errLate  = errors.New("no answer in time")
	errEnded = errors.New("the connection has ended")
)

type connOptions struct {
	clock Clock
	logf  func(format string, args ...any)
	event func(Event)
	lost  func()
	keep  func(ctx context.Context, of Use, p Piece) error
}

type conn struct {
	o     connOptions
	in    io.WriteCloser
	queue chan outgoing
	ended chan struct{}
	ctx   context.Context
	end   context.CancelFunc
	work  sync.WaitGroup

	mu      sync.Mutex
	closing bool
	err     error
	last    Count
	waiting map[Count]*waiter
	open    map[Unit]int
	theirs  map[Unit]int
	heardAt time.Time
}

type outgoing struct {
	line  []byte
	call  Count
	close bool
}

type waiter struct {
	unit   Unit
	answer chan answer
}

func connect(in io.WriteCloser, out io.Reader, o connOptions) *conn {
	c := &conn{
		o: o, in: in, queue: make(chan outgoing, maxQueue), ended: make(chan struct{}),
		waiting: map[Count]*waiter{}, open: map[Unit]int{}, theirs: map[Unit]int{}, heardAt: o.clock.Now(),
	}
	c.ctx, c.end = context.WithCancel(context.Background())
	c.goes(func() { c.readAll(out) })
	c.goes(c.writeAll)
	return c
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
	defer c.mu.Unlock()
	if c.err == nil {
		c.err = err
		c.end()
		close(c.ended)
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

func (c *conn) call(name callName, of Use, args any, wait time.Duration) (any, error) {
	return c.send(name, of, args, wait)()
}

func (c *conn) send(name callName, of Use, args any, wait time.Duration) (await func() (any, error)) {
	if wait == 0 {
		wait = calls[name].within
	}
	due, stop := c.o.clock.Timer(wait)
	id, w, err := c.ask(name, of, args, wait)
	if err != nil {
		stop()
		return func() (any, error) { return nil, err }
	}
	return func() (any, error) {
		defer stop()
		return c.await(name, id, w, due)
	}
}

func (c *conn) await(name callName, id Count, w *waiter, due <-chan time.Time) (any, error) {
	err := errLate
	select {
	case a := <-w.answer:
		return a.to(name)
	case <-due:
	case <-c.ended:
		err = errEnded
	}
	c.take(id)
	select {
	case a := <-w.answer:
		return a.to(name)
	default:
		return nil, fmt.Errorf("%s: %w", name, err)
	}
}

func (c *conn) ask(name callName, of Use, args any, wait time.Duration) (Count, *waiter, error) {
	id, w, err := c.reserve(of.Unit)
	if err != nil {
		return 0, nil, fmt.Errorf("%s: %w", name, err)
	}
	line, err := write(call{id, name, of, within(wait.Milliseconds()), args}, fromGo)
	if err == nil {
		err = c.put(outgoing{line: line, call: id})
	}
	if err != nil {
		c.take(id)
		return 0, nil, fmt.Errorf("%s: %w", name, err)
	}
	return id, w, nil
}

func (c *conn) reserve(unit Unit) (Count, *waiter, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return 0, nil, errEnded
	}
	if unit != "" && c.open[unit] >= maxOpenCalls {
		return 0, nil, failure(CodeBusy, fmt.Sprintf("%d calls of %s are open", maxOpenCalls, unit))
	}
	c.last++
	w := &waiter{unit, make(chan answer, 1)}
	c.waiting[c.last] = w
	c.open[unit]++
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
		return failure(CodeBusy, "the program doesn't read")
	}
}

func (c *conn) take(id Count) *waiter {
	c.mu.Lock()
	defer c.mu.Unlock()
	w := c.waiting[id]
	if w != nil {
		delete(c.waiting, id)
		less(c.open, w.unit)
	}
	return w
}

func less(open map[Unit]int, unit Unit) {
	if open[unit]--; open[unit] == 0 {
		delete(open, unit)
	}
}

func (c *conn) isWaiting(id Count) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.waiting[id] != nil
}

func (c *conn) closeInput() {
	if err := c.put(outgoing{close: true}); err != nil && !errors.Is(err, errEnded) {
		c.o.logf("the input of the program stays open: %v", err)
	}
}

func (c *conn) writeAll() {
	defer c.in.Close()
	for {
		select {
		case o := <-c.queue:
			if o.close {
				return
			}
			if o.call != 0 && !c.isWaiting(o.call) {
				continue
			}
			if _, err := c.in.Write(o.line); err != nil {
				c.fail(fmt.Errorf("writing: %w", err))
				return
			}
		case <-c.ended:
			return
		}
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
	c.o.logf("a line of the program can't be read: %q", wrong.Error())
	if !wrong.isError {
		c.reply(answer{id: wrong.id, fail: &wrong.fail})
	}
}

func (c *conn) answered(a answer) {
	if w := c.take(a.id); w != nil {
		w.answer <- a
		return
	}
	c.mu.Lock()
	made := a.id <= c.last
	c.mu.Unlock()
	switch {
	case a.id == 0:
		c.o.logf("the program refused a line: %q", a.fail.Error())
	case made:
		c.o.logf("the answer to call %d came too late", a.id)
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
