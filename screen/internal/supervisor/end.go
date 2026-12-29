// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/run"
)

const loopEndWait = 20 * time.Second

var errLoopRuns = errors.New("the KB7's loop did not stop")

type ending struct {
	once  sync.Once
	asked chan struct{}
	wait  time.Duration
	stuck bool
	keep  bool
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

func (s *Supervisor) letGo() error {
	if s.end.stuck {
		return errLoopRuns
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
		return errLoopRuns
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
