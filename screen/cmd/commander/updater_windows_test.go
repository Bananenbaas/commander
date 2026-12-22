// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const (
	helperModeEnv = "COMMANDER_TEST_HELPER_MODE"
	helperNameEnv = "COMMANDER_TEST_HELPER_NAME"
)

func testObjectName(t *testing.T) string {
	n := strings.NewReplacer("/", "-", " ", "-").Replace(t.Name())
	return fmt.Sprintf(`Local\Commander-test-%s-%d-%d`, n, os.Getpid(), testPipes.Add(1))
}

func TestHelperCommander(t *testing.T) {
	switch os.Getenv(helperModeEnv) {
	case "":
		t.Skip("only run as a helper process")
	case "exit":
		os.Exit(3)
	case "ready":
		tellReady(os.Getenv(helperNameEnv), t.Logf)
	case "mark":
		if _, err := markSwitch(os.Getenv(helperNameEnv)); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(time.Minute)
}

func launchHelper(t *testing.T, mode string) *newCommander {
	t.Helper()
	name := testObjectName(t)
	t.Setenv(helperModeEnv, mode)
	t.Setenv(helperNameEnv, name)
	next, err := launchNamed(name, os.Args[0], []string{"-test.run=^TestHelperCommander$", "-test.count=1"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := next.end(10 * time.Second); err != nil {
			t.Errorf("the helper was not ended: %v", err)
		}
		next.close()
	})
	return next
}

func TestLaunchReady(t *testing.T) {
	if err := launchHelper(t, "ready").ready(30 * time.Second); err != nil {
		t.Fatalf("ready = %v", err)
	}
}

func TestTellReadyWithoutAnyoneWaiting(t *testing.T) {
	if tellReady(testObjectName(t), t.Logf) {
		t.Error("a report that nobody could get counts as made")
	}
}

func TestLaunchEndsByItself(t *testing.T) {
	next := launchHelper(t, "exit")
	if err := next.ready(30 * time.Second); err == nil || !strings.Contains(err.Error(), "exit code 3") {
		t.Fatalf("ready = %v, want exit code 3", err)
	}
	if err := next.end(0); err != nil {
		t.Fatalf("end of a Commander that is gone = %v", err)
	}
}

func TestLaunchNeverReports(t *testing.T) {
	next := launchHelper(t, "sleep")
	if err := next.ready(50 * time.Millisecond); !errors.Is(err, errNotReady) {
		t.Fatalf("ready = %v, want %v", err, errNotReady)
	}
	if err := next.end(10 * time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestLaunchWaitFailsThenEnds(t *testing.T) {
	real := waitForAny
	waitForAny = func([]windows.Handle, bool, uint32) (uint32, error) {
		return windows.WAIT_FAILED, windows.ERROR_INVALID_HANDLE
	}
	t.Cleanup(func() { waitForAny = real })
	next := launchHelper(t, "sleep")
	if err := next.ready(time.Second); !errors.Is(err, windows.ERROR_INVALID_HANDLE) {
		t.Fatalf("ready = %v", err)
	}
	if err := next.end(10 * time.Second); err != nil {
		t.Fatalf("the new Commander still runs after a failed wait: %v", err)
	}
}

func TestLaunchCannotBeEnded(t *testing.T) {
	next := launchHelper(t, "sleep")
	real := terminateProcess
	terminateProcess = func(windows.Handle, uint32) error { return windows.ERROR_ACCESS_DENIED }
	err := next.end(50 * time.Millisecond)
	terminateProcess = real
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Fatalf("end = %v, want %v", err, windows.ERROR_ACCESS_DENIED)
	}
}

func TestSwitchMark(t *testing.T) {
	name := testObjectName(t)
	if on, err := switchMarked(name); on || err != nil {
		t.Fatalf("before the switch: %v, %v", on, err)
	}
	release, err := markSwitch(name)
	if err != nil {
		t.Fatal(err)
	}
	if on, err := switchMarked(name); !on || err != nil {
		t.Fatalf("during the switch: %v, %v", on, err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if on, err := switchMarked(name); on || err != nil {
		t.Fatalf("after the switch: %v, %v", on, err)
	}
}

func TestSwitchMarkGoesWithTheProcess(t *testing.T) {
	name := testObjectName(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperCommander$", "-test.count=1")
	cmd.Env = append(os.Environ(), helperModeEnv+"=mark", helperNameEnv+"="+name)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	marked := func() bool {
		on, err := switchMarked(name)
		if err != nil {
			t.Fatal(err)
		}
		return on
	}
	waitFor(t, "the helper marks the switch", marked)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the mark goes with the process", func() bool { return !marked() })
}
