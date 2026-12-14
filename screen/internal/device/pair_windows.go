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

// pairWriteMillis bounds a write the device does not take.
const pairWriteMillis = 2000

// Pair is the open command and data collections of one USB device, such as
// the Mountain DisplayPad's: commands go out and their answers come in on
// the command collection, bulk data goes out on the data collection. Every
// handle uses overlapped I/O, so a write never waits for the read that is
// kept outstanding on the command collection, and every wait has a limit.
// Every input report of the command collection is queued as it arrives;
// nothing is filtered.
type Pair struct {
	cmd, data       windows.Handle
	cmdLen, dataLen int
	inLen           int
	cmdOp, dataOp   *overlapped
	readOp          *overlapped
	stop            windows.Handle // manual-reset event, set by Close
	writeMu         sync.Mutex     // one write at a time
	closed          atomic.Bool
	in              *inputQueue
	wg              sync.WaitGroup // the reader
}

// OpenPair finds the device with these ids and opens its command
// collection (usage cmd) and its data collection (usage data). It sends
// nothing. ErrNoReports when the device is not connected or lacks one of
// them.
func OpenPair(vendor, product uint16, cmd, data Usage) (*Pair, error) {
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
	ci, di, err := pickPair(cs, cmd, data)
	if err != nil {
		return nil, err
	}
	hc, err := openRW(found[ci])
	if err != nil {
		return nil, fmt.Errorf("device: open the %v collection: %w", cmd, err)
	}
	hd, err := openRW(found[di])
	if err != nil {
		windows.CloseHandle(hc)
		return nil, fmt.Errorf("device: open the %v collection: %w", data, err)
	}
	return newPair(hc, hd, cs[ci].InputLen, cs[ci].OutputLen, cs[di].OutputLen)
}

// newPair takes over the open collections and starts the reader of the
// command collection. Lengths include the report ID. On error it closes
// them.
func newPair(cmd, data windows.Handle, inLen, cmdLen, dataLen int) (*Pair, error) {
	p := &Pair{cmd: cmd, data: data, inLen: inLen, cmdLen: cmdLen, dataLen: dataLen, in: newInputQueue()}
	var err error
	if p.stop, err = windows.CreateEvent(nil, 1, 0, nil); err == nil {
		if p.cmdOp, err = newOverlapped(cmdLen); err == nil {
			if p.dataOp, err = newOverlapped(dataLen); err == nil {
				p.readOp, err = newOverlapped(inLen)
			}
		}
	}
	if err != nil {
		p.release()
		return nil, fmt.Errorf("device: %w", err)
	}
	p.wg.Add(1)
	panics.Go(p.read)
	return p, nil
}

// CommandLen and DataLen are the lengths of an output report of the
// command and the data collection, report ID included; InputLen that of an
// input report of the command collection.
func (p *Pair) CommandLen() int { return p.cmdLen }
func (p *Pair) DataLen() int    { return p.dataLen }
func (p *Pair) InputLen() int   { return p.inLen }

// release closes every handle and event. No operation may be in flight.
func (p *Pair) release() error {
	var first error
	closeHandle := func(h windows.Handle) {
		if h == 0 || h == windows.InvalidHandle {
			return
		}
		if err := windows.CloseHandle(h); err != nil && first == nil {
			first = err
		}
	}
	closeHandle(p.cmd)
	closeHandle(p.data)
	for _, o := range []*overlapped{p.cmdOp, p.dataOp, p.readOp} {
		if o != nil {
			o.free()
		}
	}
	closeHandle(p.stop)
	return first
}

// read keeps one read outstanding on the command collection and queues
// every report it receives.
func (p *Pair) read() {
	defer p.wg.Done()
	o := p.readOp
	for {
		n, err := o.do(p.cmd, false, windows.INFINITE, p.stop)
		if errors.Is(err, errStopped) {
			return
		}
		if err != nil {
			p.in.fail(ioErr("read input report", err, true))
			return
		}
		if n == 0 {
			continue
		}
		rep := append([]byte(nil), o.buf[:n]...)
		clear(o.buf)
		if !p.in.put(rep) {
			return
		}
	}
}

// WriteCommand sends one output report on the command collection: report
// ID first, CommandLen bytes.
func (p *Pair) WriteCommand(report []byte) error {
	return p.write(p.cmd, p.cmdOp, p.cmdLen, report, "command")
}

// WriteData sends one output report on the data collection: report ID
// first, DataLen bytes.
func (p *Pair) WriteData(report []byte) error {
	return p.write(p.data, p.dataOp, p.dataLen, report, "data")
}

func (p *Pair) write(h windows.Handle, o *overlapped, n int, report []byte, what string) error {
	if len(report) != n {
		return fmt.Errorf("device: a %s report of %d bytes, want %d", what, len(report), n)
	}
	if p.closed.Load() {
		return ErrClosed
	}
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	if p.closed.Load() {
		return ErrClosed
	}
	copy(o.buf, report)
	got, err := o.do(h, true, pairWriteMillis, p.stop)
	if err != nil {
		return ioErr("write "+what+" report", err, true)
	}
	if got != n {
		return fmt.Errorf("device: wrote %d of %d %s bytes", got, n, what)
	}
	return nil
}

// Read returns the next input report of the command collection, report ID
// first, waiting at most timeout. ErrTimeout when none arrives.
func (p *Pair) Read(timeout time.Duration) ([]byte, error) {
	if p.closed.Load() {
		return nil, ErrClosed
	}
	return p.in.get(timeout)
}

// Close releases both collections. Calls after Close return ErrClosed.
func (p *Pair) Close() error {
	if !p.closed.CompareAndSwap(false, true) {
		return ErrClosed
	}
	windows.SetEvent(p.stop) // interrupts every waiting operation
	p.in.close()
	p.wg.Wait()
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	if err := p.release(); err != nil {
		return fmt.Errorf("device: close: %w", err)
	}
	return nil
}
