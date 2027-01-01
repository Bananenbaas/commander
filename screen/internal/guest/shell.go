// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	waitingRoom = 64
	maxOrders   = 4
	maxNews     = 1000
	maxUntold   = 100
)

type shell struct {
	p *Program
	o Options
	c *core

	keys     lane
	news     lane
	lost     int
	reports  map[Unit]*reports
	keeps    map[keeper][]keepPiece
	orders   chan deed
	lines    chan deed
	keeping  context.Context
	keepsEnd context.CancelFunc

	at   time.Time
	due  <-chan time.Time
	stop func()
	ends bool
}

type lane struct {
	to      chan deed
	waiting []deed
}

type keeper struct {
	run  runNo
	unit Unit
}

type reports struct{ waiting []tellStatus }

type reported struct{ unit Unit }

func newShell(p *Program, o Options) *shell {
	return &shell{
		p: p, o: o, c: newCore(setup{o.Level, o.Families, o.Keep != nil, write}),
		keys: lane{to: make(chan deed)}, news: lane{to: make(chan deed)},
		reports: map[Unit]*reports{}, keeps: map[keeper][]keepPiece{}, stop: func() {},
	}
}

func (l *lane) next() (chan<- deed, deed) {
	if len(l.waiting) == 0 {
		return nil, nil
	}
	return l.to, l.waiting[0]
}

func (l *lane) went() { l.waiting = slices.Delete(l.waiting, 0, 1) }

func (s *shell) live() {
	var telling sync.WaitGroup
	telling.Add(2)
	panics.Go(func() { defer telling.Done(); s.tellsKeys(s.keys.to) })
	panics.Go(func() { defer telling.Done(); s.tellsNews(s.news.to) })
	for !s.ends || len(s.keys.waiting)+len(s.news.waiting)+len(s.reports)+len(s.keeps) > 0 {
		keysTo, key := s.keys.next()
		newsTo, news := s.news.next()
		select {
		case what := <-s.p.inbox:
			s.takes(what)
		case <-s.due:
			s.isDue()
		case keysTo <- key:
			s.keys.went()
		case newsTo <- news:
			s.newsWent()
		}
	}
	s.stop()
	close(s.keys.to)
	close(s.news.to)
	telling.Wait()
	close(s.p.quiet)
}

func (s *shell) isDue() {
	s.due = nil
	for range len(s.p.inbox) {
		s.takes(<-s.p.inbox)
	}
	s.takes(tick{})
	if s.due == nil {
		s.arms(s.at)
	}
}

func (s *shell) arms(at time.Time) {
	s.stop()
	s.at, s.due, s.stop = at, nil, func() {}
	if at.IsZero() {
		return
	}
	if left := at.Sub(s.o.Clock.Now()); left > 0 {
		s.due, s.stop = s.o.Clock.Timer(left)
		return
	}
	s.due = atOnce
}

var atOnce = func() <-chan time.Time {
	c := make(chan time.Time)
	close(c)
	return c
}()

func (s *shell) takes(what happened) {
	switch w := what.(type) {
	case reported:
		s.reported(w.unit)
		return
	case pieceKept:
		s.pieceWent(keeper{w.run, w.of.Unit})
	case startedUp:
		s.connects(w.run, w.proc)
	}
	if s.ends {
		return
	}
	for _, d := range s.c.step(s.o.Clock.Now(), what) {
		s.does(d)
	}
}

func (s *shell) does(d deed) {
	switch d := d.(type) {
	case wakeAt:
		s.arms(d.at)
	case answerTo:
		d.who <- d.reply
	case quit:
		s.ends = true
		close(s.p.over)
	case checkFile:
		s.orders = make(chan deed, maxOrders)
		orders := s.orders
		panics.Go(func() { s.tends(d.run, orders) })
	case endProcess:
		select {
		case s.orders <- d:
		default:
		}
	case startProcess, dropFile, watchExit, freeProcess:
		s.orders <- d
	case writeLine, closeInput:
		s.lines <- d
	case hangUp:
		s.keepsEnd()
		for of := range s.keeps {
			s.keeps[of] = nil
		}
		close(s.lines)
	case keepPiece:
		s.addPiece(d)
	case tellPress, tellRelease, tellWhenDone:
		s.keys.waiting = append(s.keys.waiting, d)
	case tellNow:
		s.p.now.Store(&d.now)
		s.addNews(d)
	case tellEvent, tellListed, tellBlamed, note:
		s.addNews(d)
	case tellStatus:
		d.to.status.Store(&d.s)
		s.addReport(d)
	}
}

func (s *shell) connects(n runNo, proc *process) {
	s.keeping, s.keepsEnd = context.WithCancel(context.Background())
	s.lines = make(chan deed, 1)
	lines := s.lines
	panics.Go(func() { s.readsLines(n, proc.out) })
	panics.Go(func() { s.readsErrors(n, proc.err) })
	panics.Go(func() { s.writesLines(n, proc.in, lines) })
}

func (s *shell) tellsKeys(from <-chan deed) {
	for d := range from {
		switch d := d.(type) {
		case tellPress:
			s.o.Press(d.of, d.p)
		case tellRelease:
			s.o.Release(d.unit, d.why)
		case tellWhenDone:
			s.p.tell(keysTold{d.n})
		}
	}
}

func (s *shell) tellsNews(from <-chan deed) {
	for d := range from {
		switch d := d.(type) {
		case tellEvent:
			s.o.Event(d.e)
		case tellListed:
			s.o.Listed(d.run, d.err)
		case tellBlamed:
			s.o.Blamed(d.usb)
		case tellNow:
			s.o.Changed(d.now)
		case note:
			s.o.Logf("%s", d.text)
		}
	}
}

func canBeMissed(d deed) bool {
	switch d := d.(type) {
	case note:
		return true
	case tellEvent:
		return d.e.Name != EventFound && d.e.Name != EventGone
	}
	return false
}

func (s *shell) addNews(d deed) {
	l := &s.news
	if l.waiting = append(l.waiting, d); len(l.waiting) <= maxNews {
		return
	}
	if i := slices.IndexFunc(l.waiting, canBeMissed); i >= 0 {
		l.waiting = slices.Delete(l.waiting, i, i+1)
		s.lost++
	}
}

func (s *shell) newsWent() {
	if s.news.went(); len(s.news.waiting) == 0 && s.lost > 0 {
		s.news.waiting = append(s.news.waiting, note{fmt.Sprintf("devices: %d events and lines of the log were left out", s.lost)})
		s.lost = 0
	}
}

func (s *shell) addPiece(d keepPiece) {
	of := keeper{d.run, d.of.Unit}
	waiting, keeps := s.keeps[of]
	if keeps {
		s.keeps[of] = append(waiting, d)
		return
	}
	s.keeps[of] = nil
	s.keepsNow(d)
}

func (s *shell) keepsNow(d keepPiece) {
	ctx := s.keeping
	panics.Go(func() { s.p.inbox <- pieceKept{d.inRun, d.id, d.of, s.o.Keep(ctx, d.of, d.p)} })
}

func (s *shell) pieceWent(of keeper) {
	waiting := s.keeps[of]
	if len(waiting) == 0 {
		delete(s.keeps, of)
		return
	}
	s.keeps[of] = waiting[1:]
	s.keepsNow(waiting[0])
}

func (s *shell) addReport(d tellStatus) {
	r := s.reports[d.unit]
	if r == nil {
		s.reports[d.unit] = &reports{}
		s.reportsTo(d)
		return
	}
	if r.waiting = append(r.waiting, d); len(r.waiting) > maxUntold {
		r.leavesOneOut()
	}
}

func (r *reports) leavesOneOut() {
	for i := range len(r.waiting) - 1 {
		if r.waiting[i].to == r.waiting[i+1].to {
			r.waiting = slices.Delete(r.waiting, i, i+1)
			return
		}
	}
}

func (s *shell) reportsTo(d tellStatus) {
	panics.Go(func() {
		d.to.report(d.s)
		s.p.inbox <- reported{d.unit}
	})
}

func (s *shell) reported(unit Unit) {
	r := s.reports[unit]
	if len(r.waiting) == 0 {
		delete(s.reports, unit)
		return
	}
	next := r.waiting[0]
	r.waiting = slices.Delete(r.waiting, 0, 1)
	s.reportsTo(next)
}
