// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import (
	"errors"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

type Event struct {
	Key  action.Key
	Down bool
	At   time.Time
}

var ErrUnsupported = errors.New("reading the KB7's key presses is not supported on this system")

const (
	riKeyBreak = 0x01
	riKeyE0    = 0x02
	riKeyE1    = 0x04
)

func isKB7(deviceName string) bool {
	return strings.Contains(strings.ToLower(deviceName), "vid_10f5&pid_5038")
}

func decodeWindows(makeCode, flags uint16) (key action.Key, down, ok bool) {
	if flags&riKeyE1 != 0 {
		return 0, false, false
	}
	code := makeCode
	if flags&riKeyE0 != 0 {
		code |= 0xE000
	}
	key, ok = action.KeyFromWindowsScan(code)
	return key, flags&riKeyBreak == 0, ok
}
