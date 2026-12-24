// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"errors"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func Open() (Transport, error) {
	p, err := device.OpenPair(padLayout)
	if err != nil {
		return nil, fmt.Errorf("displaypad: %w", err)
	}
	return pair{p}, nil
}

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
