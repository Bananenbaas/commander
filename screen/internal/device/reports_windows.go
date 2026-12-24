// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const reportWriteMillis = 1000

type Reports struct {
	long, short windows.Handle

	writeOp *overlapped
	readOps []*overlapped

	stop    windows.Handle
	writeMu sync.Mutex
	closed  atomic.Bool
	in      *inputQueue
	wg      sync.WaitGroup
}

func OpenReports(l *Layout) (*Reports, error) {
	cs, idx, err := l.look()
	if err != nil {
		return nil, err
	}
	long, err := openRW(cs[idx[0]].Path)
	if err != nil {
		return nil, fmt.Errorf("device: open HID++ long collection: %w", err)
	}
	short := windows.InvalidHandle
	if si := idx[1]; si >= 0 {
		if short, err = openRW(cs[si].Path); err != nil {
			windows.CloseHandle(long)
			return nil, fmt.Errorf("device: open HID++ short collection: %w", err)
		}
	}
	return newReports(long, short)
}

func newReports(long, short windows.Handle) (*Reports, error) {
	r := &Reports{long: long, short: short, in: newInputQueue()}
	if err := r.prepare(); err != nil {
		r.release()
		return nil, fmt.Errorf("device: %w", err)
	}
	r.wg.Add(1)
	long, op := r.long, r.readOps[0]
	go func() { defer panics.Log(); r.read(long, op) }()
	if r.hasShort() {
		r.wg.Add(1)
		short, op := r.short, r.readOps[1]
		go func() { defer panics.Log(); r.read(short, op) }()
	}
	return r, nil
}

func (r *Reports) hasShort() bool {
	return r.short != 0 && r.short != windows.InvalidHandle
}

func (r *Reports) prepare() error {
	var err error
	if r.stop, err = windows.CreateEvent(nil, 1, 0, nil); err != nil {
		return err
	}
	if r.writeOp, err = newOverlapped(hidppLongLen); err != nil {
		return err
	}
	o, err := newOverlapped(hidppLongLen)
	if err != nil {
		return err
	}
	r.readOps = append(r.readOps, o)
	if r.hasShort() {
		if o, err = newOverlapped(hidppShortLen); err != nil {
			return err
		}
		r.readOps = append(r.readOps, o)
	}
	return nil
}

func (r *Reports) release() error {
	var first error
	closeHandle := func(h windows.Handle) {
		if h == 0 || h == windows.InvalidHandle {
			return
		}
		if err := windows.CloseHandle(h); err != nil && first == nil {
			first = err
		}
	}
	closeHandle(r.long)
	closeHandle(r.short)
	for _, o := range append([]*overlapped{r.writeOp}, r.readOps...) {
		if o != nil {
			o.free()
		}
	}
	closeHandle(r.stop)
	return first
}

func (r *Reports) read(h windows.Handle, o *overlapped) {
	defer r.wg.Done()
	for {
		n, err := o.do(h, false, windows.INFINITE, r.stop)
		if errors.Is(err, errStopped) {
			return
		}
		if err != nil {
			r.in.fail(ioErr("read HID++ report", err, true))
			return
		}
		if n == 0 {
			continue
		}
		rep := append([]byte(nil), o.buf[:n]...)
		clear(o.buf)
		if !r.in.put(rep) {
			return
		}
	}
}

func (r *Reports) Write(report []byte) error {
	if len(report) != hidppLongLen {
		return fmt.Errorf("device: a HID++ report of %d bytes, want %d", len(report), hidppLongLen)
	}
	if r.closed.Load() {
		return ErrClosed
	}
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	if r.closed.Load() {
		return ErrClosed
	}
	copy(r.writeOp.buf, report)
	n, err := r.writeOp.do(r.long, true, reportWriteMillis, r.stop)
	if err != nil {
		return ioErr("write HID++ report", err, true)
	}
	if n != hidppLongLen {
		return fmt.Errorf("device: wrote %d of %d HID++ bytes", n, hidppLongLen)
	}
	return nil
}

func (r *Reports) Read(timeout time.Duration) ([]byte, error) {
	if r.closed.Load() {
		return nil, ErrClosed
	}
	return r.in.get(timeout)
}

func (r *Reports) Close() error {
	if !r.closed.CompareAndSwap(false, true) {
		return ErrClosed
	}
	windows.SetEvent(r.stop)
	r.in.close()
	r.wg.Wait()
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	if err := r.release(); err != nil {
		return fmt.Errorf("device: close: %w", err)
	}
	return nil
}
