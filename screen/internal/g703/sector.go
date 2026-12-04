// SPDX-License-Identifier: GPL-2.0-or-later

// Package g703 holds the onboard memory of the Logitech G703 as values: the
// 255 byte profile sector (report rate, DPI steps, default step, the two
// idle times, the six button bindings, the LED entries and the check value)
// and the directory sector. It does
// not talk to the mouse. Bytes it does not understand are kept as read, so
// a sector written back differs only where something was changed.
//
// The layout follows libratbag (src/hidpp20.c and src/hidpp20.h, MIT
// licence, github.com/libratbag/libratbag), profile format 4, and was
// checked against our G703 on 2026-11-30.
package g703

import (
	"errors"
	"fmt"
)

const (
	SectorSize = 255
	Buttons    = 6
	DPISteps   = 5
)

// The buttons, by their place in the sector.
const (
	ButtonLeft  = iota // fixed
	ButtonRight        // fixed
	ButtonWheel
	ButtonBack
	ButtonForward
	ButtonDPI
)

var (
	ErrSize  = errors.New("g703: a sector is 255 bytes")
	ErrCRC   = errors.New("g703: the check value of the sector does not match")
	ErrFixed = errors.New("g703: Left click and Right click cannot be changed")
	// ErrBinding is a binding the mouse cannot hold, or one of a kind the
	// package does not know that is not the button's own.
	ErrBinding = errors.New("g703: the mouse cannot hold that binding")
)

// The places in a profile sector.
const (
	offRate     = 0
	offDefault  = 1
	offShift    = 2
	offDPI      = 3  // five steps of two bytes, little endian
	offBindings = 32 // four bytes per button
	offCRC      = SectorSize - 2
)

// CRC is CRC-16/CCITT-FALSE: polynomial 1021, start value ffff.
func CRC(data []byte) uint16 {
	crc := uint16(0xffff)
	for _, b := range data {
		crc ^= uint16(b) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// Check reports ErrSize, or ErrCRC when the last two bytes are not the
// CRC of the 253 before them, big endian.
func Check(sector []byte) error {
	if len(sector) != SectorSize {
		return fmt.Errorf("%w, not %d", ErrSize, len(sector))
	}
	if CRC(sector[:offCRC]) != uint16(sector[offCRC])<<8|uint16(sector[offCRC+1]) {
		return ErrCRC
	}
	return nil
}

// Profile is a profile sector.
type Profile struct {
	b [SectorSize]byte
}

// Parse reads a profile sector. It refuses a sector of another size
// (ErrSize) or with a check value that does not match (ErrCRC).
func Parse(sector []byte) (*Profile, error) {
	if err := Check(sector); err != nil {
		return nil, err
	}
	p := &Profile{}
	copy(p.b[:], sector)
	return p, nil
}

// Bytes returns the sector, a copy, with the check value set.
func (p *Profile) Bytes() []byte {
	out := make([]byte, SectorSize)
	copy(out, p.b[:])
	crc := CRC(out[:offCRC])
	out[offCRC], out[offCRC+1] = byte(crc>>8), byte(crc)
	return out
}

// RateMillis is the report interval in milliseconds (byte 0): 1 is 1000 Hz.
func (p *Profile) RateMillis() byte {
	return p.b[offRate]
}

// SetRateMillis sets the report interval. 0 is refused.
func (p *Profile) SetRateMillis(ms byte) error {
	if ms == 0 {
		return errors.New("g703: a report interval of 0 ms")
	}
	p.b[offRate] = ms
	return nil
}

// DPI returns the five DPI steps (bytes 3 to 12, little endian); 0 is no
// step.
func (p *Profile) DPI() [DPISteps]uint16 {
	var out [DPISteps]uint16
	for i := range out {
		o := offDPI + 2*i
		out[i] = uint16(p.b[o]) | uint16(p.b[o+1])<<8
	}
	return out
}

// SetDPI sets the DPI steps. At least one step is needed, the steps come
// first and the zeros after them; a value may be given twice. The default
// step must remain a step; a shift step that no longer is one becomes the
// default step.
func (p *Profile) SetDPI(steps [DPISteps]uint16) error {
	if steps[0] == 0 {
		return errors.New("g703: at least one DPI step is needed, first")
	}
	for i := 1; i < DPISteps; i++ {
		if steps[i] != 0 && steps[i-1] == 0 {
			return errors.New("g703: a DPI step after an empty one")
		}
	}
	def := p.DefaultStep()
	if def >= DPISteps || steps[def] == 0 {
		return fmt.Errorf("g703: the default step %d would have no DPI value", def)
	}
	for i, v := range steps {
		o := offDPI + 2*i
		p.b[o], p.b[o+1] = byte(v), byte(v>>8)
	}
	if s := p.ShiftStep(); s >= DPISteps || steps[s] == 0 {
		p.b[offShift] = byte(def)
	}
	return nil
}

// DefaultStep is the index of the DPI step the mouse starts with (byte 1).
func (p *Profile) DefaultStep() int {
	return int(p.b[offDefault])
}

// SetDefaultStep sets the default step; it must be a step that is not 0.
func (p *Profile) SetDefaultStep(i int) error {
	if i < 0 || i >= DPISteps {
		return fmt.Errorf("g703: there is no DPI step %d", i)
	}
	if p.DPI()[i] == 0 {
		return fmt.Errorf("g703: DPI step %d is empty", i)
	}
	p.b[offDefault] = byte(i)
	return nil
}

// ShiftStep is the index of the DPI step used while the shift function is
// held (byte 2). It is kept as it is.
func (p *Profile) ShiftStep() int {
	return int(p.b[offShift])
}

// Button returns the binding of button i (bytes 32+4i). i must be below
// Buttons.
func (p *Profile) Button(i int) Binding {
	var raw [4]byte
	copy(raw[:], p.b[offBindings+4*i:])
	return ParseBinding(raw)
}

// SetButton sets the binding of button i. The function the button already
// has changes nothing, so the bytes read stay. Left click and Right click
// take no other function (ErrFixed). A binding the mouse cannot hold, or a
// KindOther that is not the button's own, is refused (ErrBinding).
func (p *Profile) SetButton(i int, b Binding) error {
	if i < 0 || i >= Buttons {
		return fmt.Errorf("g703: there is no button %d", i)
	}
	if b.Same(p.Button(i)) {
		return nil
	}
	if i == ButtonLeft || i == ButtonRight {
		return ErrFixed
	}
	raw := b.Bytes()
	if b.Kind == KindOther || !ParseBinding(raw).Same(b) {
		return fmt.Errorf("%w: button %d", ErrBinding, i)
	}
	copy(p.b[offBindings+4*i:], raw[:])
	return nil
}
