// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	hidrawClass = "/sys/class/hidraw"

	streamWriteTimeout = 5 * time.Second
	maxPollMillis      = 1<<31 - 1
	frameLen           = 64
	readBufLen         = 256
)

var errHangup = errors.New("hang-up")

func readiness(revents int16) (readable bool, err error) {
	switch {
	case revents&unix.POLLIN != 0:
		return true, nil
	case revents&(unix.POLLERR|unix.POLLHUP) != 0:
		return false, errHangup
	case revents&unix.POLLNVAL != 0:
		return false, unix.EBADF
	}
	return false, nil
}

func osNoAnswer(error) bool { return false }

func ioErr(op string, err error) error {
	switch {
	case errors.Is(err, ErrTimeout), errors.Is(err, unix.ETIMEDOUT):
		return ErrTimeout
	case errors.Is(err, ErrClosed):
		return ErrClosed
	case errors.Is(err, errHangup), errors.Is(err, unix.EIO), errors.Is(err, unix.ENODEV):
		return disconnected(op, err)
	}
	return fmt.Errorf("device: %s: %w", op, err)
}

func Open() (Device, error) {
	nodes, err := findHidraw(hidrawClass, filepath.EvalSymlinks)
	if err != nil {
		return nil, err
	}
	streamPath, ctrlPath, err := pickNodes(nodes)
	if err != nil {
		return nil, err
	}
	stream, err := openNode(streamPath)
	if err != nil {
		return nil, err
	}
	ctrl, err := openNode(ctrlPath)
	if err != nil {
		unix.Close(stream)
		return nil, err
	}
	return newLinuxDevice(stream, ctrl)
}

func openNode(path string) (int, error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, unix.EACCES) {
			return -1, fmt.Errorf("device: open %s: %w (a udev rule must give this user access)", path, err)
		}
		return -1, fmt.Errorf("device: open %s: %w", path, err)
	}
	return fd, nil
}

type linuxDevice struct {
	stream, ctrl int
	wake         int

	ioMu   sync.Mutex
	closed atomic.Bool
	in     *inputQueue
	wg     sync.WaitGroup
}

func newLinuxDevice(stream, ctrl int) (*linuxDevice, error) {
	wake, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		unix.Close(stream)
		unix.Close(ctrl)
		return nil, fmt.Errorf("device: eventfd: %w", err)
	}
	d := &linuxDevice{stream: stream, ctrl: ctrl, wake: wake, in: newInputQueue()}
	d.wg.Add(1)
	panics.Go(d.readInput)
	return d, nil
}

func (d *linuxDevice) readInput() {
	defer d.wg.Done()
	buf := make([]byte, readBufLen)
	for {
		n, err := d.read(d.ctrl, buf, -1)
		if errors.Is(err, ErrClosed) {
			return
		}
		if err != nil {
			d.in.fail(ioErr("read input", err))
			return
		}
		var r []byte
		if isInputReport(buf[:n]) {
			r = append(r, buf[:n]...)
		}
		clear(buf[:n])
		if r != nil && !d.in.put(r) {
			return
		}
	}
}

func (d *linuxDevice) read(fd int, buf []byte, timeout time.Duration) (int, error) {
	deadline := time.Now().Add(timeout)
	for {
		ms := -1
		if timeout >= 0 {
			ms = int(millis(time.Until(deadline), maxPollMillis))
		}
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}, {Fd: int32(d.wake), Events: unix.POLLIN}}
		if _, err := unix.Poll(fds, ms); err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return 0, err
		}
		if fds[1].Revents != 0 {
			return 0, ErrClosed
		}
		readable, err := readiness(fds[0].Revents)
		if err != nil {
			return 0, err
		}
		if readable {
			n, err := unix.Read(fd, buf)
			switch {
			case errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR):
				continue
			case err != nil:
				return 0, err
			case n == 0:
				return 0, errHangup
			}
			return n, nil
		}
		if timeout >= 0 && !time.Now().Before(deadline) {
			return 0, ErrTimeout
		}
	}
}

func (d *linuxDevice) lock() error {
	if d.closed.Load() {
		return ErrClosed
	}
	d.ioMu.Lock()
	if d.closed.Load() {
		d.ioMu.Unlock()
		return ErrClosed
	}
	return nil
}

func ioctl(fd int, req uint32, buf []byte) (int, error) {
	r, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(req), uintptr(unsafe.Pointer(&buf[0])))
	if e != 0 {
		return 0, e
	}
	return int(r), nil
}

func (d *linuxDevice) SetFeature(b []byte) error {
	if err := checkFeatureLen(len(b), maxIoctlLen); err != nil {
		return err
	}
	if err := d.lock(); err != nil {
		return err
	}
	defer d.ioMu.Unlock()
	buf := append([]byte(nil), b...)
	if _, err := ioctl(d.ctrl, hidioc(hidiocSFeature, len(buf)), buf); err != nil {
		return ioErr(fmt.Sprintf("set feature report 0x%02x", b[0]), err)
	}
	return nil
}

func (d *linuxDevice) GetFeature(id byte, n int) ([]byte, error) {
	return d.readFeature(id, n, nil)
}

func (d *linuxDevice) readFeature(id byte, n int, trace *Trace) ([]byte, error) {
	if err := checkFeatureLen(n, maxIoctlLen); err != nil {
		return nil, err
	}
	if err := d.lock(); err != nil {
		return nil, err
	}
	defer d.ioMu.Unlock()
	return readFeature(id, n, maxIoctlLen, trace.featureReads(id, func(buf []byte) error {
		if _, err := ioctl(d.ctrl, hidioc(hidiocGFeature, len(buf)), buf); err != nil {
			return ioErr(fmt.Sprintf("get feature report 0x%02x", id), err)
		}
		return nil
	}))
}

func (d *linuxDevice) WriteStream(f [64]byte) error {
	if err := d.lock(); err != nil {
		return err
	}
	defer d.ioMu.Unlock()
	var buf [1 + frameLen]byte
	copy(buf[1:], f[:])
	deadline := time.Now().Add(streamWriteTimeout)
	for {
		n, err := unix.Write(d.stream, buf[:])
		switch {
		case errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR):
			if !time.Now().Before(deadline) {
				return ErrTimeout
			}
			if err := d.waitWritable(deadline); err != nil {
				return ioErr("write stream", err)
			}
			continue
		case err != nil:
			return ioErr("write stream", err)
		case n != len(buf):
			return fmt.Errorf("device: wrote %d of %d stream bytes", n, len(buf))
		}
		return nil
	}
}

func (d *linuxDevice) waitWritable(deadline time.Time) error {
	fds := []unix.PollFd{{Fd: int32(d.stream), Events: unix.POLLOUT}, {Fd: int32(d.wake), Events: unix.POLLIN}}
	if _, err := unix.Poll(fds, int(millis(time.Until(deadline), maxPollMillis))); err != nil && !errors.Is(err, unix.EINTR) {
		return err
	}
	if fds[1].Revents != 0 {
		return ErrClosed
	}
	if fds[0].Revents&(unix.POLLERR|unix.POLLHUP) != 0 {
		return errHangup
	}
	return nil
}

func (d *linuxDevice) ReadStream(timeout time.Duration) ([64]byte, error) {
	var f [64]byte
	if err := d.lock(); err != nil {
		return f, err
	}
	defer d.ioMu.Unlock()
	if timeout < 0 {
		timeout = 0
	}
	buf := make([]byte, readBufLen)
	n, err := d.read(d.stream, buf, timeout)
	switch {
	case err != nil:
		return f, ioErr("read stream", err)
	case n != frameLen:
		return f, fmt.Errorf("device: stream report of %d bytes, want %d", n, frameLen)
	}
	copy(f[:], buf)
	return f, nil
}

func (d *linuxDevice) ReadInput(timeout time.Duration) ([]byte, error) {
	if d.closed.Load() {
		return nil, ErrClosed
	}
	return d.in.get(timeout)
}

func (d *linuxDevice) Close() error {
	if !d.closed.CompareAndSwap(false, true) {
		return ErrClosed
	}
	var one [8]byte
	binary.NativeEndian.PutUint64(one[:], 1)
	unix.Write(d.wake, one[:])
	d.in.close()
	d.wg.Wait()
	d.ioMu.Lock()
	defer d.ioMu.Unlock()
	var first error
	for _, fd := range []int{d.stream, d.ctrl, d.wake} {
		if err := unix.Close(fd); err != nil && first == nil {
			first = err
		}
	}
	if first != nil {
		return fmt.Errorf("device: close: %w", first)
	}
	return nil
}
