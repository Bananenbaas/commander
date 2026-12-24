// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

func WindowsAccess() Access {
	return Access{
		OpenHIDPP: hidpp.OpenTransport,
		OpenFeature: func(c device.HIDCollection) (FeatureTransport, error) {
			return device.OpenFeature(c.Path)
		},
		OpenReports: func(c device.HIDCollection) (ReportTransport, error) {
			return device.OpenInOut(c.Path, c.InputLen, c.OutputLen)
		},
		Sleep: time.Sleep,
		Clock: time.Now,
	}
}
