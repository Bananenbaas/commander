// SPDX-License-Identifier: GPL-2.0-or-later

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

const (
	ButtonLeft = iota
	ButtonRight
	ButtonWheel
	ButtonBack
	ButtonForward
	ButtonDPI
)

var (
	ErrSize    = errors.New("g703: a sector is 255 bytes")
	ErrCRC     = errors.New("g703: the check value of the sector does not match")
	ErrFixed   = errors.New("g703: Left click and Right click can't be changed")
	ErrBinding = errors.New("g703: the mouse cannot hold that binding")
)

// Source: profile format 4 in src/hidpp20.c and src/hidpp20.h, libratbag (github.com/libratbag/libratbag, MIT)
const (
	offRate     = 0
	offDefault  = 1
	offShift    = 2
	offDPI      = 3
	offBindings = 32
	offCRC      = SectorSize - 2
)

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

func Check(sector []byte) error {
	if len(sector) != SectorSize {
		return fmt.Errorf("%w, not %d", ErrSize, len(sector))
	}
	if CRC(sector[:offCRC]) != uint16(sector[offCRC])<<8|uint16(sector[offCRC+1]) {
		return ErrCRC
	}
	return nil
}

type Profile struct {
	b [SectorSize]byte
}

func Parse(sector []byte) (*Profile, error) {
	if err := Check(sector); err != nil {
		return nil, err
	}
	p := &Profile{}
	copy(p.b[:], sector)
	return p, nil
}

func (p *Profile) Bytes() []byte {
	out := make([]byte, SectorSize)
	copy(out, p.b[:])
	crc := CRC(out[:offCRC])
	out[offCRC], out[offCRC+1] = byte(crc>>8), byte(crc)
	return out
}

func (p *Profile) RateMillis() byte {
	return p.b[offRate]
}

func (p *Profile) SetRateMillis(ms byte) error {
	if ms == 0 {
		return errors.New("g703: a report interval of 0 ms")
	}
	p.b[offRate] = ms
	return nil
}

func (p *Profile) DPI() [DPISteps]uint16 {
	var out [DPISteps]uint16
	for i := range out {
		o := offDPI + 2*i
		out[i] = uint16(p.b[o]) | uint16(p.b[o+1])<<8
	}
	return out
}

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

func (p *Profile) DefaultStep() int {
	return int(p.b[offDefault])
}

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

func (p *Profile) ShiftStep() int {
	return int(p.b[offShift])
}

func (p *Profile) Button(i int) Binding {
	var raw [4]byte
	copy(raw[:], p.b[offBindings+4*i:])
	return ParseBinding(raw)
}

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
