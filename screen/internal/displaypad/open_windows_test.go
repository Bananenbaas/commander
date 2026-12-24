// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"errors"
	"testing"
)

func TestOpenedPadRefusesWhatIsNotAllowed(t *testing.T) {
	var a pair
	for _, c := range [][]byte{nil, command(0x11), brightnessCommand(101), keyCommand(Keys)} {
		if err := a.WriteCommand(c); !errors.Is(err, errRefused) {
			t.Errorf("% x: %v", c, err)
		}
	}
	for _, n := range []int{0, DataLen - 1, DataLen + 1} {
		if err := a.WriteData(make([]byte, n)); err == nil {
			t.Errorf("a data report of %d bytes was taken", n)
		}
	}
}
