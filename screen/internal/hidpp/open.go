// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

var (
	WiredLayout    = device.HIDPP("G703", ReceiverVendor, WiredProduct)
	receiverLayout = device.HIDPP("receiver", ReceiverVendor, ReceiverProduct)
)

func (d *Device) Wired() bool { return d.index == WiredIndex }

func open(reports func(*device.Layout) (Transport, error)) (*Device, error) {
	w, werr := reports(WiredLayout)
	if werr == nil {
		return New(w, WiredIndex), nil
	}
	var refused *device.LayoutError
	if errors.As(werr, &refused) && !refused.Unread() {
		return nil, fmt.Errorf("%w: %w", ErrNotFound, werr)
	}
	r, err := reports(receiverLayout)
	switch {
	case err == nil:
		return New(r, MouseIndex), nil
	case refused != nil:
		return nil, fmt.Errorf("%w: %w", ErrNotFound, werr)
	case !errors.Is(werr, device.ErrNoReports):
		return nil, fmt.Errorf("hidpp: the mouse on its cable: %w", werr)
	case errors.Is(err, device.ErrNoReports):
		return nil, ErrNotFound
	}
	return nil, fmt.Errorf("hidpp: %w", err)
}
