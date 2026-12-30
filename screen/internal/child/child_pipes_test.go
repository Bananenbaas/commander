// SPDX-License-Identifier: GPL-2.0-or-later

package child

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

func TestAStartThatFailsLeavesNoPipeOpen(t *testing.T) {
	broken := errors.New("broken")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	defer func(p func() (*os.File, *os.File, error), g func(*Child, Options) error) { newPipe, startIn = p, g }(newPipe, startIn)
	pipes, starts := newPipe, startIn
	for name, c := range map[string]struct {
		program string
		pipes   int
		start   func(*Child, Options) error
		want    error
	}{
		"the second pipe": {self, 1, starts, broken},
		"the third pipe":  {self, 2, starts, broken},
		"the job":         {self, 3, func(*Child, Options) error { return broken }, broken},
		"the program":     {filepath.Join(t.TempDir(), "gone.exe"), 3, starts, fs.ErrNotExist},
	} {
		startIn = c.start
		fails := func() {
			left := c.pipes
			newPipe = func() (*os.File, *os.File, error) {
				if left--; left < 0 {
					return nil, nil, broken
				}
				return pipes()
			}
			if got, err := Start(Options{Program: c.program}); got != nil || !errors.Is(err, c.want) {
				t.Fatalf("%s: %v, %v", name, got, err)
			}
		}
		for range 5 {
			fails()
		}
		before := handles(t)
		for range 50 {
			fails()
		}
		if more := handles(t) - before; more > 10 {
			t.Errorf("%s: %d handles more after 50 starts that failed", name, more)
		}
	}
}
