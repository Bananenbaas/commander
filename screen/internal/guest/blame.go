// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"regexp"
)

var faultLine = regexp.MustCompile(`^fault ([0-9a-f]{8}) ([0-9a-f]{4}:[0-9a-f]{4})$`)

func (r *run) hearsFault(text string) {
	if m := faultLine.FindStringSubmatch(text); m != nil {
		r.faults[m[1]] = m[2]
	}
}

func (r *run) blames() (usb string) {
	var exit interface{ ExitCode() int }
	if r.cause != CauseEnded || !errors.As(r.exit, &exit) {
		return ""
	}
	return r.faults[fmt.Sprintf("%08x", uint32(exit.ExitCode()))]
}
