// SPDX-License-Identifier: GPL-2.0-or-later

package device

import "slices"

type Plugged struct {
	Vendor, Product uint16
	Path            string
}

func pluggedIn(paths []string, vendors []uint16) []Plugged {
	var out []Plugged
	for _, p := range paths {
		if v, product := pathIDs(p); slices.Contains(vendors, v) {
			out = append(out, Plugged{v, product, p})
		}
	}
	return out
}
