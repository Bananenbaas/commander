// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/child"
)

func TestNobodyChangesTheFileBetweenTheSumAndTheStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "program.exe")
	if err := os.WriteFile(path, []byte("a program"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := Options{Path: path, Version: "v0.4.0", SHA256: sumOf(t, path)}.filled()
	started := false
	o.start = func(c child.Options) (*process, error) {
		started = true
		path := c.Program
		if err := os.WriteFile(path, []byte("another"), 0o600); err == nil {
			t.Error("the file was changed")
		}
		if err := os.Rename(path, path+".old"); err == nil {
			t.Error("the file was moved away")
		}
		if err := os.Remove(path); err == nil {
			t.Error("the file was removed")
		}
		return &process{}, nil
	}
	held, not := o.holds(never)
	if not != nil {
		t.Fatal(not)
	}
	if _, not := o.launch(held); not != nil || !started {
		t.Fatal(not)
	}
	held.Close()
	if err := os.WriteFile(path, []byte("an update"), 0o600); err != nil {
		t.Errorf("after the start the file is still held: %v", err)
	}
}

func TestAfterAStopTheFileIsFreeAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "program.exe")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(f.Truncate(1<<30), f.Close()); err != nil {
		t.Fatal(err)
	}
	p := New(Options{Path: path, Version: "v0.4.0", SHA256: "0", Logf: t.Logf})
	p.Start()
	time.Sleep(50 * time.Millisecond)
	if !p.Stop(WhyUpdate, plenty) || !p.Close() {
		t.Error("it didn't stop")
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Errorf("after the stop: %v", err)
	}
}

func TestWindowsDoesNotRunTheFile(t *testing.T) {
	for _, err := range []error{windows.ERROR_VIRUS_INFECTED, windows.ERROR_ACCESS_DISABLED_BY_POLICY, &os.PathError{Err: windows.ERROR_ACCESS_DENIED}} {
		if got := whyNot(err); got.cause != CauseRefused {
			t.Errorf("%v: %s", err, got.cause)
		}
	}
	if got := whyNot(windows.ERROR_SHARING_VIOLATION); got.cause != CauseNotStarted {
		t.Errorf("a file that is in use: %s", got.cause)
	}
}
