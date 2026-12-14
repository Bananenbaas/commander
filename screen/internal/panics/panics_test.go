// SPDX-License-Identifier: GPL-2.0-or-later

package panics

import (
	"fmt"
	"strings"
	"testing"
)

// A panic is written with its value and its stack, and goes on after.
func TestLogWritesThePanicAndGoesOn(t *testing.T) {
	var lines []string
	SetLog(func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) })
	t.Cleanup(func() { SetLog(nil) })
	var again any
	func() {
		defer func() { again = recover() }()
		defer Log()
		panicHere()
	}()
	if again != "boom" {
		t.Errorf("the panic did not go on: recovered %v", again)
	}
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "panic on a goroutine: boom\n") || !strings.Contains(lines[0], "panicHere") {
		t.Errorf("lines = %q, want the panic with the stack of panicHere", lines)
	}
}

func panicHere() { panic("boom") }

// Without a panic nothing is written; without a log a panic still goes on.
func TestLogQuiet(t *testing.T) {
	n := 0
	SetLog(func(string, ...any) { n++ })
	t.Cleanup(func() { SetLog(nil) })
	func() {
		defer Log()
	}()
	if n != 0 {
		t.Errorf("%d lines without a panic", n)
	}
	SetLog(nil)
	var again any
	func() {
		defer func() { again = recover() }()
		defer Log()
		panic("quiet")
	}()
	if again != "quiet" {
		t.Errorf("recovered %v, want the panic to go on", again)
	}
}

// Go runs f on a goroutine of its own.
func TestGoRuns(t *testing.T) {
	done := make(chan struct{})
	Go(func() { close(done) })
	<-done
}
