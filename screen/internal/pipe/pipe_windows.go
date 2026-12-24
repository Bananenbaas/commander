// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package pipe

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const bufferSize = 64 * 1024

var procWaitNamedPipe = windows.NewLazySystemDLL("kernel32.dll").NewProc("WaitNamedPipeW")

func userSID() (string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("pipe: read the user of this process: %w", err)
	}
	return user.User.Sid.String(), nil
}

type Listener struct {
	name string
	sa   *windows.SecurityAttributes
	quit windows.Handle

	mu      sync.Mutex
	closed  bool
	next    windows.Handle
	active  sync.WaitGroup
	pending map[*windows.Overlapped]struct{}
}

func Listen(name string) (*Listener, error) {
	sid, err := userSID()
	if err != nil {
		return nil, err
	}
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;;GA;;;" + sid + ")")
	if err != nil {
		return nil, fmt.Errorf("pipe: build the security descriptor: %w", err)
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	l := &Listener{name: name, sa: sa, pending: make(map[*windows.Overlapped]struct{})}
	first, err := l.instance(true)
	if err != nil {
		return nil, err
	}
	quit, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(first)
		return nil, fmt.Errorf("pipe: create an event: %w", err)
	}
	l.next, l.quit = first, quit
	return l, nil
}

func (l *Listener) instance(first bool) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(l.name)
	if err != nil {
		return 0, fmt.Errorf("pipe: %q: %w", l.name, err)
	}
	flags := uint32(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_OVERLAPPED)
	if first {
		flags |= windows.FILE_FLAG_FIRST_PIPE_INSTANCE
	}
	mode := uint32(windows.PIPE_TYPE_BYTE | windows.PIPE_READMODE_BYTE |
		windows.PIPE_WAIT | windows.PIPE_REJECT_REMOTE_CLIENTS)
	h, err := windows.CreateNamedPipe(name, flags, mode,
		windows.PIPE_UNLIMITED_INSTANCES, bufferSize, bufferSize, 0, l.sa)
	if err != nil {
		return 0, fmt.Errorf("pipe: create %s: %w", l.name, err)
	}
	return h, nil
}

func (l *Listener) Accept() (io.ReadWriteCloser, error) {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil, ErrClosed
	}
	h := l.next
	l.next = 0
	if h == 0 {
		var err error
		if h, err = l.instance(false); err != nil {
			l.mu.Unlock()
			return nil, err
		}
	}
	l.active.Add(1)
	l.mu.Unlock()
	defer l.active.Done()

	if err := l.connect(h); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		windows.CloseHandle(h)
		return nil, ErrClosed
	}
	if next, err := l.instance(false); err == nil {
		l.next = next
	}
	return os.NewFile(uintptr(h), l.name), nil
}

func (l *Listener) connect(h windows.Handle) error {
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return fmt.Errorf("pipe: create an event: %w", err)
	}
	defer windows.CloseHandle(ev)
	ov := &windows.Overlapped{HEvent: ev}
	l.mu.Lock()
	l.pending[ov] = struct{}{}
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		delete(l.pending, ov)
		l.mu.Unlock()
	}()
	err = windows.ConnectNamedPipe(h, ov)
	switch {
	case err == nil, errors.Is(err, windows.ERROR_PIPE_CONNECTED):
		return nil
	case !errors.Is(err, windows.ERROR_IO_PENDING):
		return fmt.Errorf("pipe: wait for a client on %s: %w", l.name, err)
	}
	which, err := windows.WaitForMultipleObjects([]windows.Handle{ev, l.quit}, false, windows.INFINITE)
	if err != nil || which != windows.WAIT_OBJECT_0 {
		windows.CancelIoEx(h, ov)
		var n uint32
		windows.GetOverlappedResult(h, ov, &n, true)
		if err != nil {
			return fmt.Errorf("pipe: wait for a client on %s: %w", l.name, err)
		}
		return ErrClosed
	}
	var n uint32
	if err := windows.GetOverlappedResult(h, ov, &n, false); err != nil {
		return fmt.Errorf("pipe: wait for a client on %s: %w", l.name, err)
	}
	return nil
}

func checkHandleOwner(h windows.Handle, user *windows.SID) error {
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("read the owner: %w", err)
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return fmt.Errorf("read the owner: %w", err)
	}
	return checkOwner(owner, user)
}

func checkOwner(owner, user *windows.SID) error {
	if owner == nil || user == nil || !owner.Equals(user) {
		return fmt.Errorf("%w (owner %v)", ErrNotOurs, owner)
	}
	return nil
}

func (l *Listener) Close() error {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil
	}
	l.closed = true
	windows.SetEvent(l.quit)
	if l.next != 0 {
		windows.CloseHandle(l.next)
		l.next = 0
	}
	l.mu.Unlock()
	l.active.Wait()
	return windows.CloseHandle(l.quit)
}

func Dial(name string, timeout time.Duration) (io.ReadWriteCloser, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, fmt.Errorf("pipe: %q: %w", name, err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("pipe: read the user of this process: %w", err)
	}
	deadline := time.Now().Add(timeout)
	for {
		h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil,
			windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
		if err == nil {
			if err := checkHandleOwner(h, user.User.Sid); err != nil {
				windows.CloseHandle(h)
				return nil, fmt.Errorf("pipe: open %s: %w", name, err)
			}
			return os.NewFile(uintptr(h), name), nil
		}
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) {
			return nil, fmt.Errorf("pipe: open %s: %w", name, err)
		}
		left := time.Until(deadline)
		if left <= 0 {
			return nil, fmt.Errorf("pipe: open %s: no free instance within %v", name, timeout)
		}
		ms := uint32(left.Milliseconds())
		if ms == 0 {
			ms = 1
		}
		procWaitNamedPipe.Call(uintptr(unsafe.Pointer(p)), uintptr(ms))
	}
}
