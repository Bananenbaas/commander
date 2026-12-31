// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"bytes"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Source: src/hidpp20.c and src/hidpp20.h, libratbag (github.com/libratbag/libratbag, MIT)
const (
	ReportShort byte = 0x10
	ReportLong  byte = 0x11
	ShortLen         = 7
	LongLen          = 20
	SoftwareID  byte = 0x0a
)

const (
	FeatureSet             uint16 = 0x0001
	FeatureName            uint16 = 0x0005
	FeatureBatteryVoltage  uint16 = 0x1001
	FeatureAdjustableDPI   uint16 = 0x2201
	FeatureReportRate      uint16 = 0x8060
	FeatureOnboardProfiles uint16 = 0x8100
)

const (
	ModeOnboard byte = 0x01
	ModeHost    byte = 0x02
)

const (
	ReceiverVendor  = 0x046d
	ReceiverProduct = 0xc539
	MouseIndex      = 1
)

const (
	WiredProduct = 0xc090
	WiredIndex   = 0xff
)

const maxParams = LongLen - 4

type Transport interface {
	Write(report []byte) error
	Read(timeout time.Duration) ([]byte, error)
	Close() error
}

var (
	ErrTimeout     = errors.New("hidpp: no answer")
	ErrNotFound    = errors.New("hidpp: receiver not found")
	ErrUnsupported = errors.New("hidpp: the mouse is not supported on this system")
	ErrNoFeature   = errors.New("hidpp: the device does not have the feature")
)

type Error struct {
	Legacy   bool
	Feature  byte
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

type Device struct {
	Wait time.Duration

	t     Transport
	index byte

	mu       sync.Mutex
	features map[uint16]byte
}

func New(t Transport, index byte) *Device {
	return &Device{Wait: 4 * time.Second, t: t, index: index, features: map[uint16]byte{}}
}

func (d *Device) Close() error {
	return d.t.Close()
}

func (d *Device) Request(index, function byte, params ...byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.request(index, function, params...)
}

func (d *Device) Ask(index, function byte, params ...byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ask(index, function, params...)
}

func (d *Device) request(index, function byte, params ...byte) ([]byte, error) {
	got, err := d.ask(index, function, params...)
	if err != nil {
		return nil, err
	}
	answer := make([]byte, maxParams)
	copy(answer, got)
	return answer, nil
}

func (d *Device) ask(index, function byte, params ...byte) ([]byte, error) {
	if len(params) > maxParams {
		return nil, fmt.Errorf("hidpp: %d parameters, at most %d", len(params), maxParams)
	}
	if function > 0x0f {
		return nil, fmt.Errorf("hidpp: function %d does not fit", function)
	}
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

func (d *Device) match(r []byte, index, fn byte) ([]byte, bool, error) {
	if len(r) < 4 || r[1] != d.index {
		return nil, false, nil
	}
	if r[2] == index && r[3] == fn {
		return bytes.Clone(r[4:]), true, nil
	}
	if len(r) >= 6 && (r[2] == 0xff || r[2] == 0x8f) && r[3] == index && r[4] == fn {
		return nil, true, &Error{Legacy: r[2] == 0x8f, Feature: index, Function: fn >> 4, Code: r[5]}
	}
	return nil, false, nil
}
