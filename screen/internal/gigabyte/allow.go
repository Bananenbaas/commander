// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"bytes"
	"fmt"
	"slices"
)

const zoneBits byte = 0x78

func check(p []byte) error {
	if allowed(p) {
		return nil
	}
	if len(p) < 2 {
		return ErrRefused
	}
	return fmt.Errorf("%w: command %02x", ErrRefused, p[1])
}

func checkNext(p packet, resetSent int) (next int, err error) {
	if reset := resetPackets(); p == reset[resetSent] {
		return (resetSent + 1) % len(reset), nil
	}
	return 0, check(p[:])
}

func allowed(p []byte) bool {
	if len(p) != PacketLen || p[0] != 0xcc {
		return false
	}
	switch p[1] {
	case 0x60, 0x32:
		return zero(p[2:])
	case 0x28:
		return p[2] != 0 && p[2]&^zoneBits == 0 && zero(p[3:])
	case 0x23, 0x24, 0x25, 0x26:
		return allowedEffect(p)
	}
	return false
}

func allowedEffect(p []byte) bool {
	if p[2] != 1<<(p[1]-0x20) || !zero(p[3:11]) || p[12] == 0 || p[12] > fullBrightness || p[13] != 0 || !zero(p[17:22]) {
		return false
	}
	switch p[11] {
	case effectStatic, effectBreathing:
	case effectCycle:
		if !zero(p[14:17]) {
			return false
		}
	default:
		return false
	}
	timings := timingsOf(p[11])
	return slices.ContainsFunc(timings[:], func(t timing) bool { return bytes.Equal(p[22:], t.bytes()) })
}

func zero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}
