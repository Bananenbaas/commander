// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"fmt"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

var procHidDFlushQueue = modHID.NewProc("HidD_FlushQueue")

const inOutWriteMillis = 1000

type InOut struct {
	h             windows.Handle
	inLen, outLen int

	writeOp, readOp *overlapped
	stop            windows.Handle

	mu     sync.Mutex
	closed bool
}

func OpenInOut(path string, inLen, outLen int) (*InOut, error) {
	if inLen <= 0 || outLen <= 0 {
		return nil, fmt.Errorf("device: a collection with %d byte input and %d byte output reports", inLen, outLen)
	}
	if err := procHidDFlushQueue.Find(); err != nil {
		return nil, fmt.Errorf("device: %w", err)
	}
	h, err := openRW(path)
	if err != nil {
		return nil, fmt.Errorf("device: open collection: %w", err)
	}
	return newInOut(h, inLen, outLen)
}

func newInOut(h windows.Handle, inLen, outLen int) (*InOut, error) {
	x := &InOut{h: h, inLen: inLen, outLen: outLen}
	var err error
	if x.stop, err = windows.CreateEvent(nil, 1, 0, nil); err == nil {
		if x.writeOp, err = newOverlapped(outLen); err == nil {
			x.readOp, err = newOverlapped(inLen)
		}
	}
	if err != nil {
		x.release()
		return nil, fmt.Errorf("device: %w", err)
	}
	return x, nil
}

func (x *InOut) release() error {
	var first error
	closeHandle := func(h windows.Handle) {
		if h == 0 || h == windows.InvalidHandle {
			return
		}
		if err := windows.CloseHandle(h); err != nil && first == nil {
			first = err
		}
	}
	closeHandle(x.h)
	for _, o := range []*overlapped{x.writeOp, x.readOp} {
		if o != nil {
			o.free()
		}
	}
	closeHandle(x.stop)
	return first
}

func (x *InOut) Flush() error {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.closed {
		return ErrClosed
	}
	r, _, e := procHidDFlushQueue.Call(uintptr(x.h))
	if err := callErr(byte(r) != 0, e, "HidD_FlushQueue"); err != nil {
		return ioErr("flush input reports", err, false)
	}
	return nil
}

func (x *InOut) Write(report []byte) error {
	if len(report) != x.outLen {
		return fmt.Errorf("device: an output report of %d bytes, want %d", len(report), x.outLen)
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.closed {
		return ErrClosed
	}
	copy(x.writeOp.buf, report)
	n, err := x.writeOp.do(x.h, true, inOutWriteMillis, x.stop)
	if err != nil {
		return ioErr("write output report", err, true)
	}
	if n != x.outLen {
		return fmt.Errorf("device: wrote %d of %d bytes", n, x.outLen)
	}
	return nil
}

func (x *InOut) Read(timeout time.Duration) ([]byte, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.closed {
		return nil, ErrClosed
	}
	clear(x.readOp.buf)
	n, err := x.readOp.do(x.h, false, uint32(millis(timeout, maxWaitMillis)), x.stop)
	if err != nil {
		return nil, ioErr("read input report", err, true)
	}
	return append([]byte(nil), x.readOp.buf[:n]...), nil
}

func (x *InOut) Close() error {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.closed {
		return ErrClosed
	}
	x.closed = true
	if err := x.release(); err != nil {
		return fmt.Errorf("device: close: %w", err)
	}
	return nil
}
