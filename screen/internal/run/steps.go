// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

type Steps struct{ w *worker }

func StartSteps(e *action.Executor, logf func(string, ...any)) *Steps {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Steps{w: startWorker(e, logf)}
}

func (s *Steps) Tap(steps []action.Step, what string) {
	s.w.add(op{kind: opTap, steps: steps, what: what})
}

func (s *Steps) HoldDown(c action.Chord, what string) {
	s.w.add(op{kind: opHoldDown, chord: c, what: what})
}

func (s *Steps) HoldUp(c action.Chord, what string) {
	s.w.add(op{kind: opHoldUp, chord: c, what: what})
}

func (s *Steps) Release(what string) {
	s.w.add(op{kind: opRelease, what: what})
}

func (s *Steps) Stop(timeout time.Duration) bool {
	return s.w.stop(timeout)
}
