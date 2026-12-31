// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/windows"
)

func init() { readFile = readHeld }

func readHeld(path string) ([]byte, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	return io.ReadAll(f)
}

func besideMatching(t *testing.T, exe, pattern string) []string {
	t.Helper()
	found, err := filepath.Glob(exe + pattern)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestADownloadThatIsReplacedIsNotPutInPlace(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	tried := 0
	u.second = func(context.Context, string, []byte) {
		for _, path := range besideMatching(t, u.exe, ".new*") {
			tried++
			os.WriteFile(path, []byte("evil"), 0o755)
		}
	}
	u.install(t.Context(), beta2())
	if got := read(t, u.exe); tried != 1 || got != "new" {
		t.Errorf("commander.exe holds %q after %d replaced downloads", got, tried)
	}
}

func TestCommanderIsNeverMissingDuringAnUpdate(t *testing.T) {
	looks, missing, installed := 0, 0, 0
	for range 60 {
		u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
		was := missing
		var over atomic.Bool
		done := make(chan struct{})
		go func() {
			defer close(done)
			for !over.Load() {
				looks++
				if _, err := os.Lstat(u.exe); err != nil {
					missing++
				}
			}
		}()
		restart, err := u.install(t.Context(), beta2())
		if err == nil {
			u.start = starts(func(string, []string) error { return errors.New("it doesn't start") })
			restart()
		}
		over.Store(true)
		<-done
		if err != nil {
			t.Logf("this update was refused: %v", err)
		} else {
			installed++
		}
		if missing > was {
			t.Log(strings.Join(f.logs, "\n"))
		}
	}
	if installed < 30 {
		t.Errorf("only %d updates of 60 went through", installed)
	}
	if missing > 0 {
		t.Errorf("commander.exe was missing in %d of %d looks", missing, looks)
	}
}

func TestAnotherFileInPlaceOfTheOldProgramIsNotStarted(t *testing.T) {
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	restart, err := u.install(t.Context(), beta2())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range besideMatching(t, u.exe, ".old*") {
		os.Remove(path)
		write(t, path, "evil")
	}
	var started []string
	u.start = starts(func(exe string, _ []string) error {
		started = append(started, read(t, exe))
		return errors.New("it doesn't start")
	})
	restart()
	if strings.Contains(strings.Join(started, " "), "evil") || read(t, u.exe) == "evil" {
		t.Errorf("started %q, and commander.exe holds %q", started, read(t, u.exe))
	}
}

func TestTheOldProgramStaysAfterANewOneThatDiesTwice(t *testing.T) {
	startsNothing(t)
	b := newStartBench(t)
	write(t, b.exe, "old")
	if b.stopUpdate(t, 1000, "dies, nobody waits") {
		t.Fatal("the update didn't get to its end")
	}
	for range 2 {
		beCommander(t, newTag, "0.6.0:"+sumOf(newProgram))
		c := &commanderRun{exe: b.exe, logf: t.Logf, updCtx: t.Context(), upd: &updater{logf: t.Logf}}
		c.lookAtUpdate()
		c.own.release()
	}
	if read(t, b.exe) != "old" && len(besideMatching(t, b.exe, ".old*")) == 0 {
		t.Error("the last Commander that worked is gone")
	}
}

func TestAnotherSessionLeavesARunningUpdateAlone(t *testing.T) {
	b := newStartBench(t)
	write(t, b.exe, "old")
	beCommander(t, oldTag, "0.5.0:"+sumOf(oldProgram))
	u, _ := newTestUpdater(t, oldTag, nil, nil)
	u.exe, u.files = b.exe, savedUpdateFiles
	u.second = func(context.Context, string, []byte) {
		b.start(t, t.Context(), startArgs{})
	}
	if _, err := u.install(t.Context(), beta2()); err != nil || read(t, b.exe) != "new" {
		t.Errorf("install = %v, and commander.exe holds %q", err, read(t, b.exe))
	}
}
