// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	razerSizeAt = 6
	razerModeID = 0x84
	razerFineID = 0xc0
)

var errRazerForeign = &foreignAnswer{keep: razerArgsAt, err: errors.New("it belongs to another command")}

type foreignAnswer struct {
	keep int
	err  error
}

func (e *foreignAnswer) Error() string { return e.err.Error() }

func (e *exchange) cut(err error) {
	var foreign *foreignAnswer
	if errors.As(err, &foreign) && foreign.keep < len(e.data) {
		e.data, e.left = e.data[:foreign.keep], len(e.data)-foreign.keep
	}
}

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
	return Read{
		Answer: Packet{Kind: device.FeatureReport, Bytes: []byte{0}},
		Check: func(a []byte) error {
			if a[razerChecksumAt] != razerSum(a) {
				return &foreignAnswer{keep: razerArgsAt, err: errors.New("its checksum is wrong")}
			}
			for _, at := range []int{0, 2, 3, 4, 5, razerClassAt, razerClassAt + 1} {
				if a[at] != p.Bytes[at] {
					return errRazerForeign
				}
			}
			if a[razerStatusAt] != razerDone {
				return fmt.Errorf("the device says: %s", razerStatus(a[razerStatusAt]))
			}
			if len(sizes) > 0 && !slices.Contains(sizes, a[razerSizeAt]) {
				return fmt.Errorf("it has %d bytes and not %d", a[razerSizeAt], sizes[0])
			}
			return nil
		},
		Example: example,
	}
}
