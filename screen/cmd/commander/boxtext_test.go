// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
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

// The shell reports "file not found" also for a file that exists whose type
// has no program: the box says missing only for a path that is not there.
func TestOpenFailureTextSaysMissingOnlyWhenItIs(t *testing.T) {
	withBoxLog(t, true)
	dir := t.TempDir()
	shellErr := syscall.Errno(2) // ERROR_FILE_NOT_FOUND
	gone := filepath.Join(dir, "gone.log")
	if got, want := openFailureText(gone, shellErr), "Can't open "+gone+". "+gone+" is missing."; got != want {
		t.Errorf("missing path: %q, want %q", got, want)
	}
	there := filepath.Join(dir, "there.xyz")
	if err := os.WriteFile(there, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, want := openFailureText(there, shellErr), "Can't open "+there+". "+logReason; got != want {
		t.Errorf("existing file: %q, want %q", got, want)
	}
	if got, want := openFailureText("https://example.org/help", shellErr), "Can't open https://example.org/help. "+logReason; got != want {
		t.Errorf("address: %q, want %q", got, want)
	}
}

func TestOpenFailureTextTrimsOneTrailingSeparator(t *testing.T) {
	withBoxLog(t, true)
	for path, shown := range map[string]string{
		`C:\x\`:  `C:\x`,
		`C:\x\\`: `C:\x\`,
		`C:\`:    `C:\`,
		`C:/`:    `C:/`,
		`C:\x`:   `C:\x`,
		`\`:      `\`,
	} {
		if got := withoutTrailingSeparator(path); got != shown {
			t.Errorf("%q is shown as %q, want %q", path, got, shown)
		}
	}
	dir := t.TempDir()
	sep := string(filepath.Separator)
	if got, want := openFailureText(dir+sep, errors.New("shell: no program")), "Can't open "+dir+". "+logReason; got != want {
		t.Errorf("folder with a trailing separator: %q, want %q", got, want)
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
