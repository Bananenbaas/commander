// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

type Access struct {
	OpenHIDPP   func(vendor, product uint16) (hidpp.Transport, error)
	OpenFeature func(c device.HIDCollection) (FeatureTransport, error)
	OpenReports func(c device.HIDCollection) (ReportTransport, error)
	Sleep       func(time.Duration)
	Clock       func() time.Time
	Wait        time.Duration
	Stop        func() bool
}

func (a Access) stop() bool { return a.Stop != nil && a.Stop() }

type Silence int

const (
	NotSilent Silence = iota
	SilentLogitech
	SilentRazer
	SilentKraken
	SilentPlain
)

type Result struct {
	Name    string
	Summary []string
	Asked   bool
	Silence Silence

	Unopened bool
	Stopped  bool
}
