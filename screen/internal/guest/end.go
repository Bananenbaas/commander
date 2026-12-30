// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	releaseWait = 5 * time.Second
	stopWait    = time.Second
	endWait     = 2 * time.Second
	endAgain    = time.Hour
	lastWords   = 100 * time.Millisecond
)

func (p *Program) end(l *life, c *conn, proc *process, said <-chan struct{}, cause Cause) {
	latest := p.o.Clock.Now().Add(writingMost)
	c.noMoreSaves()
	if l.stops() {
		p.farewell(l.why, c, latest)
	}
	p.keys.end(c)
	p.keys.wait()
	p.mu.Lock()
	p.conn = nil
	p.mu.Unlock()
	if cause == CauseEnded {
		p.o.Logf("devices: the connection ended: %v", c.why())
		due, stop := p.o.Clock.Timer(lastWords)
		select {
		case <-said:
		case <-due:
		}
		stop()
	}
	p.set(Now{Phase: module.Stopping, Cause: cause})
	p.letWrite(c, proc.over(), latest, func() { p.stillThere(cause) })
	if !proc.end(endWait) {
		p.o.Logf("devices: the program still runs %v after it was ended", endWait)
		p.stillThere(cause)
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
	c.fail(errEnded)
	c.in.Close()
	c.wait()
	<-said
}

func (p *Program) farewell(why Why, c *conn, latest time.Time) {
	p.keys.stop(c)
	p.set(Now{Phase: module.Stopping})
	p.letWrite(c, c.ended, latest, nil)
	var open []<-chan reply
	for _, i := range p.instances() {
		open = append(open, p.asks(c, "release", i.of, Nothing{}, releaseWait))
	}
	for _, r := range open {
		if r := <-r; r.err != nil {
			p.o.Logf("devices: %v", r.err)
		}
	}
	p.letWrite(c, c.ended, latest, nil)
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

func (p *Program) letWrite(c *conn, over <-chan struct{}, latest time.Time, waits func()) {
	var ping time.Time
	for {
		now, end := p.o.Clock.Now(), c.writes.until()
		if end.After(latest) {
			end = latest
		}
		if !now.Before(end) {
			return
		}
		if waits != nil {
			waits()
			waits = nil
		}
		if !now.Before(ping) {
			p.asks(c, "ping", Use{}, Nothing{}, 0)
			ping = now.Add(pingEveryHeld)
		}
		if c.why() == nil && ping.Before(end) {
			end = ping
		}
		due, stop := p.o.Clock.Timer(end.Sub(now))
		select {
		case <-over:
			stop()
			return
		case <-c.writes.news:
		case <-due:
		}
		stop()
	}
}

func (p *Program) stillThere(cause Cause) {
	p.set(Now{Phase: module.StillStopping, Cause: cause})
	for _, i := range p.instances() {
		i.set(Status{State: StateStillStopping})
	}
}
