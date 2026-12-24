// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import (
	"errors"
	"fmt"
	"slices"
)

// Source: struct hidpp20_profile in src/hidpp20.h, libratbag (MIT)
const (
	offIdleDim = 28
	offIdleOff = 30
)

var IdleTimes = []uint16{60, 120, 300, 600}

var ErrIdle = errors.New("g703: the mouse was not seen to take that idle time")

type Idle struct {
	DimAfter uint16
	OffAfter uint16
}

func (p *Profile) Idle() Idle {
	le := func(o int) uint16 {
		return uint16(p.b[o]) | uint16(p.b[o+1])<<8
	}
	return Idle{DimAfter: le(offIdleDim), OffAfter: le(offIdleOff)}
}

func (p *Profile) SetIdle(t Idle) error {
	held := p.Idle()
	for _, c := range []struct {
		name      string
		want, was uint16
	}{{"dim", t.DimAfter, held.DimAfter}, {"off", t.OffAfter, held.OffAfter}} {
		if c.want != c.was && !slices.Contains(IdleTimes, c.want) {
			return fmt.Errorf("%w: %s after %d s", ErrIdle, c.name, c.want)
		}
	}
	if t.DimAfter != held.DimAfter {
		p.b[offIdleDim], p.b[offIdleDim+1] = byte(t.DimAfter), byte(t.DimAfter>>8)
	}
	if t.OffAfter != held.OffAfter {
		p.b[offIdleOff], p.b[offIdleOff+1] = byte(t.OffAfter), byte(t.OffAfter>>8)
	}
	return nil
}
