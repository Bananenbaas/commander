// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel     = windows.NewLazySystemDLL("kernel32.dll")
	ticks      = kernel.NewProc("QueryPerformanceCounter")
	ticksEvery = kernel.NewProc("QueryPerformanceFrequency")
)

func sinceStart(t *testing.T) time.Duration {
	t.Helper()
	var now, second int64
	a, _, _ := ticks.Call(uintptr(unsafe.Pointer(&now)))
	b, _, _ := ticksEvery.Call(uintptr(unsafe.Pointer(&second)))
	if a == 0 || b == 0 {
		t.Error("no clock")
		return 0
	}
	return time.Duration(now/second)*time.Second + time.Duration(now%second)*time.Second/time.Duration(second)
}
