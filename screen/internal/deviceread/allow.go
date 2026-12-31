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

const onboardRead = 5

const readChunk = 16

// Source: src/hidpp20.c, libratbag (MIT)
// Source: lib/logitech_receiver/hidpp20.py, Solaar (GPL-2.0-or-later), for 0005 and 1004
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

var errRefused = errors.New("refused, not sent: not on the device test's list of reads")

var errStopped = errors.New("stopped before this request")

var errNoIndex = errors.New("feature index not known")

type session struct {
	d     *hidpp.Device
	w     io.Writer
	clock func() time.Time
	stop  func() bool

	index map[uint16]byte
	list  map[byte]uint16
	order []uint16
	size  int
	count int
	allow map[uint16]bool
	sum   []string
	name  string
}

func newSession(d *hidpp.Device, w io.Writer, a Access) *session {
	return &session{
		d: d, w: w, clock: a.Clock, stop: a.stop,
		index: map[uint16]byte{},
		allow: map[uint16]bool{},
	}
}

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
			return errRefused
		case sector != 0 && !s.allow[sector]:
			return errRefused
		case off+readChunk > s.size:
			return errRefused
		}
	}
	return nil
}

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
	if s.stop() {
		return nil, errStopped
	}
	start := s.clock()
	a, err := hidppRule(id, fn, params).Reply(func() ([]byte, error) {
		got, err := s.d.Ask(ix, fn, params...)
		if err == nil && len(got) != shortParams && len(got) != hidppParams {
			return nil, fmt.Errorf("a report of another length, %d bytes", len(got))
		}
		return got, err
	}, hidppParams)
	fmt.Fprintf(s.w, "feature %04x index %02x function %d params %s %s (%.1f ms)\n", id, ix, fn, p, outcome(a, err), since(s.clock, start))
	if err != nil {
		return nil, err
	}
	return a.Bytes(), nil
}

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

func (s *session) note(format string, a ...any) {
	s.sum = append(s.sum, fmt.Sprintf(format, a...))
}
