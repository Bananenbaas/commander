// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// The HID++ 2.0 features the test reads, by id.
const (
	featRoot     uint16 = 0x0000
	featSet      uint16 = 0x0001
	featName     uint16 = 0x0005
	featBattery  uint16 = 0x1000
	featVoltage  uint16 = 0x1001
	featUnified  uint16 = 0x1004
	featControls uint16 = 0x1b04
	featDPI      uint16 = 0x2201
	featRate     uint16 = 0x8060
	featLED      uint16 = 0x8070
	featRGB      uint16 = 0x8071
	featOnboard  uint16 = 0x8100
)

// onboardRead is the memory read of the onboard profiles (8100).
const onboardRead = 5

// readChunk is what one memory read returns.
const readChunk = 16

// allowlist is every request the test may send: the feature id and its
// functions, all of them reads. ask refuses anything else before it is
// sent, and allow_test.go pins the list. The function numbers:
//
//   - libratbag (src/hidpp20.c, MIT license): root 0 and 1, feature set 0
//     and 1, 1000 function 0 (CMD_BATTERY_LEVEL_STATUS_GET_BATTERY_LEVEL_STATUS),
//     1001 function 0, 1b04 functions 0 and 1
//     (CMD_SPECIAL_KEYS_BUTTONS_GET_COUNT, _GET_INFO), 2201 functions 0, 1
//     and 2 (CMD_ADJUSTABLE_DPI_GET_SENSOR_COUNT, _GET_SENSOR_DPI_LIST,
//     _GET_SENSOR_DPI), 8060 functions 0 and 1
//     (CMD_ADJUSTABLE_REPORT_RATE_GET_REPORT_RATE_LIST, _GET_REPORT_RATE),
//     8070 functions 0 and 1 (CMD_COLOR_LED_EFFECTS_GET_INFO,
//     _GET_ZONE_INFO), 8071 function 0 (CMD_RGB_EFFECTS_GET_INFO) and 8100
//     functions 0, 2, 4 and 5;
//   - Solaar (lib/logitech_receiver/hidpp20.py, GPL-2.0-or-later): 0005
//     functions 0, 1 and 2 (name length, name part, device kind) and 1004
//     function 1 (get_battery_unified).
//
// 1004 function 0, which the design names the capabilities, is left out:
// neither source sends it, so that it only reads is not established.
//
// 8100 function 5 is further limited (check): only sector 0000, the
// directory, and the sectors the directory lists, and never past the
// sector size of the onboard description.
var allowlist = map[uint16][]byte{
	featRoot:     {0, 1},
	featSet:      {0, 1},
	featName:     {0, 1, 2},
	featBattery:  {0},
	featVoltage:  {0},
	featUnified:  {1},
	featControls: {0, 1},
	featDPI:      {0, 1, 2},
	featRate:     {0, 1},
	featLED:      {0, 1},
	featRGB:      {0},
	featOnboard:  {0, 2, 4, onboardRead},
}

// errRefused is a request outside the allowlist: it was not sent.
var errRefused = errors.New("refused, not sent: not on the device test's list of reads")

// errNoIndex is a request to a feature whose index was not looked up, or
// that the device does not have.
var errNoIndex = errors.New("feature index not known")

// session reads one device (one device index on a transport) through the
// allowlist, and writes one line per request to w: the raw answer or the
// error, and the time it took.
type session struct {
	d     *hidpp.Device
	w     io.Writer
	clock func() time.Time

	index map[uint16]byte // feature index by id, as root gave it; 0 missing
	list  map[byte]uint16 // feature id by index, from the feature set
	order []uint16        // the feature ids by index, index 1 first
	size  int             // the onboard sector size; 0 while not known
	allow map[uint16]bool // the sectors the directory lists
	sum   []string        // summary lines
	name  string
}

func newSession(d *hidpp.Device, w io.Writer, clock func() time.Time) *session {
	return &session{
		d: d, w: w, clock: clock,
		index: map[uint16]byte{},
		allow: map[uint16]bool{},
	}
}

// check reports whether a request is on the allowlist; errRefused if not.
func (s *session) check(id uint16, fn byte, params []byte) error {
	fns, ok := allowlist[id]
	if !ok || !slices.Contains(fns, fn) {
		return errRefused
	}
	if id == featOnboard && fn == onboardRead {
		if len(params) < 4 {
			return errRefused
		}
		sector := uint16(params[0])<<8 | uint16(params[1])
		off := int(params[2])<<8 | int(params[3])
		switch {
		case s.size < readChunk:
			return errRefused // the description was not read
		case sector != 0 && !s.allow[sector]:
			return errRefused // not the directory, and not listed in it
		case off+readChunk > s.size:
			return errRefused // past the sector
		}
	}
	return nil
}

// ask sends one request to the feature with this id, after check, and
// writes its line. A refused request is written as refused and never
// reaches the transport.
func (s *session) ask(id uint16, fn byte, params ...byte) ([]byte, error) {
	p := "-"
	if len(params) > 0 {
		p = fmt.Sprintf("% x", params)
	}
	if err := s.check(id, fn, params); err != nil {
		fmt.Fprintf(s.w, "feature %04x function %d params %s %v\n", id, fn, p, err)
		return nil, err
	}
	var ix byte
	if id != featRoot {
		ix = s.index[id]
		if ix == 0 {
			return nil, errNoIndex
		}
	}
	start := s.clock()
	r, err := s.d.Request(ix, fn, params...)
	ms := float64(s.clock().Sub(start).Microseconds()) / 1000
	line := fmt.Sprintf("feature %04x index %02x function %d params %s", id, ix, fn, p)
	if err != nil {
		fmt.Fprintf(s.w, "%s error %v (%.1f ms)\n", line, err, ms)
	} else {
		fmt.Fprintf(s.w, "%s answer % x (%.1f ms)\n", line, r, ms)
	}
	return r, err
}

// lookup asks root for the index of a feature (root function 0) and keeps
// it. When the feature set was read and lists another feature at that
// index, the index is not used: a request would reach the wrong feature.
func (s *session) lookup(id uint16) bool {
	r, err := s.ask(featRoot, 0, byte(id>>8), byte(id))
	if err != nil || r[0] == 0 {
		return false
	}
	if s.list != nil && s.list[r[0]] != id {
		fmt.Fprintf(s.w, "feature %04x: root gives index %02x, the feature set lists %04x there; not read\n", id, r[0], s.list[r[0]])
		return false
	}
	s.index[id] = r[0]
	return true
}

// note adds a summary line.
func (s *session) note(format string, a ...any) {
	s.sum = append(s.sum, fmt.Sprintf(format, a...))
}
