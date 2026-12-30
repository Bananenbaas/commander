// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const busyWait = 100 * time.Millisecond

var ErrInUse = errors.New("the device is in use already")

type Instance struct {
	p      *Program
	c      *conn
	of     Use
	report func(Status)

	stopping sync.Once
	closed   chan struct{}

	mu     sync.Mutex
	over   bool
	status Status
}

func (p *Program) Use(unit Unit, report func(Status)) (*Instance, error) {
	i, err := p.reserve(unit, report)
	if err != nil {
		return nil, err
	}
	p.keys.use(i.of)
	i.set(Status{State: StateOpening})
	_, err = p.askOf(i.c, "use", i.of, Nothing{}, 0)
	if err == nil {
		return i, nil
	}
	if errors.Is(err, errLate) {
		p.o.Logf("devices: %s: %v", unit, err)
		i.set(Status{State: StateSilent})
		return i, nil
	}
	p.keys.leave(i.of)
	i.close()
	return nil, err
}

func (p *Program) reserve(unit Unit, report func(Status)) (*Instance, error) {
	known := p.keys.knows(unit)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.conn == nil {
		return nil, errEnded
	}
	if !known {
		return nil, failure(CodeNotConnected, string(unit))
	}
	if p.used[unit] != nil {
		return nil, fmt.Errorf("%s: %w", unit, ErrInUse)
	}
	if report == nil {
		report = func(Status) {}
	}
	p.gen++
	i := &Instance{p: p, c: p.conn, of: Use{unit, p.gen}, report: report, closed: make(chan struct{})}
	p.used[unit] = i
	return i, nil
}

func (i *Instance) Status() Status {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.status
}

func (i *Instance) Reload() {}

func (i *Instance) set(s Status) {
	i.mu.Lock()
	if i.over {
		i.mu.Unlock()
		return
	}
	i.status = s
	i.mu.Unlock()
	i.report(s)
}

func (i *Instance) Stop(wait time.Duration) bool {
	i.stopping.Do(func() {
		i.p.keys.leave(i.of)
		i.set(Status{State: StateStopping})
		panics.Go(i.letGo)
	})
	if i.p.o.waitsFor(i.closed, wait) {
		return true
	}
	i.set(Status{State: StateStillStopping})
	return false
}

func (i *Instance) letGo() {
	for {
		_, err := i.p.askOf(i.c, "release", i.of, Nothing{}, 0)
		var f Fail
		switch {
		case err == nil:
			i.close()
			return
		case errors.As(err, &f) && f.Code == CodeNotConnected:
			i.close()
			return
		case errors.As(err, &f) && f.Code == CodeBusy:
			if i.p.o.waitsFor(i.closed, busyWait) {
				return
			}
			continue
		}
		i.p.o.Logf("devices: %s is still in use: %v", i.of.Unit, err)
		return
	}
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
	i.set(Status{State: state})
	i.mu.Lock()
	defer i.mu.Unlock()
	if !i.over {
		i.over = true
		close(i.closed)
	}
}

func (p *Program) toInstance(e Event) {
	p.mu.Lock()
	i := p.used[e.Unit]
	p.mu.Unlock()
	if i == nil {
		return
	}
	switch data := e.Data.(type) {
	case Status:
		if data.State == StateClosed {
			i.close()
			return
		}
		i.set(data)
	case Nothing:
		i.close()
	}
}

func (p *Program) inUse() []Use {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []Use
	for _, i := range p.used {
		out = append(out, i.of)
	}
	return out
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

func (p *Program) stillThere() {
	for _, i := range p.instances() {
		i.set(Status{State: StateStillStopping})
	}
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
