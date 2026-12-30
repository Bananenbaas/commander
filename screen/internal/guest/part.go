// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"bufio"
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	releaseWait = 5 * time.Second
	stopWait    = time.Second
	endWait     = 2 * time.Second
	endAgain    = time.Hour
	lastWords   = 100 * time.Millisecond

	restartWindow = 10 * time.Minute
)

var restartAfter = []time.Duration{time.Second, 5 * time.Second, 30 * time.Second}

type Cause string

const (
	CauseMissing    Cause = "the file is missing"
	CauseChanged    Cause = "the file is another one"
	CauseRefused    Cause = "the system does not run the file"
	CauseNotStarted Cause = "it could not be started"
	CauseNoHello    Cause = "it did not answer hello"
	CauseBadHello   Cause = "it answered hello with an error"
	CauseOtherCopy  Cause = "another copy still runs"
	CauseProtocol   Cause = "it speaks another protocol"
	CauseEnded      Cause = "it ended"
	CauseHung       Cause = "it stopped answering"
)

func (c Cause) nothingRan() bool {
	return c == CauseMissing || c == CauseChanged || c == CauseRefused
}

type Now struct {
	Phase module.Phase
	Cause Cause
	Off   bool
}

type Options struct {
	Path     string
	SHA256   string
	Version  string
	Families []string
	Level    Level
	Clock    Clock
	Logf     func(format string, args ...any)
	Press    func(Use, Press)
	Release  func(unit Unit, why string)
	Event    func(Event)
	Keep     func(ctx context.Context, of Use, p Piece) error
	Changed  func(Now)

	args  []string
	start starter
}

type Program struct {
	o       Options
	keys    *holding
	log     *limited
	writing writing
	events  sync.Mutex

	mu        sync.Mutex
	now       Now
	life      *life
	conn      *conn
	ran       bool
	takenOver bool
	gen       Count
	used      map[Unit]*Instance
}

type life struct {
	asked sync.Once
	why   Why
	stop  chan struct{}
	again chan struct{}
	done  chan struct{}
}

func (l *life) stops() bool {
	select {
	case <-l.stop:
		return true
	default:
		return false
	}
}

func New(o Options) *Program {
	if o.Clock == nil {
		o.Clock = SystemClock{}
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	if o.Press == nil {
		o.Press = func(Use, Press) {}
	}
	if o.Release == nil {
		o.Release = func(Unit, string) {}
	}
	if o.Event == nil {
		o.Event = func(Event) {}
	}
	if o.Changed == nil {
		o.Changed = func(Now) {}
	}
	if o.Level == "" {
		o.Level = LevelInfo
	}
	if o.start == nil {
		o.start = startChild
	}
	p := &Program{o: o, now: Now{Phase: module.Stopped}, used: map[Unit]*Instance{}}
	p.log = &limited{clock: o.Clock, to: o.Logf, pace: pace{most: maxLogs}}
	p.keys = newHolding(o.Press, o.Release, p.log.logf)
	return p
}

func (p *Program) Now() Now {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.now
}

func (p *Program) Start() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.life != nil || p.takenOver {
		return
	}
	l := &life{stop: make(chan struct{}), again: make(chan struct{}, 1), done: make(chan struct{})}
	p.life = l
	panics.Go(func() { p.live(l) })
}

func (p *Program) Again() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.life == nil || p.takenOver {
		return
	}
	select {
	case p.life.again <- struct{}{}:
	default:
	}
}

func (p *Program) TakeOver() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.ran && p.now.Off && p.now.Cause.nothingRan() {
		p.takenOver = true
	}
	return p.takenOver
}

func (p *Program) Stop(why Why, wait time.Duration) bool {
	p.mu.Lock()
	l := p.life
	p.mu.Unlock()
	if l == nil {
		return true
	}
	l.asked.Do(func() {
		l.why = why
		close(l.stop)
	})
	return p.o.waitsFor(l.done, wait)
}

func (o Options) waitsFor(done <-chan struct{}, wait time.Duration) bool {
	due, stop := o.Clock.Timer(wait)
	defer stop()
	select {
	case <-done:
		return true
	case <-due:
	}
	select {
	case <-done:
		return true
	default:
		return false
	}
}

func (p *Program) set(n Now) {
	p.mu.Lock()
	changed := p.now != n
	p.now = n
	p.mu.Unlock()
	if changed {
		p.o.Changed(n)
	}
}

func (p *Program) live(l *life) {
	defer close(l.done)
	var restarts []time.Time
	var cause Cause
	for p.begin(cause) {
		cause = p.once(l)
		if l.stops() {
			break
		}
		p.o.Logf("devices: %s", cause)
		wait, off := time.Duration(0), true
		if !cause.nothingRan() {
			restarts, wait, off = nextRestart(restarts, p.o.Clock.Now())
		}
		if !p.waits(l, Now{Phase: module.Stopped, Cause: cause, Off: off}, wait) {
			break
		}
		if off {
			restarts = nil
		}
	}
	if l.stops() {
		p.set(Now{Phase: module.Stopped})
	}
	p.mu.Lock()
	p.life = nil
	p.mu.Unlock()
}

func (p *Program) begin(cause Cause) bool {
	n := Now{Phase: module.Starting, Cause: cause}
	p.mu.Lock()
	if p.takenOver {
		p.mu.Unlock()
		return false
	}
	p.now = n
	p.mu.Unlock()
	p.o.Changed(n)
	return true
}

func nextRestart(before []time.Time, now time.Time) (restarts []time.Time, wait time.Duration, off bool) {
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

func (p *Program) waits(l *life, n Now, wait time.Duration) bool {
	select {
	case <-l.again:
	default:
	}
	p.set(n)
	var due <-chan time.Time
	if !n.Off {
		timer, stop := p.o.Clock.Timer(wait)
		defer stop()
		due = timer
	}
	select {
	case <-due:
	case <-l.again:
	case <-l.stop:
		return false
	}
	return true
}

func (p *Program) once(l *life) Cause {
	proc, not := p.o.launch()
	if not != nil {
		p.o.Logf("devices: not started: %v", not)
		return not.cause
	}
	p.mu.Lock()
	p.ran = true
	p.mu.Unlock()
	o := connOptions{clock: p.o.Clock, logf: p.log.logf, lost: p.keys.lost, keep: p.o.Keep}
	var c *conn
	joined := make(chan struct{})
	o.event = func(e Event) {
		<-joined
		p.event(c, e)
	}
	c = connect(proc.in, proc.out, o)
	p.connected(c)
	close(joined)
	said := make(chan struct{})
	panics.Go(func() {
		defer close(said)
		p.readErrors(proc.err)
	})
	cause := p.greet(l, c)
	if cause == "" && !l.stops() {
		p.set(Now{Phase: module.Running})
		cause = p.watch(l, c)
	}
	if l.stops() {
		p.farewell(l.why, c)
	}
	p.keys.end()
	p.connected(nil)
	p.keys.end()
	p.finish(l, proc, said, cause)
	c.fail(errEnded)
	c.wait()
	<-said
	return cause
}

func (p *Program) finish(l *life, proc *process, said <-chan struct{}, cause Cause) {
	if cause == CauseEnded {
		due, stop := p.o.Clock.Timer(lastWords)
		select {
		case <-said:
		case <-due:
		}
		stop()
	}
	p.set(Now{Phase: module.Stopping, Cause: cause})
	if !proc.end(endWait) {
		p.o.Logf("devices: the program still runs %v after it was ended", endWait)
		p.set(Now{Phase: module.StillStopping, Cause: cause})
		p.stillThere()
		for !proc.end(endAgain) {
		}
	}
	p.o.Logf("devices: the program has ended: %v", proc.exit())
	proc.free()
	state := StateSilent
	if l.stops() {
		state = StateClosed
	}
	p.allClosed(state)
}

func (p *Program) connected(c *conn) {
	p.events.Lock()
	defer p.events.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.conn = c
}

func (p *Program) current() *conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.conn
}

func (p *Program) greet(l *life, c *conn) Cause {
	hello := p.asks(c, "hello", Use{}, Hello{Protocol: protocol, Log: p.o.Level, Families: p.o.Families}, 0)
	var r reply
	select {
	case r = <-hello:
	case <-l.stop:
		return ""
	}
	var f Fail
	switch {
	case r.err == nil:
	case errors.Is(r.err, errEnded):
		p.o.Logf("devices: the connection ended before hello: %v", c.why())
		return CauseEnded
	case errors.Is(r.err, errLate):
		return CauseNoHello
	case errors.As(r.err, &f) && f.Code == CodeOtherCopy:
		return CauseOtherCopy
	case errors.As(r.err, &f) && f.Code == CodeProtocol:
		return CauseProtocol
	default:
		p.o.Logf("devices: hello: %v", r.err)
		return CauseBadHello
	}
	w := r.got.(Welcome)
	if w.Protocol != protocol {
		return CauseProtocol
	}
	p.o.Logf("devices: version %q runs, with %q", w.Version, w.Families)
	return ""
}

type reply struct {
	got  any
	err  error
	sent time.Time
}

func (p *Program) asks(c *conn, name callName, of Use, args any, wait time.Duration) <-chan reply {
	out := make(chan reply, 1)
	sent := p.o.Clock.Now()
	await := c.send(name, of, args, wait)
	c.goes(func() {
		got, err := await()
		out <- reply{got, err, sent}
	})
	return out
}

func (p *Program) farewell(why Why, c *conn) {
	p.set(Now{Phase: module.Stopping})
	p.keys.stop()
	var open []<-chan reply
	for _, of := range p.inUse() {
		open = append(open, p.asks(c, "release", of, Nothing{}, releaseWait))
	}
	for _, r := range open {
		if r := <-r; r.err != nil {
			p.o.Logf("devices: %v", r.err)
		}
	}
	due, stop := p.o.Clock.Timer(stopWait)
	defer stop()
	stopped := p.asks(c, "stop", Use{}, Stop{why}, stopWait)
	c.closeInput()
	if r := <-stopped; r.err != nil {
		p.o.Logf("devices: %v", r.err)
	}
	select {
	case <-c.ended:
	case <-due:
	}
}

func (p *Program) readErrors(r io.Reader) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		p.log.logf("the program wrote %.300q", sc.Text())
	}
	io.Copy(io.Discard, r)
}

func (p *Program) event(from *conn, e Event) {
	p.events.Lock()
	defer p.events.Unlock()
	if p.current() != from {
		return
	}
	switch data := e.Data.(type) {
	case Log:
		p.log.logf("%s: %q", data.Level, data.Text)
		return
	case Health:
		p.log.logf("%d bytes, %d handles, %d threads", data.Memory, data.Handles, data.Threads)
		return
	case Fault:
		p.log.logf("the %s thread %s failed: %q", data.Thread, e.Unit, data.Detail)
	}
	ignored := p.keys.event(e)
	if _, isPress := e.Data.(Press); isPress || ignored || e.Unit == "" {
		return
	}
	p.toInstance(e)
	p.o.Event(e)
}

func (p *Program) Sleep() error {
	p.keys.sleep()
	_, err := p.ask("sleep", Use{}, Nothing{}, 0)
	return err
}

func (p *Program) ask(name callName, of Use, args any, wait time.Duration) (any, error) {
	c := p.current()
	if c == nil {
		return nil, errEnded
	}
	return p.askOf(c, name, of, args, wait)
}

func (p *Program) askOf(c *conn, name callName, of Use, args any, wait time.Duration) (any, error) {
	if wait == 0 {
		wait = calls[name].within
	}
	if name == "save" {
		p.writing.asked(p.o.Clock.Now(), wait)
	}
	return c.call(name, of, args, wait)
}
