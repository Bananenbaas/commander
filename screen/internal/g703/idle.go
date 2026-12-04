// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import (
	"errors"
	"fmt"
	"slices"
)

// The two idle times of a profile sector, each two bytes, little endian, in
// seconds: how long the mouse lies still until its lighting goes to the
// rest set (entries 2 and 3), and how long after that moment until the
// lighting goes off. libratbag names them powersave_timeout and
// poweroff_timeout (struct hidpp20_profile in src/hidpp20.h, MIT licence).
// Our G703 came with 60 and 240. Written as 60 and 120 on 2026-12-04: the
// mouse went to rest about 60 s after it was let go and the lamps went off
// about 130 s after that, read every 15 s. Seen once.
const (
	offIdleDim = 28
	offIdleOff = 30
)

// IdleTimes are the times, in seconds, a time may be set to. Times under
// 60 s, 0 and times above 600 s were never tried on a mouse.
var IdleTimes = []uint16{60, 120, 300, 600}

// ErrIdle is an idle time that is not one of IdleTimes and not the time
// the sector holds.
var ErrIdle = errors.New("g703: the mouse was not seen to take that idle time")

// Idle holds the two idle times of a profile, in seconds.
type Idle struct {
	DimAfter uint16 // lying still until the lighting goes to its rest set
	OffAfter uint16 // after that moment until the lighting goes off
}

// Idle reads the two idle times (bytes 28 to 31).
func (p *Profile) Idle() Idle {
	le := func(o int) uint16 {
		return uint16(p.b[o]) | uint16(p.b[o+1])<<8
	}
	return Idle{DimAfter: le(offIdleDim), OffAfter: le(offIdleOff)}
}

// SetIdle sets the two idle times. A time the sector already holds is left
// untouched, whatever it is; any other must be one of IdleTimes, else
// nothing is changed and the error is ErrIdle.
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
