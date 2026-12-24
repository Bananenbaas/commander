// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"errors"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

var padLayout = &device.Layout{
	Name: "DisplayPad", Vendor: Vendor, Product: Product,
	Parts: []device.Part{
		{Name: "command (0xff00)", UsagePage: 0xff00, Usage: 1, InputLen: CommandLen + 1, OutputLen: CommandLen + 1},
		{Name: "image data (0xff01)", UsagePage: 0xff01, Usage: 2, InputLen: device.AnyLen, OutputLen: DataLen + 1},
	},
	Absent:   ErrNotFound,
	Multiple: errors.New("displaypad: more than one DisplayPad connected"),
}
