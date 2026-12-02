// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

// Steps runs the steps of buttons the way the KB7's loop does: one call of
// the executor at a time, in the order they were asked for, on a goroutine
// of its own. Asking never blocks. Other devices with buttons, such as the
// DisplayPad, use it so that their buttons act as the KB7's do.
type Steps struct{ w *worker }

// StartSteps starts the runner over e; logf gets the errors of the steps
// (nil discards them). Stop ends it.
func StartSteps(e *action.Executor, logf func(string, ...any)) *Steps {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Steps{w: startWorker(e, logf)}
}

// Tap queues the steps of a tap; what names the button in messages.
func (s *Steps) Tap(steps []action.Step, what string) {
	s.w.add(op{kind: opTap, steps: steps, what: what})
}

// HoldDown queues pressing a held chord.
func (s *Steps) HoldDown(c action.Chord, what string) {
	s.w.add(op{kind: opHoldDown, chord: c, what: what})
}

// HoldUp queues releasing a held chord.
func (s *Steps) HoldUp(c action.Chord, what string) {
	s.w.add(op{kind: opHoldUp, chord: c, what: what})
}

// Release queues releasing every key still held, after what is queued.
func (s *Steps) Release(what string) {
	s.w.add(op{kind: opRelease, what: what})
}

// Stop drops what is queued, has every held key released after the step
// that runs, and waits up to timeout for that; it reports whether it
// finished in time.
func (s *Steps) Stop(timeout time.Duration) bool {
	return s.w.stop(timeout)
}
