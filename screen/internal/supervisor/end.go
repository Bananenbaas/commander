// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

const (
	loopEndWait  = 20 * time.Second
	saveEndWait  = 3 * time.Minute
	writeEndWait = 2 * time.Minute
)

var errStillRuns = errors.New("the KB7 is still in use")

type ending struct {
	once  sync.Once
	asked chan struct{}
	wait  time.Duration
	save  time.Duration
	hard  time.Duration
	moved func() time.Time
	stuck bool
	keep  bool

	cancel context.CancelFunc
	cut    bool
	late   <-chan time.Time
	since  time.Time
	whole  bool
}

func (s *Supervisor) askEnd() {
	s.end.once.Do(func() { close(s.end.asked) })
}

func (s *Supervisor) stopLoop() bool {
	if s.end.stuck {
		return false
	}
	if s.cur == nil {
		return true
	}
	s.cur.cancel()
	err, ended := s.loopResult()
	if !ended {
		s.end.stuck = true
		s.logf("the KB7's loop did not stop within %v; Commander ends without it", s.end.wait)
		return false
	}
	if err != nil {
		s.logf("the loop ended with an error: %v", err)
	}
	cfg := s.cur.cfg
	s.cur = nil
	s.resume = nil
	s.update(func(*State) bool {
		if r := s.lastRun; r.Profile >= 0 && r.Waiting == "" {
			s.resume = run.ResumeOf(cfg, r)
		}
		return false
	})
	return true
}

func (s *Supervisor) loopResult() (err error, ended bool) {
	select {
	case err := <-s.cur.done:
		return err, true
	case <-s.end.asked:
	}
	t := time.NewTimer(s.end.wait)
	defer t.Stop()
	select {
	case err := <-s.cur.done:
		return err, true
	case <-t.C:
		return nil, false
	}
}

func (s *Supervisor) expectBreak(o op) {
	var err error
	switch o {
	case opApply, opRetry:
		err = defaults.SetInterrupted(s.dir)
	case opPutProfilesBack, opRestoreDefaults, opFactoryReset:
		err = defaults.SetChanged(s.dir, defaults.ChangedUnfinished)
	}
	if err != nil {
		s.logf("work on the KB7 that is broken off could not be noted, so a restart forgets it: %v", err)
	}
}

func (s *Supervisor) noBreak() {
	st := s.current()
	err := defaults.SetOwed(s.dir, st.Owed)
	if st.Owed && s.end.whole {
		err = defaults.SetInterrupted(s.dir)
	}
	if err := errors.Join(err, defaults.SetChanged(s.dir, st.ChangedBy)); err != nil {
		s.logf("the state of the KB7 could not be noted, so a restart can write to it again: %v", err)
	}
}

func (s *Supervisor) startWork(ctx context.Context) context.Context {
	ctx, s.end.cancel = context.WithCancel(ctx)
	s.end.cut, s.end.late = false, nil
	return apply.WithProgress(ctx, s.progress)
}

func (s *Supervisor) workEnd() (asked <-chan struct{}, late <-chan time.Time) {
	switch {
	case s.applyDone == nil:
		return nil, nil
	case s.end.late == nil:
		return s.end.asked, nil
	}
	return nil, s.end.late
}

func (s *Supervisor) giveTime(ctx context.Context) {
	if ctx.Err() != nil {
		s.cutWork()
		return
	}
	s.logf("stopping: the work on the KB7 gets up to %v to finish", s.end.save)
	s.end.late = time.After(s.end.save)
}

func (s *Supervisor) timeIsUp() {
	if !s.end.cut {
		s.logf("the work on the KB7 takes longer than %v: it stops at the next safe point", s.end.save)
		s.cutWork()
		return
	}
	now := time.Now()
	last := s.end.since
	if m := s.end.moved(); m.After(last) {
		last = m
	}
	if left := min(last.Add(s.end.wait).Sub(now), s.end.since.Add(s.end.hard).Sub(now)); left > 0 {
		s.end.late = time.After(left)
		return
	}
	s.end.stuck = true
	s.logf("the work on the KB7 did not stop: the last write was %v ago, and it was asked to stop %v ago; Commander ends without it",
		now.Sub(last).Round(time.Millisecond), now.Sub(s.end.since).Round(time.Millisecond))
}

func (s *Supervisor) cutWork() {
	s.end.cancel()
	s.end.cut, s.end.since = true, time.Now()
	s.end.late = time.After(min(s.end.wait, s.end.hard))
}

func (s *Supervisor) letGo() error {
	if s.end.stuck {
		return errStillRuns
	}
	err := s.release()
	if !s.end.keep {
		err = errors.Join(err, s.FreeLocks())
	}
	if err != nil {
		return fmt.Errorf("giving back the locks: %w", err)
	}
	return nil
}

func (s *Supervisor) FreeLocks() error {
	if s.end.stuck {
		return errStillRuns
	}
	return s.locks.giveBack()
}

func (s *Supervisor) End() error {
	if !s.served.CompareAndSwap(false, true) {
		return nil
	}
	s.endQueue()
	return s.release()
}

func (s *Supervisor) Close() error {
	if s.served.Load() {
		return nil
	}
	return errors.Join(s.End(), s.FreeLocks())
}
