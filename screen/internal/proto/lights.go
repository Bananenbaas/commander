// SPDX-License-Identifier: GPL-2.0-or-later

package proto

import "fmt"

const (
	LightPayloadLen = 360
	lightBlock      = 48
	lightBanks      = 6
	lightPerFrame   = 60
	lightColors     = 7 * lightBlock

	Len11    = 348
	colors11 = 10
)

type LightPayload [LightPayloadLen]byte

func SetLED(p *LightPayload, led int, r, g, b byte) {
	if led < 0 || led >= LightPayloadLen/lightBlock*16 {
		return
	}
	base := led/16*lightBlock + led%16
	p[base], p[base+16], p[base+32] = r, g, b
}

func LightFrames(p *LightPayload) [6][64]byte {
	var out [lightBanks][64]byte
	for n := range out {
		f := &out[n]
		f[0], f[1] = 0xa1, byte(n+1)
		if n == 0 {
			f[2], f[3] = 0x68, 0x01
		}
		copy(f[4:], p[n*lightPerFrame:(n+1)*lightPerFrame])
	}
	return out
}

func IsLightAck(fr [64]byte, bank byte) bool { return fr[0] == 0x32 && fr[1] == bank }

func IsLightLate(fr [64]byte) bool { return fr[0] == 0x32 && fr[1] == 0xff }

func IsLightAnswer(fr [64]byte) bool { return fr[0] == 0x32 }

func Lights11(b []byte) (*LightPayload, int, error) {
	t, err := ParseTable11(b)
	if err != nil {
		return nil, 0, err
	}
	return t.Colors(), t.Brightness(), nil
}

const brightness11 = 6

type Table11 struct{ b [Len11]byte }

func ParseTable11(b []byte) (*Table11, error) {
	if len(b) != Len11 {
		return nil, fmt.Errorf("report 0x11: %d bytes, want %d", len(b), Len11)
	}
	if b[0] != 0x11 {
		return nil, fmt.Errorf("report 0x11: report id 0x%02x", b[0])
	}
	s := Sum16(b[:Len11-2])
	if b[Len11-2] != byte(s) || b[Len11-1] != byte(s>>8) {
		return nil, fmt.Errorf("report 0x11: bad checksum")
	}
	t := new(Table11)
	copy(t.b[:], b)
	return t, nil
}

func (t *Table11) Profile() byte { return t.b[3] }

func (t *Table11) Colors() *LightPayload {
	p := new(LightPayload)
	copy(p[:lightColors], t.b[colors11:colors11+lightColors])
	return p
}

func (t *Table11) SetColors(p *LightPayload) {
	copy(t.b[colors11:colors11+lightColors], p[:lightColors])
}

func (t *Table11) Brightness() int { return int(t.b[brightness11]) }

func (t *Table11) SetBrightness(pct int) error {
	if pct < 0 || pct > 100 {
		return fmt.Errorf("report 0x11: brightness %d is not from 0 to 100", pct)
	}
	t.b[brightness11] = byte(pct)
	return nil
}

func (t *Table11) Bytes() []byte {
	out := make([]byte, Len11)
	copy(out, t.b[:])
	s := Sum16(out[:Len11-2])
	out[Len11-2], out[Len11-1] = byte(s), byte(s>>8)
	return out
}
