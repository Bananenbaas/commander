// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

type Event struct {
	Key  action.Key
	Down bool
	At   time.Time
	from source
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

type source struct {
	device uintptr
	name   string
}

var kb7 = source{}
var program = source{name: "a program, not a keyboard"}

var usbNumbers = regexp.MustCompile(`vid_([0-9a-f]{4})&pid_([0-9a-f]{4})\b`)

func sourceOf(device uintptr, deviceName string) source {
	if device == 0 {
		return program
	}
	if isKB7(deviceName) {
		return kb7
	}
	name := "another keyboard"
	if ids := usbNumbers.FindStringSubmatch(strings.ToLower(deviceName)); ids != nil {
		name += " (USB " + ids[1] + ":" + ids[2] + ")"
	}
	return source{device: device, name: name}
}

func (s source) String() string {
	if s == kb7 {
		return "the KB7"
	}
	return s.name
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
