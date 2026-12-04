// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"errors"
	"fmt"
)

// The functions of the onboard profiles feature (8100) this package sends,
// as libratbag numbers them. Function 1, which sets the onboard mode, is
// sent by ReloadProfile only: to host mode and straight back to onboard
// mode, so the mouse loads its profile again. Nothing else sets the mode,
// and the mouse never stays in host mode.
const (
	onboardDescription = 0
	onboardSetMode     = 1
	onboardMode        = 2
	onboardSelect      = 3
	onboardCurrent     = 4
	onboardRead        = 5
	onboardWriteStart  = 6
	onboardWriteData   = 7
	onboardWriteEnd    = 8
)

// chunk is the number of bytes one memory read returns and one data call
// carries.
const chunk = 16

// Description is the answer of the onboard profiles description.
type Description struct {
	MemoryModel, ProfileFormat, MacroFormat      byte
	Profiles, ProfilesOutOfBox, Buttons, Sectors byte
	SectorSize                                   uint16
	Raw                                          [16]byte
}

// onboard returns the index of the onboard profiles feature.
func (d *Device) onboard() (byte, error) {
	return d.Feature(FeatureOnboardProfiles)
}

// OnboardDescription reads how the onboard memory is laid out (function 0).
func (d *Device) OnboardDescription() (Description, error) {
	ix, err := d.onboard()
	if err != nil {
		return Description{}, err
	}
	r, err := d.Request(ix, onboardDescription)
	if err != nil {
		return Description{}, err
	}
	desc := Description{
		MemoryModel:      r[0],
		ProfileFormat:    r[1],
		MacroFormat:      r[2],
		Profiles:         r[3],
		ProfilesOutOfBox: r[4],
		Buttons:          r[5],
		Sectors:          r[6],
		SectorSize:       uint16(r[7])<<8 | uint16(r[8]),
	}
	copy(desc.Raw[:], r)
	return desc, nil
}

// OnboardMode reads the onboard mode (function 2): ModeOnboard or ModeHost.
func (d *Device) OnboardMode() (byte, error) {
	ix, err := d.onboard()
	if err != nil {
		return 0, err
	}
	r, err := d.Request(ix, onboardMode)
	if err != nil {
		return 0, err
	}
	return r[0], nil
}

// ErrHostMode is wrapped by an error of ReloadProfile after which the mouse
// may be in host mode: the request for host mode was sent and was not
// refused, and the mouse did not confirm the way back.
var ErrHostMode = errors.New("hidpp: the mouse may be in host mode")

// ReloadProfile makes the mouse load its profile again: the onboard mode
// set to host and straight back to onboard (function 1 with 02, then with
// 01). G HUB sets the same two modes, but apart: onboard when it hands
// the mouse back, host when it takes it again. On our G703 this
// puts the lamps right at once after a profile write and a select
// (measured 2026-12-04); for an instant they can show the other way round.
// Call it only while the mouse is in onboard mode.
//
// The mouse must not be left in host mode: when the way back fails it is
// sent once more. An error that wraps ErrHostMode means the mouse may be
// in host mode; any other error means the mode was not changed.
func (d *Device) ReloadProfile() error {
	ix, err := d.onboard()
	if err != nil {
		return err
	}
	if _, err := d.Request(ix, onboardSetMode, ModeHost); err != nil {
		err = fmt.Errorf("hidpp: reload the profile, to host mode: %w", err)
		var refused *Error
		if errors.As(err, &refused) {
			return err
		}
		// No answer: the mouse may have taken the request all the same.
		return fmt.Errorf("%w: %w", ErrHostMode, err)
	}
	_, err = d.Request(ix, onboardSetMode, ModeOnboard)
	if err != nil {
		_, err = d.Request(ix, onboardSetMode, ModeOnboard)
	}
	if err != nil {
		return fmt.Errorf("%w: hidpp: reload the profile, back to onboard mode, sent twice: %w", ErrHostMode, err)
	}
	return nil
}

// CurrentProfile reads the sector of the profile in use (function 4).
func (d *Device) CurrentProfile() (uint16, error) {
	ix, err := d.onboard()
	if err != nil {
		return 0, err
	}
	r, err := d.Request(ix, onboardCurrent)
	if err != nil {
		return 0, err
	}
	return uint16(r[0])<<8 | uint16(r[1]), nil
}

// SetCurrentProfile makes the profile in sector the one in use (function
// 3), which also makes the mouse load it again.
func (d *Device) SetCurrentProfile(sector uint16) error {
	ix, err := d.onboard()
	if err != nil {
		return err
	}
	_, err = d.Request(ix, onboardSelect, byte(sector>>8), byte(sector))
	return err
}

// ReadSector reads size bytes of a sector of the onboard memory (function
// 5), 16 at a time. The last read starts at size - 16, so it never reaches
// past the sector.
func (d *Device) ReadSector(sector uint16, size int) ([]byte, error) {
	if size < chunk || size > 0xffff {
		return nil, fmt.Errorf("hidpp: a sector of %d bytes cannot be read", size)
	}
	ix, err := d.onboard()
	if err != nil {
		return nil, err
	}
	data := make([]byte, size)
	for off := 0; off < size; off += chunk {
		off = min(off, size-chunk)
		r, err := d.Request(ix, onboardRead, byte(sector>>8), byte(sector), byte(off>>8), byte(off))
		if err != nil {
			return nil, fmt.Errorf("hidpp: read sector %04x at %d: %w", sector, off, err)
		}
		copy(data[off:], r[:chunk])
	}
	return data, nil
}

// WriteSector writes data whole into a sector (functions 6, 7 and 8): the
// start with the sector, offset 0 and the length; the data in calls of 16
// bytes, the last one filled with zeros; the end. The first error ends it.
func (d *Device) WriteSector(sector uint16, data []byte) error {
	if len(data) == 0 || len(data) > 0xffff {
		return fmt.Errorf("hidpp: %d bytes cannot be written", len(data))
	}
	ix, err := d.onboard()
	if err != nil {
		return err
	}
	n := len(data)
	if _, err := d.Request(ix, onboardWriteStart, byte(sector>>8), byte(sector), 0x00, 0x00, byte(n>>8), byte(n)); err != nil {
		return fmt.Errorf("hidpp: write sector %04x, start: %w", sector, err)
	}
	for off := 0; off < n; off += chunk {
		part := make([]byte, chunk)
		copy(part, data[off:])
		if _, err := d.Request(ix, onboardWriteData, part...); err != nil {
			return fmt.Errorf("hidpp: write sector %04x at %d: %w", sector, off, err)
		}
	}
	if _, err := d.Request(ix, onboardWriteEnd); err != nil {
		return fmt.Errorf("hidpp: write sector %04x, end: %w", sector, err)
	}
	return nil
}
