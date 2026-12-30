// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	busyWait  = 100 * time.Millisecond
	maxUntold = 100
)

var ErrInUse = errors.New("the device is in use already")

type Instance struct {
	p      *Program
	c      *conn
	of     Use
	report func(Status)
	closed chan struct{}

	mu       sync.Mutex
	status   Status
	untold   []Status
	telling  bool
	stopping bool
	asking   bool
	over     bool
}

func (p *Program) Use(unit Unit, report func(Status)) (*Instance, error) {
	i, err := p.reserve(unit, report)
	if err != nil {
		return nil, err
	}
	return p.open(i)
}

func (p *Program) reserve(unit Unit, report func(Status)) (*Instance, error) {
	defer p.keys.tell()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.conn == nil {
		return nil, errEnded
	}
	if p.used[unit] != nil {
		return nil, fmt.Errorf("%s: %w", unit, ErrInUse)
	}
	of := Use{unit, p.gen + 1}
	if !p.keys.take(of) {
		return nil, failure(CodeNotConnected, string(unit))
	}
	if report == nil {
		report = func(Status) {}
	}
	p.gen++
	i := &Instance{p: p, c: p.conn, of: of, report: report, closed: make(chan struct{})}
	p.used[unit] = i
	return i, nil
}

func (p *Program) open(i *Instance) (*Instance, error) {
	i.set(Status{State: StateOpening})
	_, err := i.c.call("use", i.of, Nothing{}, 0)
	if err == nil {
		return i, nil
	}
	if errors.Is(err, errLate) && !errors.Is(err, errUnsent) {
		p.o.Logf("devices: %s: %v", i.of.Unit, err)
		i.unanswered()
		return i, nil
	}
	p.keys.leave(i.of)
	i.close()
	return nil, err
}

func (i *Instance) Status() Status {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.status
}

func (i *Instance) Reload() {}

func (i *Instance) set(s Status) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.setLocked(s)
}

func (i *Instance) unanswered() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.status.State == StateOpening {
		i.setLocked(Status{State: StateSilent})
	}
}

func (i *Instance) setLocked(s Status) {
	if i.over {
		return
	}
	i.status = s
	if i.untold = append(i.untold, s); len(i.untold) > maxUntold {
		i.untold = i.untold[1:]
	}
	if !i.telling {
		i.telling = true
		panics.Go(i.tell)
	}
}

func (i *Instance) tell() {
	for {
		i.mu.Lock()
		if len(i.untold) == 0 {
			i.telling = false
			i.mu.Unlock()
			return
		}
		s := i.untold[0]
		i.untold = i.untold[1:]
		i.mu.Unlock()
		i.report(s)
	}
}

func (i *Instance) says(s Status) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if !i.stopping || s.State == StateStopping || s.State == StateStillStopping {
		i.setLocked(s)
	}
}

func (i *Instance) Stop(wait time.Duration) bool {
	i.mu.Lock()
	first, asks := !i.stopping, !i.asking && !i.over
	i.stopping, i.asking = true, i.asking || asks
	if first {
		i.setLocked(Status{State: StateStopping})
	}
	i.mu.Unlock()
	i.p.keys.leave(i.of)
	if asks {
		panics.Go(i.letGo)
	}
	if i.p.o.waitsFor(i.closed, wait) {
		return true
	}
	i.set(Status{State: StateStillStopping})
	return false
}

func (i *Instance) letGo() {
	err := i.release()
	i.mu.Lock()
	i.asking = false
	i.mu.Unlock()
	if err != nil {
		i.p.o.Logf("devices: %s is still in use: %v", i.of.Unit, err)
	}
}

func (i *Instance) release() error {
	for {
		_, err := i.c.call("release", i.of, Nothing{}, 0)
		code := codeIn(err)
		switch {
		case err == nil, code == CodeNotConnected:
			i.close()
			return nil
		case !errors.Is(err, errUnsent) && code != CodeBusy && code != CodeTooLate:
			return err
		}
		if i.p.o.waitsFor(i.closed, busyWait) {
			return nil
		}
	}
}

func codeIn(err error) Code {
	var f Fail
	errors.As(err, &f)
	return f.Code
}

func (i *Instance) close() {
	i.p.mu.Lock()
	if i.p.used[i.of.Unit] == i {
		delete(i.p.used, i.of.Unit)
	}
	i.p.mu.Unlock()
	i.finish(StateClosed)
}

func (i *Instance) finish(state State) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.over {
		return
	}
	i.setLocked(Status{State: state})
	i.over = true
	close(i.closed)
}

func (p *Program) instance(from *conn, unit Unit, gen Count) *Instance {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := p.used[unit]
	if i == nil || i.c != from || gen != 0 && gen != i.of.Gen {
		return nil
	}
	return i
}

func (p *Program) toInstance(from *conn, e Event) {
	i := p.instance(from, e.Unit, e.Gen)
	if i == nil {
		return
	}
	switch data := e.Data.(type) {
	case Status:
		if data.State == StateClosed {
			i.close()
			return
		}
		i.says(data)
	case Nothing:
		i.close()
	}
}

func (p *Program) instances() []*Instance {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []*Instance
	for _, i := range p.used {
		out = append(out, i)
	}
	return out
}

func (p *Program) allClosed(state State) {
	list := p.instances()
	p.mu.Lock()
	clear(p.used)
	p.mu.Unlock()
	for _, i := range list {
		i.finish(state)
	}
}
