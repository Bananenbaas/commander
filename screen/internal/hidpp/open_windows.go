// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"errors"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// Open opens the mouse on its receiver. ErrNotFound when the receiver is
// not there; ErrUnsupported on other systems than Windows. It sends
// nothing: whether the mouse answers is for the caller to ask.
func Open() (*Device, error) {
	r, err := device.OpenReports(ReceiverVendor, ReceiverProduct)
	if errors.Is(err, device.ErrNoReports) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("hidpp: %w", err)
	}
	return New(receiver{r}, MouseIndex), nil
}

// receiver is the transport over the receiver's collections. It turns the
// device package's timeout into this package's.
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
