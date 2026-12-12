// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/access"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// The KB7 as a device that can be switched off, and that a user may not
// have (docs/design/device-modules.md, phase 3). Its code stays in this
// package, behind one gate: kb7Listed. While the gate is closed the window
// gets what it gets from a Commander that never had a KB7: no entry in the
// sidebar, no status, no progress, no profiles, its calls answer that the
// KB7 is not available, and no save asks for an upload.

// kb7Folder is the folder of the KB7's own settings in the configuration
// folder, and defaultsFolder that of its default settings and of the markers
// of the rest and of a changed keyboard.
const (
	kb7Folder      = "kb7"
	defaultsFolder = "defaults"
)

// kb7Files reports whether the configuration folder dir holds files of the
// KB7: a layout (a TOML file directly in the folder), kb7/, the default
// settings in defaults/, or the record of what Commander wrote to the
// keyboard. A new folder holds none of them: Commander makes the folder
// empty, and writes the first of these only when a KB7 profile is made in
// the window or something is saved to the keyboard. The game profiles in
// games/ do not count: they are every device's, and a game profile saved
// without a KB7 still names a KB7 profile.
func kb7Files(dir string) bool {
	for _, name := range []string{access.LedgerName, kb7Folder, defaultsFolder} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
			return true
		}
	}
	return false
}

// kb7Reached reports whether st shows that Commander uses the keyboard now:
// the loop is on one of its profiles.
func kb7Reached(st supervisor.State) bool {
	return st.Phase == supervisor.Running && st.Run.Waiting == "" && st.Run.Profile >= 0
}

// noteKB7 remembers that Commander reached the keyboard in this process.
func (s *Service) noteKB7(st supervisor.State) {
	if !kb7Reached(st) {
		return
	}
	s.mu.Lock()
	s.kb7Seen = true
	s.mu.Unlock()
}

// kb7Known reports whether the KB7 is a device of this user: Commander
// reached it in this process, or the folder has its files. So a user who
// never had a KB7 starts with none, and a KB7 that is unplugged stays in the
// sidebar as not connected.
func (s *Service) kb7Known(st supervisor.State) bool {
	s.noteKB7(st)
	s.mu.Lock()
	seen := s.kb7Seen
	s.mu.Unlock()
	return seen || kb7Files(s.d.Dir)
}

// kb7Listed is the gate: the KB7 is in the window, and its calls work, while
// its module is on, the supervisor has not switched it off and the keyboard
// is known. st is the supervisor's state.
//
// The supervisor's phase counts next to the module's switch because the two
// change a moment apart: the switch is saved first, and the supervisor
// reports Off, or what follows it, once it came to the request.
func (s *Service) kb7Listed(st supervisor.State) bool {
	return !s.switchedOff(deviceKB7) && st.Phase != supervisor.Off && s.kb7Known(st)
}

// kb7Open is the gate for the state Commander is in now.
func (s *Service) kb7Open() bool {
	s.mu.Lock()
	st := s.st
	s.mu.Unlock()
	return s.kb7Listed(st)
}

// KB7Listed reports whether the KB7 shows for st, for the tray: its tooltip,
// its balloons, its error and alert icons and the two menu items of the KB7
// follow the same gate as the window.
func (s *Service) KB7Listed(st supervisor.State) bool { return s.kb7Listed(st) }

// kb7Call answers a call on the KB7, or refuses it while the gate is closed,
// as padCall does for the DisplayPad.
func (s *Service) kb7Call(call string, fn func() (any, error)) (any, error) {
	if !s.kb7Open() {
		return nil, fmt.Errorf("%s: %s is not available", call, s.kb7Naming().InSentence())
	}
	return fn()
}

// noUpload is what a save asks of Commander while the gate is closed: never
// an upload to the keyboard. A reload stays, and an upload becomes one: the
// game profiles are every device's, so the DisplayPad's loop must read them
// again, and so must the KB7's loop while it looks for a keyboard that was
// never there. While the KB7 is switched off the supervisor drops its part
// of the reload.
func (s *Service) noUpload(c store.Change) store.Change {
	if c == store.Apply && !s.kb7Open() {
		return store.Reload
	}
	return c
}

// kb7BusyText answers a switch off of the KB7 while Commander works on the
// keyboard, as approved in docs/design/device-modules.md, with the KB7 named
// as n.
func kb7BusyText(n module.DeviceName) string {
	return "Could not switch off " + n.InSentence() + ". Commander is saving to it. Nothing has been changed."
}

// storeErrorText is the text of a save's error for the window. The two
// refusals of package store that name the KB7 are said here with the KB7
// named as the user named it ("My board has five profiles and all five are
// in use."); any other error as it is.
func (s *Service) storeErrorText(err error) string {
	var pe *store.PicturesError
	switch {
	case errors.Is(err, store.ErrProfilesFull):
		return s.kb7Naming().AtStart() + " has five profiles and all five are in use."
	case errors.As(err, &pe):
		return fmt.Sprintf("%s holds %d different pictures; this would be %d.", s.kb7Naming().AtStart(), pe.Max, pe.Want)
	}
	return err.Error()
}

// kb7Busy reports whether Commander works on the keyboard now: it saves to
// it, or restores or reads its default settings. The KB7 is not switched off
// meanwhile.
func (s *Service) kb7Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st.Phase == supervisor.Applying
}

// activeGameInfo is the game profile that is active now.
type activeGameInfo struct {
	// Device is the device that says so: "kb7" or "displaypad".
	Device string `json:"device"`
	// Name is the game profile's name, "" for Desktop.
	Name string `json:"name"`
}

// followOrder is the order in which the devices are asked for the active
// game profile: the first that follows the game profiles now answers. It is
// fixed for now, and the one place that order lives, so that it can become
// the user's choice.
var followOrder = []string{deviceKB7, devicePad}

// activeGame is the game profile that is active now, as the first device of
// followOrder that follows the game profiles reports it; nil while none
// does. The KB7 follows them while it is listed and connected, the
// DisplayPad while Commander has it (padOn) and uses it.
func activeGame(kb keyboardInfo, kb7Listed bool, pad displaypad.Status, padOn bool) *activeGameInfo {
	for _, id := range followOrder {
		switch id {
		case deviceKB7:
			if kb7Listed && kb.Connected {
				return &activeGameInfo{Device: id, Name: kb.Game}
			}
		case devicePad:
			if padOn && pad.Connected {
				return &activeGameInfo{Device: id, Name: pad.Game}
			}
		}
	}
	return nil
}
