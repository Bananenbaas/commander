// SPDX-License-Identifier: GPL-2.0-or-later

package panics

import (
	"runtime/debug"
	"sync/atomic"
)

var sink atomic.Pointer[func(string, ...any)]

func SetLog(logf func(string, ...any)) {
	if logf == nil {
		sink.Store(nil)
		return
	}
	sink.Store(&logf)
}

func Go(f func()) {
	go func() {
		defer Log()
		f()
	}()
}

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
