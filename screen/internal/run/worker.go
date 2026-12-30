// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"context"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/panics"
)

type opKind int

const (
	opTap opKind = iota
	opHoldDown
	opHoldUp
	opRelease
)

type op struct {
	kind  opKind
	steps []action.Step
	press action.Press
	at    time.Time
	chord action.Chord
	what  string
	done  chan struct{}
}

type lane struct {
	do func(op)

	mu     sync.Mutex
	queue  []op
	closed bool

	wake   chan struct{}
	exited chan struct{}
}

func startLane(do func(op)) *lane {
	n := &lane{do: do, wake: make(chan struct{}, 1), exited: make(chan struct{})}
	panics.Go(n.run)
	return n
}

func (n *lane) add(o op) {
	o.at = time.Now()
	n.mu.Lock()
	closed := n.closed
	if !closed {
		n.queue = append(n.queue, o)
	}
	n.mu.Unlock()
	if closed {
		o.over()
		return
	}
	n.signal()
}

func (n *lane) close(last ...op) {
	n.mu.Lock()
	if !n.closed {
		n.queue, n.closed = last, true
	}
	n.mu.Unlock()
	n.signal()
}

func (n *lane) signal() {
	select {
	case n.wake <- struct{}{}:
	default:
	}
}

func (n *lane) next() (op, bool) {
	for {
		n.mu.Lock()
		if len(n.queue) > 0 {
			o := n.queue[0]
			n.queue[0] = op{}
			n.queue = n.queue[1:]
			n.mu.Unlock()
			return o, true
		}
		closed := n.closed
		n.mu.Unlock()
		if closed {
			return op{}, false
		}
		<-n.wake
	}
}

func (n *lane) run() {
	defer close(n.exited)
	for {
		o, ok := n.next()
		if !ok {
			return
		}
		n.do(o)
		o.over()
	}
}

func (o op) over() {
	if o.done != nil {
		close(o.done)
	}
}

type worker struct {
	exec *action.Executor
	logf func(string, ...any)
	ctx  context.Context
	end  context.CancelFunc

	macros *lane
	holds  *lane
}

func startWorker(ctx context.Context, e *action.Executor, logf func(string, ...any)) *worker {
	w := &worker{exec: e.Fresh(), logf: logf}
	w.ctx, w.end = context.WithCancel(ctx)
	w.macros, w.holds = startLane(w.do), startLane(w.do)
	context.AfterFunc(w.ctx, func() { defer panics.Log(); w.ask() })
	return w
}

func (w *worker) add(o op) {
	if o.kind == opTap {
		w.macros.add(o)
		return
	}
	w.holds.add(o)
}

func (w *worker) do(o op) {
	var err error
	switch o.kind {
	case opTap:
		o.press.Waited = time.Since(o.at)
		err = w.exec.Tap(w.ctx, o.steps, o.press)
	case opHoldDown:
		err = w.exec.HoldDown(o.what, o.chord)
	case opHoldUp:
		err = w.exec.HoldUp(o.what)
	case opRelease:
		err = w.exec.ReleaseAll()
	}
	if err != nil {
		w.logf("%s: %v", o.what, err)
	}
	if o.press.Report != nil {
		o.press.Report(err)
	}
}

func (w *worker) ask() {
	w.end()
	w.macros.close()
	w.holds.close(op{kind: opRelease, what: "releasing the held keys"})
}

func (w *worker) stop(timeout time.Duration) bool {
	w.ask()
	t := time.NewTimer(timeout)
	defer t.Stop()
	for _, n := range []*lane{w.holds, w.macros} {
		select {
		case <-n.exited:
		case <-t.C:
			return false
		}
	}
	return true
}

func (w *worker) gone() <-chan struct{} {
	done := make(chan struct{})
	panics.Go(func() {
		<-w.holds.exited
		<-w.macros.exited
		close(done)
	})
	return done
}
