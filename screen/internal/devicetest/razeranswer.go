// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
)

const (
	razerSizeAt = 6
	razerModeID = 0x84
	razerFineID = 0xc0
)

func razerSum(b []byte) byte {
	var sum byte
	for _, v := range b[3:razerChecksumAt] {
		sum ^= v
	}
	return sum
}

func razerSizes(ask Packet) []byte {
	asked := ask.Bytes[razerSizeAt]
	if ask.Bytes[razerClassAt] == 0 {
		switch ask.Bytes[razerClassAt+1] {
		case razerModeID:
			return []byte{asked, 1}
		case razerFineID:
			return []byte{2}
		}
	}
	return []byte{asked}
}

func razerAnswer(p Packet, sizes ...byte) Read {
	example := append([]byte{}, p.Bytes...)
	example[razerStatusAt] = razerDone
	return Read{Answer: Packet{Kind: device.FeatureReport, Bytes: []byte{0}}, Example: example}.by(deviceread.RazerRule(p.Bytes, sizes...))
}
