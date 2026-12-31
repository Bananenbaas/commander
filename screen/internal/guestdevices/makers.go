// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

var makers = []struct {
	vendor uint16
	family string
}{{0x1532, "razer"}, {0x1e71, "nzxt"}}

func vendors() (out []uint16) {
	for _, m := range makers {
		out = append(out, m.vendor)
	}
	return out
}

func families() (out []string) {
	for _, m := range makers {
		out = append(out, m.family)
	}
	return out
}

func madeBy(id string, p device.Plugged) bool {
	for _, m := range makers {
		if m.vendor == p.Vendor && strings.HasPrefix(id, m.family+"-") {
			return true
		}
	}
	return false
}
