// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package runlock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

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

func TestAUserLockWithItsOwnNameLeavesTheOthersAlone(t *testing.T) {
	name := func(which string) string {
		return fmt.Sprintf(`Local\Commander-test-%s-%d-%d`, which, os.Getpid(), time.Now().UnixNano())
	}
	one, other := name("one"), name("other")
	release, err := AcquireUserAs(one)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AcquireUserAs(one); !errors.Is(err, ErrUserHeld) {
		t.Errorf("the same name again: %v, want ErrUserHeld", err)
	}
	letGo, err := AcquireUserAs(other)
	if err != nil {
		t.Fatalf("another name: %v", err)
	}
	if err := errors.Join(letGo(), release()); err != nil {
		t.Fatal(err)
	}
	again, err := AcquireUserAs(one)
	if err != nil {
		t.Fatalf("after the release: %v", err)
	}
	again()
}

func TestALinkInPlaceOfTheLockIsNotFollowed(t *testing.T) {
	dir, target := t.TempDir(), filepath.Join(t.TempDir(), "a document")
	if err := os.WriteFile(target, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, FileName)); err != nil {
		t.Skipf("this account can't make links: %v", err)
	}
	locksAndLetsGo(t, dir)
	if b, err := os.ReadFile(target); err != nil || string(b) != "mine" {
		t.Errorf("the target of the link holds %q, %v", b, err)
	}
}

func TestALockOpensAReparsePointItself(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := makeReparsePoint(path); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(path); err == nil {
		f.Close()
		t.Fatal("the file opens like any other, so this test shows nothing")
	}
	locksAndLetsGo(t, dir)
}

func locksAndLetsGo(t *testing.T, dir string) {
	t.Helper()
	release, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(dir); !errors.Is(err, ErrHeld) {
		t.Errorf("a second lock: %v", err)
	}
	if err := release(); err != nil {
		t.Error(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) > 0 {
		t.Errorf("%q stay", left)
	}
}

func makeReparsePoint(path string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	point := struct {
		tag            uint32
		size, reserved uint16
		owner          windows.GUID
		data           [4]byte
	}{tag: 0x1234, size: 4, owner: windows.GUID{Data1: 1}}
	var n uint32
	return windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, (*byte)(unsafe.Pointer(&point)), uint32(unsafe.Sizeof(point)), nil, 0, &n, nil)
}
