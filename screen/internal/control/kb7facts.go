// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/sentence"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// SavedTitleFor is the title of the tray's notification after a save to the
// KB7 that worked, with the KB7 named as n: "Saved to the KB7", "Saved to My
// board". Its text is the save's note (supervisor.State.Note).
func SavedTitleFor(n module.DeviceName) string {
	return "Saved to " + n.InSentence()
}

// SavedTextFor is the same outcome as one line, for the window: the title
// and the note joined as sentences (sentence.Join), "Saved to the KB7. 3
// pictures sent, 9 unchanged."; without a note the title alone, "Saved to
// the KB7.".
func SavedTextFor(n module.DeviceName, note string) string {
	return sentence.Join(SavedTitleFor(n), note)
}

// savedOutcome reports whether st is the one state that carries the note of
// a save to the KB7 that worked: the condition of the tray's notification
// with SavedTitleFor. The note of work for the defaults, of a save asked at
// rest, and one that goes with an error are other outcomes.
func savedOutcome(st supervisor.State) bool {
	return st.Phase == supervisor.Running && st.Err == "" && st.Note != "" && !st.Defaults
}

// noteSaved follows savedNote and savedCount for st, the next state SetState
// records: the note of a save that worked is kept, as only the newest state
// reaches the window and the next one carries no note, and new work on the
// KB7 ends it. It must be called with mu held.
func (s *Service) noteSaved(st supervisor.State) {
	switch {
	case st.Phase == supervisor.Applying:
		s.savedNote = ""
	case savedOutcome(st):
		s.savedNote = st.Note
		s.savedCount++
	}
}

// savedLine is the window's line for the last save to the KB7 that worked,
// with the KB7 named as n, and the count of such saves; "" when new work
// started since or there was none.
func (s *Service) savedLine(n module.DeviceName) (string, int) {
	s.mu.Lock()
	note, count := s.savedNote, s.savedCount
	s.mu.Unlock()
	if note == "" {
		return "", count
	}
	return SavedTextFor(n, note), count
}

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
