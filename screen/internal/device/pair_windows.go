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

const pairWriteMillis = 2000

type Pair struct {
	cmd, data       windows.Handle
	cmdLen, dataLen int
	inLen           int
	cmdOp, dataOp   *overlapped
	readOp          *overlapped
	stop            windows.Handle
	writeMu         sync.Mutex
	closed          atomic.Bool
	in              *inputQueue
	wg              sync.WaitGroup
}

func OpenPair(l *Layout) (*Pair, error) {
	cs, idx, err := l.look()
	if err != nil {
		return nil, err
	}
	cmd, data := cs[idx[0]], cs[idx[1]]
	hc, err := openRW(cmd.Path)
	if err != nil {
		return nil, fmt.Errorf("device: open the %s collection: %w", l.Parts[0].Name, err)
	}
	hd, err := openRW(data.Path)
	if err != nil {
		windows.CloseHandle(hc)
		return nil, fmt.Errorf("device: open the %s collection: %w", l.Parts[1].Name, err)
	}
	return newPair(hc, hd, cmd.InputLen, cmd.OutputLen, data.OutputLen)
}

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

func (p *Pair) CommandLen() int { return p.cmdLen }
func (p *Pair) DataLen() int    { return p.dataLen }
func (p *Pair) InputLen() int   { return p.inLen }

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

func (p *Pair) WriteCommand(report []byte) error {
	return p.write(p.cmd, p.cmdOp, p.cmdLen, report, "command")
}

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

func (p *Pair) Read(timeout time.Duration) ([]byte, error) {
	if p.closed.Load() {
		return nil, ErrClosed
	}
	return p.in.get(timeout)
}

func (p *Pair) Close() error {
	if !p.closed.CompareAndSwap(false, true) {
		return ErrClosed
	}
	windows.SetEvent(p.stop)
	p.in.close()
	p.wg.Wait()
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	if err := p.release(); err != nil {
		return fmt.Errorf("device: close: %w", err)
	}
	return nil
}
