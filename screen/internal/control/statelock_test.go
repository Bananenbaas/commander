// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNoFolderIsReadWhileTheStateIsLocked(t *testing.T) {
	var mu sync.Mutex
	var read, locked []string
	watch := func(at *atomic.Pointer[Service]) func(string) bool {
		return func(path string) bool {
			s := at.Load()
			if s == nil {
				return false
			}
			free := false
			for end := time.Now().Add(time.Second); !free && time.Now().Before(end); time.Sleep(time.Millisecond) {
				if free = s.mu.TryLock(); free {
					s.mu.Unlock()
				}
			}
			mu.Lock()
			defer mu.Unlock()
			read = append(read, filepath.Base(path))
			if !free {
				locked = append(locked, filepath.Base(path))
			}
			return false
		}
	}

	var board atomic.Pointer[Service]
	s, _ := boardService(t, &boardRig{absent: true, folder: watch(&board)})
	board.Store(s)
	s.state(running)

	var other atomic.Pointer[Service]
	_, _, o := mouseService(t)
	d := (&fake{}).deps(t.TempDir())
	d.Mouse, d.PadReload, d.IsFolder = o, func() {}, watch(&other)
	s = newService(t, d)
	other.Store(s)
	s.state(running)
	s.batteryDevices()
	s.noteMouse(s.mouseHere(), false)

	mu.Lock()
	defer mu.Unlock()
	if len(locked) != 0 {
		t.Errorf("read while the state was locked: %q", locked)
	}
	for _, want := range []string{"motherboard", "g703", "displaypad"} {
		if !slices.Contains(read, want) {
			t.Errorf("%s: its folder was not looked for, only %q", want, read)
		}
	}
}
