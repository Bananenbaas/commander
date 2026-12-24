// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"errors"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func Open() (*Device, error) {
	return open(func(l *device.Layout) (Transport, error) {
		r, err := device.OpenReports(l)
		if err != nil {
			return nil, err
		}
		return receiver{r}, nil
	})
}

func OpenTransport(vendor, product uint16) (Transport, error) {
	r, err := device.OpenReports(device.HIDPP("HID++ device", vendor, product))
	if err != nil {
		return nil, fmt.Errorf("hidpp: %w", err)
	}
	return receiver{r}, nil
}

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
