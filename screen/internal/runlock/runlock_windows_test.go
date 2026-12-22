// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package runlock

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"
)

func TestMapCreateError(t *testing.T) {
	if err := mapCreateError("x", windows.ERROR_SHARING_VIOLATION); !errors.Is(err, ErrHeld) {
		t.Fatalf("sharing violation = %v, want ErrHeld", err)
	}
	err := mapCreateError("x", windows.ERROR_ACCESS_DENIED)
	if errors.Is(err, ErrHeld) {
		t.Fatal("access denied must not map to ErrHeld")
	}
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Fatalf("access denied = %v, want the cause wrapped", err)
	}
}

func TestReleaseOnceTriesAgainOnlyAfterAFailure(t *testing.T) {
	stuck := errors.New("the handle is invalid")
	calls, err := 0, stuck
	release := releaseOnce(func() error { calls++; return err })
	if got := release(); !errors.Is(got, stuck) {
		t.Fatalf("a failed release gave %v", got)
	}
	err = nil
	for range 2 {
		if got := release(); got != nil {
			t.Fatal(got)
		}
	}
	if calls != 2 {
		t.Fatalf("released %d times, want 2: one failure and one success", calls)
	}
}
