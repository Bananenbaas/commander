// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/panics"
)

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
	Args     []string
	SHA256   string
	Version  string
	Families []string
	Level    Level
	Clock    Clock
	Logf     func(format string, args ...any)
	Press    func(Use, Press)
	Release  func(unit Unit, why string)
	Event    func(Event)
	Listed   func(run int, err error)
	Blamed   func(usb string)
	Keep     func(ctx context.Context, of Use, p Piece) error
	Changed  func(Now)

	start starter
}

func (o Options) filled() Options {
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
	if o.Listed == nil {
		o.Listed = func(int, error) {}
	}
	if o.Blamed == nil {
		o.Blamed = func(string) {}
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
	return o
}

const closeWait = 2 * time.Second

type Program struct {
	inbox chan happened
	over  chan struct{}
	quiet chan struct{}
	now   atomic.Pointer[Now]
}

type Instance struct {
	p      *Program
	of     Use
	report func(Status)
	status atomic.Pointer[Status]
}

func New(o Options) *Program {
	p := &Program{inbox: make(chan happened, waitingRoom), over: make(chan struct{}), quiet: make(chan struct{})}
	p.now.Store(&Now{Phase: module.Stopped})
	s := newShell(p, o.filled())
	panics.Go(s.live)
	return p
}

func (p *Program) tell(what happened) {
	select {
	case p.inbox <- what:
	case <-p.over:
	}
}

func (p *Program) asks(what func(caller) happened) reply {
	return p.asksUntil(context.Background(), what)
}

func (p *Program) asksUntil(ctx context.Context, what func(caller) happened) reply {
	who := make(caller, 1)
	p.tell(what(who))
	select {
	case r := <-who:
		return r
	case <-ctx.Done():
		return reply{err: ctx.Err()}
	case <-p.over:
	}
	select {
	case r := <-who:
		return r
	default:
		return reply{err: errEnded}
	}
}

func (p *Program) Now() Now { return *p.now.Load() }

func (p *Program) Start() { p.tell(startAsked{}) }

func (p *Program) Again() { p.tell(againAsked{}) }

func (p *Program) TakeOver() bool {
	r := p.asks(func(who caller) happened { return takeOverAsked{who} })
	return r.err == nil && r.got.(bool)
}

func (p *Program) Stop(why Why, wait time.Duration) bool {
	r := p.asks(func(who caller) happened { return stopAsked{who, why, wait} })
	return r.err != errStillThere
}

func (p *Program) Close() bool {
	if r := p.asks(func(who caller) happened { return closeAsked{who} }); r.err == errStillThere {
		return false
	}
	limit := time.NewTimer(closeWait)
	defer limit.Stop()
	select {
	case <-p.quiet:
		return true
	case <-limit.C:
		return false
	}
}

func (p *Program) Sleep() error {
	_, err := p.ask("sleep", Use{}, Nothing{}, 0)
	return err
}

func (p *Program) Wake() error {
	_, err := p.ask("wake", Use{}, Nothing{}, 0)
	return err
}

func (p *Program) ask(name callName, of Use, args any, wait time.Duration) (any, error) {
	r := p.asks(func(who caller) happened { return callAsked{who, name, of, args, wait} })
	return r.got, r.err
}

func (p *Program) DevicesChanged() { p.tell(listAsked{}) }

func (p *Program) Skip(numbers []string) { p.tell(skipAsked{numbers}) }

func (p *Program) Use(at Place, report func(Status)) (*Instance, error) {
	if report == nil {
		report = func(Status) {}
	}
	i := &Instance{p: p, report: report}
	i.status.Store(&Status{State: StateOpening})
	r := p.asks(func(who caller) happened { return useAsked{who, at, i} })
	if r.err != nil {
		return nil, r.err
	}
	i.of = r.got.(Use)
	return i, nil
}

func (i *Instance) Status() Status { return *i.status.Load() }

func (i *Instance) Reload() {}

func (i *Instance) Apply(ctx context.Context, w Wanted) error {
	return i.p.asksUntil(ctx, func(who caller) happened { return callAsked{who, "apply", i.of, w, 0} }).err
}

func (i *Instance) Stop(wait time.Duration) bool {
	r := i.p.asks(func(who caller) happened { return letGoAsked{who, i.of, wait} })
	return r.err != errStillThere
}
