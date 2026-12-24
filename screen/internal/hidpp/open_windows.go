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
// ErrNotFound when neither is there, and with a device.LayoutError when the
// mouse on its cable lists other collections; ErrUnsupported on other
// systems than Windows. It sends nothing: whether the mouse answers is for
// the caller to ask.
func Open() (*Device, error) {
	return open(func(l *device.Layout) (Transport, error) {
		r, err := device.OpenReports(l)
		if err != nil {
			return nil, err
		}
		return receiver{r}, nil
	})
}

// OpenTransport opens the HID++ collections of the USB device with these
// ids, a receiver or a device on its cable, and sends nothing.
// device.ErrNoReports (wrapped) when the device has none.
func OpenTransport(vendor, product uint16) (Transport, error) {
	r, err := device.OpenReports(device.HIDPP("HID++ device", vendor, product))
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
