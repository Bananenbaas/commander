// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"errors"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// The DisplayPad's collections (docs/DISPLAYPAD.md, "Interfaces"):
// commands and key reports on interface 3, image data on interface 1.
var (
	commandUsage = device.Usage{Page: 0xff00, ID: 1}
	dataUsage    = device.Usage{Page: 0xff01, ID: 2}
)

// Open opens the DisplayPad's command and data collections with overlapped
// I/O, so a write never waits for the read kept outstanding. It sends
// nothing. ErrNotFound when no DisplayPad is connected.
func Open() (Transport, error) {
	p, err := device.OpenPair(Vendor, Product, commandUsage, dataUsage)
	if errors.Is(err, device.ErrNoReports) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("displaypad: %w", err)
	}
	if p.CommandLen() != CommandLen+1 || p.DataLen() != DataLen+1 || p.InputLen() != CommandLen+1 {
		p.Close()
		return nil, fmt.Errorf("displaypad: reports of %d, %d and %d bytes, not as measured", p.InputLen(), p.CommandLen(), p.DataLen())
	}
	return pair{p}, nil
}

// pair adds and drops the report ID 0 the DisplayPad's reports carry on
// Windows.
type pair struct{ p *device.Pair }

func withID(r []byte) []byte {
	b := make([]byte, len(r)+1)
	copy(b[1:], r)
	return b
}

func (a pair) WriteCommand(r []byte) error {
	if !Allowed(r) {
		return errRefused
	}
	return a.p.WriteCommand(withID(r))
}

func (a pair) WriteData(r []byte) error {
	if len(r) != DataLen {
		return fmt.Errorf("displaypad: a data report of %d bytes", len(r))
	}
	return a.p.WriteData(withID(r))
}

func (a pair) Read(timeout time.Duration) ([]byte, error) {
	b, err := a.p.Read(timeout)
	if errors.Is(err, device.ErrTimeout) {
		return nil, ErrTimeout
	}
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, nil
	}
	return b[1:], nil
}

func (a pair) Close() error { return a.p.Close() }
