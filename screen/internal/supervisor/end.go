// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

const (
	loopEndWait = 20 * time.Second
	saveEndWait = 3 * time.Minute
)

var errStillRuns = errors.New("the KB7 is still in use")

type ending struct {
	once  sync.Once
	asked chan struct{}
	wait  time.Duration
	save  time.Duration
	stuck bool
	keep  bool

	cancel context.CancelFunc
	cut    bool
	late   <-chan time.Time
	steps  []<-chan struct{}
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
	var left *run.StepsRun
	if errors.As(err, &left) {
		s.end.steps = append(s.end.steps, left.Done)
	} else if err != nil {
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

func (s *Supervisor) answer(q queued) {
	if q.done == nil {
		return
	}
	left := s.end.steps
	if q.op != opSwitchOff || len(left) == 0 {
		close(q.done)
		return
	}
	s.end.steps = nil
	panics.Go(func() {
		for _, done := range left {
			<-done
		}
		close(q.done)
	})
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
	s.end.stuck = true
	s.logf("the work on the KB7 did not stop within %v; Commander ends without it", s.end.wait)
}

func (s *Supervisor) cutWork() {
	s.end.cancel()
	s.end.cut = true
	s.end.late = time.After(s.end.wait)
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
