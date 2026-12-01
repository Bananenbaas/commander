// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"errors"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// Open opens the mouse: on its USB cable when it is plugged in that way,
// else on its receiver. A cable that cannot be opened falls back to the
// receiver; when that is not there either, the cable's error is returned.
// ErrNotFound when neither is there; ErrUnsupported on other systems than
// Windows. It sends nothing: whether the mouse answers is for the caller to
// ask.
func Open() (*Device, error) {
	w, werr := device.OpenReports(ReceiverVendor, WiredProduct)
	if werr == nil {
		return New(receiver{w}, WiredIndex), nil
	}
	r, err := device.OpenReports(ReceiverVendor, ReceiverProduct)
	switch {
	case err == nil:
		return New(receiver{r}, MouseIndex), nil
	case !errors.Is(werr, device.ErrNoReports):
		return nil, fmt.Errorf("hidpp: the mouse on its cable: %w", werr)
	case errors.Is(err, device.ErrNoReports):
		return nil, ErrNotFound
	}
	return nil, fmt.Errorf("hidpp: %w", err)
}

// OpenTransport opens the HID++ collections of the USB device with these
// ids, a receiver or a device on its cable, and sends nothing.
// device.ErrNoReports (wrapped) when the device has none.
func OpenTransport(vendor, product uint16) (Transport, error) {
	r, err := device.OpenReports(vendor, product)
	if err != nil {
		return nil, fmt.Errorf("hidpp: %w", err)
	}
	return receiver{r}, nil
}

// receiver is the transport over the HID++ collections of the receiver, or
// of the mouse on its cable. It turns the device package's timeout into this
// package's.
type receiver struct{ r *device.Reports }

func (a receiver) Write(report []byte) error { return a.r.Write(report) }
func (a receiver) Close() error              { return a.r.Close() }

func (a receiver) Read(timeout time.Duration) ([]byte, error) {
	b, err := a.r.Read(timeout)
	if errors.Is(err, device.ErrTimeout) {
		return nil, ErrTimeout
	}
	return b, err
}
