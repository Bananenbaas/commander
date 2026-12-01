// SPDX-License-Identifier: GPL-2.0-or-later

// Package hidpp speaks HID++ 2.0, Logitech's protocol for its mice and
// receivers, over a transport that moves whole reports. It sends one request
// at a time, matches the answer or the error report to it, looks features up
// by their id once per connection, and has only the calls Commander uses for
// the G703. It does not open anything itself on other systems than Windows.
//
// The report layout, the function numbers and the error reports follow
// libratbag (src/hidpp20.c and src/hidpp20.h, MIT licence,
// github.com/libratbag/libratbag) and were checked on the owner's mouse.
package hidpp

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// Report IDs and lengths.
const (
	ReportShort byte = 0x10 // 7 bytes
	ReportLong  byte = 0x11 // 20 bytes
	ShortLen         = 7
	LongLen          = 20
	// SoftwareID is the low half of byte 3 of every request. Answers carry
	// it back, which tells them apart from other software's traffic.
	SoftwareID byte = 0x0a
)

// The features used, by id.
const (
	FeatureSet             uint16 = 0x0001
	FeatureName            uint16 = 0x0005
	FeatureBatteryVoltage  uint16 = 0x1001
	FeatureAdjustableDPI   uint16 = 0x2201
	FeatureReportRate      uint16 = 0x8060
	FeatureOnboardProfiles uint16 = 0x8100
)

// The onboard modes.
const (
	ModeOnboard byte = 0x01 // the mouse uses its own memory
	ModeHost    byte = 0x02 // software is in charge
)

// The receiver and the mouse's place on it.
const (
	ReceiverVendor  = 0x046d
	ReceiverProduct = 0xc539
	MouseIndex      = 1
)

// The mouse on its USB cable: then it has its own USB ids, answers HID++
// itself as device index 0xff, and does not answer through the receiver
// (measured 2026-12-01: the receiver gave HID++ 1.0 error 9 for index 1).
const (
	WiredProduct = 0xc090
	WiredIndex   = 0xff
)

// maxParams is the number of parameter bytes a long report carries.
const maxParams = LongLen - 4

// Transport moves whole reports, report ID first.
type Transport interface {
	Write(report []byte) error
	// Read returns the next input report of either collection, waiting at
	// most timeout; ErrTimeout when none arrives.
	Read(timeout time.Duration) ([]byte, error)
	Close() error
}

var (
	ErrTimeout     = errors.New("hidpp: no answer")
	ErrNotFound    = errors.New("hidpp: receiver not found")
	ErrUnsupported = errors.New("hidpp: the mouse is not supported on this system")
	ErrNoFeature   = errors.New("hidpp: the device does not have the feature")
)

// Error is an error report that answers a request.
type Error struct {
	Legacy   bool // a HID++ 1.0 error (sub id 8f), as the receiver gives it
	Feature  byte // the feature index of the request
	Function byte
	Code     byte
}

func (e *Error) Error() string {
	v := "2.0"
	if e.Legacy {
		v = "1.0"
	}
	return fmt.Sprintf("hidpp: HID++ %s error code %d (feature index %d, function %d)", v, e.Code, e.Feature, e.Function)
}

// Device is one HID++ 2.0 device on a transport: the mouse at its index on
// the receiver. Its methods may be called from several goroutines; requests
// go out one at a time.
type Device struct {
	// Wait is how long a request waits for its answer; New sets 4 s.
	Wait time.Duration

	t     Transport
	index byte

	mu       sync.Mutex      // one request at a time
	features map[uint16]byte // feature index by id, 0 for a missing feature
}

// New returns the device at index on t. It sends nothing.
func New(t Transport, index byte) *Device {
	return &Device{Wait: 4 * time.Second, t: t, index: index, features: map[uint16]byte{}}
}

// Close closes the transport.
func (d *Device) Close() error {
	return d.t.Close()
}

// Request sends one request to the feature at index and returns the 16
// parameter bytes of its answer.
func (d *Device) Request(index, function byte, params ...byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.request(index, function, params...)
}

// request is Request with d.mu held.
func (d *Device) request(index, function byte, params ...byte) ([]byte, error) {
	if len(params) > maxParams {
		return nil, fmt.Errorf("hidpp: %d parameters, at most %d", len(params), maxParams)
	}
	if function > 0x0f {
		return nil, fmt.Errorf("hidpp: function %d does not fit", function)
	}
	// What is already queued belongs to earlier traffic.
	for {
		_, err := d.t.Read(0)
		if errors.Is(err, ErrTimeout) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("hidpp: read: %w", err)
		}
	}

	fn := function<<4 | SoftwareID
	req := make([]byte, LongLen)
	req[0], req[1], req[2], req[3] = ReportLong, d.index, index, fn
	copy(req[4:], params)
	if err := d.t.Write(req); err != nil {
		return nil, fmt.Errorf("hidpp: write: %w", err)
	}

	deadline := time.Now().Add(d.Wait)
	for {
		r, err := d.t.Read(max(time.Until(deadline), 0))
		if errors.Is(err, ErrTimeout) {
			return nil, ErrTimeout
		}
		if err != nil {
			return nil, fmt.Errorf("hidpp: read: %w", err)
		}
		if answer, ok, err := d.match(r, index, fn); ok {
			return answer, err
		}
		if !time.Now().Before(deadline) {
			return nil, ErrTimeout
		}
	}
}

// match reports whether r answers the request to the feature at index with
// the function and software id fn: its parameters, or the error it reports.
// Every other report (another software id, another device index, a
// notification) is not an answer.
func (d *Device) match(r []byte, index, fn byte) ([]byte, bool, error) {
	if len(r) < 4 || r[1] != d.index {
		return nil, false, nil
	}
	if r[2] == index && r[3] == fn {
		answer := make([]byte, maxParams)
		copy(answer, r[4:])
		return answer, true, nil
	}
	if len(r) >= 6 && (r[2] == 0xff || r[2] == 0x8f) && r[3] == index && r[4] == fn {
		return nil, true, &Error{Legacy: r[2] == 0x8f, Feature: index, Function: fn >> 4, Code: r[5]}
	}
	return nil, false, nil
}
