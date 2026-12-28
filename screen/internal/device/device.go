// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	VendorID  = 0x10F5
	ProductID = 0x5038
)

var (
	ErrNotFound     = errors.New("device: KB7 not found")
	ErrTimeout      = errors.New("device: timed out")
	ErrClosed       = errors.New("device: closed")
	ErrDisconnected = errors.New("device: keyboard disconnected")

	ErrMultiple = fmt.Errorf("%w: more than one KB7 connected", ErrNotFound)
)

func NoAnswer(err error) bool { return errors.Is(err, ErrTimeout) || osNoAnswer(err) }

func USBRelease(d Device) uint16 {
	if r, ok := d.(interface{ USBRelease() uint16 }); ok {
		return r.USBRelease()
	}
	return 0
}

type Device interface {
	SetFeature(b []byte) error
	GetFeature(id byte, n int) ([]byte, error)
	WriteStream(f [64]byte) error
	ReadStream(timeout time.Duration) ([64]byte, error)
	ReadInput(timeout time.Duration) ([]byte, error)
	Close() error
}

const (
	notifyReport byte = 0x03
	touchReport  byte = 0x33
)

func isInputReport(r []byte) bool {
	return len(r) > 0 && (r[0] == notifyReport || r[0] == touchReport)
}

const streamReportLen = 65

func disconnected(op string, cause error) error {
	if cause == nil {
		return fmt.Errorf("%w: %s", ErrDisconnected, op)
	}
	return fmt.Errorf("%w: %s: %w", ErrDisconnected, op, cause)
}

func checkFeatureLen(n, max int) error {
	if n < 1 {
		return fmt.Errorf("device: feature report of %d bytes", n)
	}
	if n > max {
		return fmt.Errorf("device: feature report of %d bytes, at most %d", n, max)
	}
	return nil
}

func retryLen(n int) int {
	if n <= 64 {
		return 64
	}
	return 1044
}

func readFeature(id byte, n, max int, get func(buf []byte) error) ([]byte, error) {
	buf := make([]byte, n)
	buf[0] = id
	err := get(buf)
	if err == nil {
		return buf, nil
	}
	rl := retryLen(n)
	if errors.Is(err, ErrDisconnected) || rl <= n || rl > max {
		return nil, err
	}
	long := make([]byte, rl)
	long[0] = id
	if get(long) != nil {
		return nil, err
	}
	return long[:n:n], nil
}

func millis(d time.Duration, max int64) int64 {
	if d <= 0 {
		return 0
	}
	ms := int64((d + time.Millisecond - 1) / time.Millisecond)
	return min(ms, max)
}

type role int

const (
	roleStream role = iota
	roleFeature
	roleNotify
	roleTouch
	numRoles
)

var kb7Layout = &Layout{
	Name: "KB7", Vendor: VendorID, Product: ProductID,
	Parts: []Part{
		roleStream:  {Name: "stream (0xff00)", UsagePage: 0xff00, Usage: 0x0001, InputLen: streamReportLen, OutputLen: streamReportLen, FeatureLens: []int{0, streamReportLen}},
		roleFeature: {Name: "feature (0xff03)", UsagePage: 0xff03, FeatureLens: []int{1044}},
		roleNotify:  {Name: "notification (0xff01)", UsagePage: 0xff01, InputLen: 8, FeatureLens: []int{0}},
		roleTouch:   {Name: "touch (0xff02)", UsagePage: 0xff02, InputLen: 12, FeatureLens: []int{0}},
	},
	KnownReleases: []uint16{0x0139, 0x0141},
	ShowVersion:   true,
	Absent:        ErrNotFound,
	Multiple:      ErrMultiple,
}

type inputQueue struct {
	reports chan []byte

	failOnce sync.Once
	failed   chan struct{}
	err      error

	closeOnce sync.Once
	done      chan struct{}
}

func newInputQueue() *inputQueue {
	return &inputQueue{
		reports: make(chan []byte, 64),
		failed:  make(chan struct{}),
		done:    make(chan struct{}),
	}
}

func (q *inputQueue) put(r []byte) bool {
	select {
	case q.reports <- r:
		return true
	case <-q.done:
		return false
	}
}

func (q *inputQueue) fail(err error) {
	q.failOnce.Do(func() {
		q.err = err
		close(q.failed)
	})
}

func (q *inputQueue) close() {
	q.closeOnce.Do(func() { close(q.done) })
}

func (q *inputQueue) get(timeout time.Duration) ([]byte, error) {
	select {
	case <-q.done:
		return nil, ErrClosed
	default:
	}
	select {
	case r := <-q.reports:
		return r, nil
	default:
	}
	if timeout <= 0 {
		select {
		case <-q.failed:
			return nil, q.err
		default:
			return nil, ErrTimeout
		}
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case r := <-q.reports:
		return r, nil
	case <-q.failed:
		return nil, q.err
	case <-q.done:
		return nil, ErrClosed
	case <-t.C:
		return nil, ErrTimeout
	}
}
