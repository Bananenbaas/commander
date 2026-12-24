// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/sentence"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func SavedTitleFor(n module.DeviceName) string {
	return "Saved to " + n.InSentence()
}

func SavedTextFor(n module.DeviceName, note string) string {
	return sentence.Join(SavedTitleFor(n), note)
}

func savedOutcome(st supervisor.State) bool {
	return st.Phase == supervisor.Running && st.Err == "" && st.Note != "" && !st.Defaults
}

func (s *Service) noteSaved(st supervisor.State) {
	switch {
	case st.Phase == supervisor.Applying:
		s.savedNote = ""
	case savedOutcome(st):
		s.savedNote = st.Note
		s.savedCount++
	}
}

func (s *Service) savedLine(n module.DeviceName) (string, int) {
	s.mu.Lock()
	note, count := s.savedNote, s.savedCount
	s.mu.Unlock()
	if note == "" {
		return "", count
	}
	return SavedTextFor(n, note), count
}

func UnplugTextFor(n module.DeviceName) string {
	return module.UnplugAdvice(n)
}

func unplugError(st supervisor.State) bool {
	return st.Err != "" && st.ErrUnplug
}

func (s *Service) noteUnplug(st supervisor.State) {
	switch {
	case !unplugError(st):
		s.unplugOver = false
	case kb7Reached(st):
		s.unplugOver = true
	}
}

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
