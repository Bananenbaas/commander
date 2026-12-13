// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// UnplugTextFor is what to do after a save that left the KB7 in upload mode
// (supervisor.State.ErrUnplug), with the KB7 named as n: "Unplug the KB7 and
// plug it back in.", "Unplug My board and plug it back in." The tray's
// notification has it as its title; the window shows it under the error, in
// the sidebar's popover and as the advice of the work dialog after a save
// that did not reach the KB7. Both take it from here, so they never differ.
func UnplugTextFor(n module.DeviceName) string {
	return "Unplug " + n.InSentence() + " and plug it back in."
}

// unplugError reports whether st carries an error that unplugging the KB7
// solves: the condition of the tray's notification with UnplugTextFor.
func unplugError(st supervisor.State) bool {
	return st.Err != "" && st.ErrUnplug
}

// noteUnplug follows unplugOver for st, the next state SetState records:
// the KB7 in use again ends the advice to unplug it for the error that is
// there, and a state without such an error forgets that, so the next one is
// advised again. It must be called with mu held.
func (s *Service) noteUnplug(st supervisor.State) {
	switch {
	case !unplugError(st):
		s.unplugOver = false
	case kb7Reached(st):
		s.unplugOver = true
	}
}

// unplugAdvice is the window's advice to unplug the KB7 for st, with the KB7
// named as n: UnplugTextFor while st carries an error that unplugging solves
// and the KB7 has not been in use since; "" otherwise.
func (s *Service) unplugAdvice(st supervisor.State, n module.DeviceName) string {
	if !unplugError(st) || kb7Reached(st) {
		return ""
	}
	s.mu.Lock()
	over := s.unplugOver
	s.mu.Unlock()
	if over {
		return ""
	}
	return UnplugTextFor(n)
}
