// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// withBoxLog sets whether the log is open for the boxes of this test.
func withBoxLog(t *testing.T, ok bool) {
	t.Helper()
	was := boxLogOK.Load()
	boxLogOK.Store(ok)
	t.Cleanup(func() { boxLogOK.Store(was) })
}

func TestErrorBoxTextNamesThePath(t *testing.T) {
	withBoxLog(t, true)
	dir := t.TempDir()
	missing := filepath.Join(dir, "settings.toml")
	_, err := os.Open(missing)
	if err == nil {
		t.Fatal("a file that does not exist was opened")
	}
	if got, want := errorBoxText("Commander can't read its settings.", fmt.Errorf("appdata: %w", err)),
		"Commander can't read its settings. "+missing+" is missing."; got != want {
		t.Errorf("missing file: %q, want %q", got, want)
	}
	denied := &fs.PathError{Op: "open", Path: `C:\cfg\settings.toml`, Err: fs.ErrPermission}
	if got, want := errorBoxText("Commander can't start.", denied),
		`Commander can't start. Windows won't let Commander open C:\cfg\settings.toml.`; got != want {
		t.Errorf("access denied: %q, want %q", got, want)
	}
	if runtime.GOOS == "windows" {
		for _, errno := range []error{errSharingViolation, errLockViolation} {
			used := &fs.PathError{Op: "open", Path: `C:\cfg\commander.log`, Err: errno}
			if got, want := errorBoxText("Can't open C:\\cfg\\commander.log.", used),
				`Can't open C:\cfg\commander.log. Another program is using C:\cfg\commander.log.`; got != want {
				t.Errorf("in use (%v): %q, want %q", errno, got, want)
			}
		}
	}
}

func TestErrorBoxTextOtherCauseIsInTheLog(t *testing.T) {
	withBoxLog(t, true)
	err := errors.New("registry: the key is gone")
	if got, want := errorBoxText("Start with Windows was not changed.", err),
		"Start with Windows was not changed. The reason is in the log."; got != want {
		t.Errorf("other cause: %q, want %q", got, want)
	}
	// A path error of another kind is no plain reason either.
	odd := &fs.PathError{Op: "read", Path: `C:\cfg\x`, Err: errors.New("bad header")}
	if got, want := errorBoxText("Commander can't start.", odd),
		"Commander can't start. The reason is in the log."; got != want {
		t.Errorf("other path error: %q, want %q", got, want)
	}
}

// Without a log the raw error is written nowhere else, so the box keeps it.
func TestErrorBoxTextWithoutALogKeepsTheError(t *testing.T) {
	withBoxLog(t, false)
	err := errors.New("registry: the key is gone")
	if got, want := errorBoxText("Commander can't start.", err),
		"Commander can't start:\n\nregistry: the key is gone"; got != want {
		t.Errorf("no log: %q, want %q", got, want)
	}
}
