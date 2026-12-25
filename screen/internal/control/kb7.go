// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/Bananenbaas/commander/screen/internal/access"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func kb7Files(dir string) bool {
	for _, name := range []string{access.LedgerName, folder.KB7.Dir()} {
		if _, err := os.Stat(folder.Path(dir, name)); err == nil {
			return true
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && layout.IsRootLayout(e.Name()) {
			return true
		}
	}
	return false
}

func isFolder(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

func kb7Reached(st supervisor.State) bool {
	return st.Phase == supervisor.Running && st.Run.Waiting == "" && st.Run.Profile >= 0
}

func (s *Service) noteKB7(st supervisor.State) {
	if !kb7Reached(st) && !kb7Refused(st) {
		return
	}
	s.mu.Lock()
	s.kb7Seen = true
	s.mu.Unlock()
}

func (s *Service) kb7Known(st supervisor.State) bool {
	s.noteKB7(st)
	s.mu.Lock()
	seen := s.kb7Seen
	s.mu.Unlock()
	return seen || kb7Files(s.d.Dir)
}

func (s *Service) kb7Listed(st supervisor.State) bool {
	return !s.switchedOff(deviceKB7) && st.Phase != supervisor.Off && s.kb7Known(st)
}

func (s *Service) kb7Open() bool {
	s.mu.Lock()
	st := s.st
	s.mu.Unlock()
	return s.kb7Listed(st)
}

func (s *Service) KB7Listed(st supervisor.State) bool { return s.kb7Listed(st) }

func (s *Service) kb7Call(call string, fn func() (any, error)) (any, error) {
	if !s.kb7Open() {
		return nil, fmt.Errorf("%s: %s is not available", call, s.kb7Naming().InSentence())
	}
	return fn()
}

func (s *Service) noUpload(c store.Change) store.Change {
	if c == store.Apply && !s.kb7Open() {
		return store.Reload
	}
	return c
}

func kb7BusyText(n module.DeviceName) string {
	return "Could not turn off " + n.InSentence() + ". Commander is saving to it. Nothing has been changed."
}

func (s *Service) storeErrorText(err error) string {
	var pe *store.PicturesError
	switch {
	case errors.Is(err, store.ErrProfilesFull):
		return "All 5 profiles on " + s.kb7Naming().InSentence() + " are in use."
	case errors.As(err, &pe):
		return fmt.Sprintf("%s can hold %d different pictures. This would make %d.", s.kb7Naming().AtStart(), pe.Max, pe.Want)
	}
	if path := fileInUse(err); path != "" {
		return "Another program is using " + path + "."
	}
	return err.Error()
}

func fileInUse(err error) string {
	var pe *fs.PathError
	if _, several := err.(interface{ Unwrap() []error }); several || !isAny(err, inUse) || !errors.As(err, &pe) {
		return ""
	}
	return pe.Path
}

func (s *Service) kb7Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st.Phase == supervisor.Applying
}

type activeGameInfo struct {
	Device string `json:"device"`
	Name   string `json:"name"`
}

var followOrder = []string{deviceKB7, devicePad}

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
