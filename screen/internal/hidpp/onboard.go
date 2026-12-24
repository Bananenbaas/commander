// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"errors"
	"fmt"
)

// Source: src/hidpp20.c, libratbag (MIT)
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

const chunk = 16

type Description struct {
	MemoryModel, ProfileFormat, MacroFormat      byte
	Profiles, ProfilesOutOfBox, Buttons, Sectors byte
	SectorSize                                   uint16
	Raw                                          [16]byte
}

func (d *Device) onboard() (byte, error) {
	return d.Feature(FeatureOnboardProfiles)
}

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

var ErrHostMode = errors.New("hidpp: the mouse may be in host mode")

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

func (d *Device) SetCurrentProfile(sector uint16) error {
	ix, err := d.onboard()
	if err != nil {
		return err
	}
	_, err = d.Request(ix, onboardSelect, byte(sector>>8), byte(sector))
	return err
}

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
