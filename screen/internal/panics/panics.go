// SPDX-License-Identifier: GPL-2.0-or-later

// Package panics writes a panic on one of Commander's goroutines to its log,
// with the stack, before the process ends. Nothing else changes: the panic
// goes on after the line is written, so the process ends as it did before.
// Commander starts every goroutine of its own through Go.
package panics

import (
	"runtime/debug"
	"sync/atomic"
)

// sink is the log a panic is written to; nil writes nothing.
var sink atomic.Pointer[func(string, ...any)]

// SetLog makes logf the log a panic is written to; nil writes nothing.
// Commander and its window register their log when it is open.
func SetLog(logf func(string, ...any)) {
	if logf == nil {
		sink.Store(nil)
		return
	}
	sink.Store(&logf)
}

// Go runs f on a goroutine of its own, as the go statement does, and writes
// a panic of f to the log before the panic ends the process. Arguments are
// evaluated by the caller, so pass a method value or a closure over values
// taken before the call.
func Go(f func()) {
	go func() {
		defer Log()
		f()
	}()
}

// Log, deferred at the top of a goroutine, writes a panic on it with its
// stack, then panics again with the same value.
func Log() {
	v := recover()
	if v == nil {
		return
	}
	if l := sink.Load(); l != nil {
		(*l)("panic on a goroutine: %v\n%s", v, debug.Stack())
	}
	panic(v)
}
