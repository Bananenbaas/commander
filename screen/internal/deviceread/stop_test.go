// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

type counted struct {
	silent bool
	asked  int
	last   []byte
}

func (c *counted) SetFeature(b []byte) error {
	c.asked++
	c.last = bytes.Clone(b)
	return nil
}

func (c *counted) GetFeatureCount(b []byte) (int, error) {
	if c.last == nil {
		c.asked++
	}
	if c.silent {
		return 0, errors.New("silent")
	}
	if copy(b, c.last); len(b) == razerBufLen {
		b[1] = razerSuccess
	}
	return len(b), nil
}

func (c *counted) Write(b []byte) error { return c.SetFeature(b) }

func (c *counted) Read(time.Duration) ([]byte, error) {
	if c.silent {
		return nil, device.ErrTimeout
	}
	return []byte{c.last[0] + 1, c.last[1]}, nil
}

func (c *counted) Flush() error { return nil }
func (c *counted) Close() error { return nil }

func TestNoRequestGoesOutAfterStop(t *testing.T) {
	for _, dev := range Examples() {
		for _, silent := range []bool{false, true} {
			for after := range 3 {
				c := &counted{silent: silent}
				mouse, _ := fakeG703(t, false)
				if silent {
					mouse = &hidpp.Fake{}
				}
				asked := func() int { return c.asked + len(mouse.Written()) }
				var raw bytes.Buffer
				res := Requests(&raw, dev, Access{
					OpenHIDPP:   func(uint16, uint16) (hidpp.Transport, error) { return mouse, nil },
					OpenFeature: func(device.HIDCollection) (FeatureTransport, error) { return c, nil },
					OpenReports: func(device.HIDCollection) (ReportTransport, error) { return c, nil },
					Sleep:       func(time.Duration) {}, Clock: fixedClock, Wait: time.Millisecond,
					Stop: func() bool { return asked() == after },
				})
				if asked() != after || !res.Stopped || res.Summary != nil || res.Name != "" {
					t.Errorf("%s, silent %v: %d requests, want %d; %+v\n%s", dev.Name, silent, asked(), after, res, raw.String())
				}
			}
		}
	}
}
