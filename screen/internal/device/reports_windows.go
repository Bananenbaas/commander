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

// reportWriteMillis bounds a write the receiver does not take.
const reportWriteMillis = 1000

// Reports is the open pair of HID++ collections of one USB device: the
// long one, which every request is written to, and the short one, on which
// a receiver answers for a device it cannot reach. Every input report of
// both is queued as it arrives; nothing is filtered.
type Reports struct {
	long, short windows.Handle // short is windows.InvalidHandle when there is none

	writeOp *overlapped
	readOps []*overlapped

	stop    windows.Handle // manual-reset event, set by Close
	writeMu sync.Mutex     // one write at a time
	closed  atomic.Bool
	in      *inputQueue
	wg      sync.WaitGroup // readers
}

// OpenReports finds the device with these ids and opens its HID++ long and
// (when it has one) short collection. ErrNoReports when it is not there.
func OpenReports(vendor, product uint16) (*Reports, error) {
	// A missing function would make LazyProc.Call panic.
	for _, p := range []*windows.LazyProc{
		procHidDGetHidGuid, procHidDGetAttributes, procHidDGetPreparsedData, procHidDFreePreparsedData, procHidPGetCaps,
		procSetupDiGetClassDevsW, procSetupDiEnumDeviceInterfaces, procSetupDiGetDeviceInterfaceDetailW, procSetupDiDestroyDeviceInfoList,
	} {
		if err := p.Find(); err != nil {
			return nil, fmt.Errorf("device: %w", err)
		}
	}
	paths, err := hidPaths()
	if err != nil {
		return nil, fmt.Errorf("device: list HID devices: %w", err)
	}
	var found []string
	var cs []collection
	for _, p := range paths {
		if !matchesID(p, vendor, product) {
			continue
		}
		if c, ok := describeID(p, vendor, product); ok {
			found = append(found, p)
			cs = append(cs, c)
		}
	}
	li, si, err := pickReports(cs)
	if err != nil {
		return nil, err
	}
	long, err := openRW(found[li])
	if err != nil {
		return nil, fmt.Errorf("device: open HID++ long collection: %w", err)
	}
	short := windows.InvalidHandle
	if si >= 0 {
		if short, err = openRW(found[si]); err != nil {
			windows.CloseHandle(long)
			return nil, fmt.Errorf("device: open HID++ short collection: %w", err)
		}
	}
	return newReports(long, short)
}

// newReports takes over the open collections (short may be
// windows.InvalidHandle) and starts one reader per collection, each keeping
// a read outstanding. On error it closes them.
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

// release closes every handle and event. No operation may be in flight.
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

// read keeps one read outstanding on a collection and queues every report
// it receives.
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

// Write sends one 20 byte report on the long collection, waiting at most a
// second for the receiver to take it.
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

// Read returns the next input report of either collection, report ID
// first, waiting at most timeout. ErrTimeout when none arrives.
func (r *Reports) Read(timeout time.Duration) ([]byte, error) {
	if r.closed.Load() {
		return nil, ErrClosed
	}
	return r.in.get(timeout)
}

// Close releases both collections. Calls after Close return ErrClosed.
func (r *Reports) Close() error {
	if !r.closed.CompareAndSwap(false, true) {
		return ErrClosed
	}
	windows.SetEvent(r.stop) // interrupts every waiting operation
	r.in.close()
	r.wg.Wait()
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	if err := r.release(); err != nil {
		return fmt.Errorf("device: close: %w", err)
	}
	return nil
}
