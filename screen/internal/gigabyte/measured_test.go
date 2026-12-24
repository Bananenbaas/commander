// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"bytes"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
)

var lightBlue = Color{G: 0xaa, B: 0xff}

const (
	fansBreathing = "cc 25 20 00000000000000 00 02 "
	fansCycle     = "cc 25 20 00000000000000 00 04 "
)

var measured = []struct {
	look Look
	sent string
}{
	{Look{Effect: EffectBreathing, Color: lightBlue, Brightness: 100, Speed: 1}, fansBreathing + "5a 00 ff aa 00 00 00000000 4006 4006 c8"},
	{Look{Effect: EffectBreathing, Color: lightBlue, Brightness: 100, Speed: 2}, fansBreathing + "5a 00 ff aa 00 00 00000000 b004 b004 c8"},
	{Look{Effect: EffectBreathing, Color: lightBlue, Brightness: 100, Speed: 3}, fansBreathing + "5a 00 ff aa 00 00 00000000 2003 2003 c8"},
	{Look{Effect: EffectBreathing, Color: lightBlue, Brightness: 100, Speed: 4}, fansBreathing + "5a 00 ff aa 00 00 00000000 5802 5802 c8"},
	{Look{Effect: EffectBreathing, Color: lightBlue, Brightness: 100, Speed: 5}, fansBreathing + "5a 00 ff aa 00 00 00000000 9001 9001 c8"},
	{Look{Effect: EffectCycle, Color: lightBlue, Brightness: 100, Speed: 1}, fansCycle + "5a 00 00 00 00 00 00000000 6009 9808 0000 0000 07"},
	{Look{Effect: EffectCycle, Color: lightBlue, Brightness: 100, Speed: 2}, fansCycle + "5a 00 00 00 00 00 00000000 4c04 8403 0000 0000 07"},
	{Look{Effect: EffectCycle, Color: lightBlue, Brightness: 100, Speed: 3}, fansCycle + "5a 00 00 00 00 00 00000000 bc02 f401 0000 0000 07"},
	{Look{Effect: EffectCycle, Color: lightBlue, Brightness: 100, Speed: 4}, fansCycle + "5a 00 00 00 00 00 00000000 f401 2c01 0000 0000 07"},
	{Look{Effect: EffectCycle, Color: lightBlue, Brightness: 100, Speed: 5}, fansCycle + "5a 00 00 00 00 00 00000000 2c01 6400 0000 0000 07"},
	{Look{Effect: EffectCycle, Color: lightBlue, Brightness: 50, Speed: 3}, fansCycle + "2d 00 00 00 00 00 00000000 bc02 f401 0000 0000 07"},
	{Look{Effect: EffectCycle, Color: lightBlue, Brightness: 20, Speed: 3}, fansCycle + "12 00 00 00 00 00 00000000 bc02 f401 0000 0000 07"},
	{Look{Effect: EffectCycle, Color: lightBlue, Brightness: 5, Speed: 3}, fansCycle + "05 00 00 00 00 00 00000000 bc02 f401 0000 0000 07"},
	{Look{Effect: EffectBreathing, Color: lightBlue, Brightness: 50, Speed: 3}, fansBreathing + "2d 00 ff aa 00 00 00000000 2003 2003 c8"},
	{Look{Effect: EffectBreathing, Color: Color{G: 0x55, B: 0x80}, Brightness: 100, Speed: 3}, fansBreathing + "5a 00 80 55 00 00 00000000 2003 2003 c8"},
}

func TestTheMeasuredReportsAreWhatThePageGives(t *testing.T) {
	fans := master(t).Zones[0]
	for _, m := range measured {
		if err := check(report(t, m.sent)); err != nil {
			t.Errorf("%+v: %v", m.look, err)
		}
		b, f := ready(t)
		if err := b.Show([]ZoneLook{{Zone: fans, Look: m.look}}); err != nil {
			t.Errorf("%+v: %v", m.look, err)
			continue
		}
		wantSent(t, f, "cc 32", m.sent, "cc 28 20")
	}
	z := master(t).Zones
	b, f := ready(t)
	if err := b.Show([]ZoneLook{
		{Zone: z[0], Look: Look{Effect: EffectColor, Color: lightBlue, Brightness: DefaultBrightness, Speed: DefaultSpeed}},
		{Zone: z[1], Look: Look{Effect: EffectBreathing, Color: lightBlue, Brightness: DefaultBrightness, Speed: DefaultSpeed}},
		{Zone: z[2], Look: Look{Effect: EffectCycle, Color: lightBlue, Brightness: DefaultBrightness, Speed: DefaultSpeed}},
	}); err != nil {
		t.Fatal(err)
	}
	wantSent(t, f,
		"cc 32",
		"cc 25 20 00000000000000 00 01 5a 00 ff aa",
		"cc 26 40 00000000000000 00 02 5a 00 ff aa 00 00 00000000 2003 2003 c8",
		"cc 23 08 00000000000000 00 04 5a 00 00 00 00 00 00000000 bc02 f401 0000 0000 07",
		"cc 28 68")
}

func TestBrightnessGoesByItsByteAndLeavesTheColor(t *testing.T) {
	c := Color{R: 0xff, G: 0x21, B: 0x07}
	z := master(t).Zones[2]
	last := byte(0)
	for percent := 1; percent <= MaxBrightness; percent++ {
		var level byte
		for _, e := range []Effect{EffectColor, EffectBreathing, EffectCycle} {
			p, err := Look{Effect: e, Color: c, Brightness: percent, Speed: 3}.packetFor(z)
			if err != nil {
				t.Fatal(err)
			}
			if err := check(p[:]); err != nil {
				t.Errorf("%s at %d: %v", e, percent, err)
			}
			if level == 0 {
				level = p[12]
			}
			if p[12] != level {
				t.Errorf("%s at %d: byte %02x, One color has %02x", e, percent, p[12], level)
			}
			if e != EffectCycle && !bytes.Equal(p[14:17], []byte{0x07, 0x21, 0xff}) {
				t.Errorf("%s at %d: the color became % x", e, percent, p[14:17])
			}
		}
		if off := int(level)*100 - 0x5a*percent; level == 0 || level < last || off < -50 || off > 50 {
			t.Errorf("%d percent is byte %02x", percent, level)
		}
		last = level
	}
	if last != 0x5a {
		t.Errorf("100 percent is byte %02x", last)
	}
}

func TestSpeedOutsideTheFiveStepsIsNotSent(t *testing.T) {
	for _, e := range Effects() {
		for _, speed := range []int{-1, 0, 6, 256} {
			if _, err := (Look{Effect: e, Brightness: 100, Speed: speed}).packetFor(master(t).Zones[0]); err == nil {
				t.Errorf("%s at speed %d gave a packet", e, speed)
			}
		}
	}
}

func inTheTable(p packet) bool {
	head := hex.EncodeToString(p[:12])
	registers := []string{"cc2520", "cc2640", "cc2308", "cc2410"}
	if !slices.Contains(registers, head[:6]) || strings.Trim(head[6:22], "0") != "" {
		return false
	}
	if p[12] < 1 || p[12] > 0x5a || p[13] != 0 {
		return false
	}
	color, tail := hex.EncodeToString(p[14:17]), strings.TrimRight(hex.EncodeToString(p[17:]), "0")
	switch head[22:] {
	case "01":
		return tail == ""
	case "02":
		return slices.Contains([]string{"000000000040064006c8", "0000000000b004b004c8", "000000000020032003c8", "000000000058025802c8", "000000000090019001c8"}, tail)
	case "04":
		return color == "000000" && slices.Contains([]string{
			"0000000000600998080000000007", "00000000004c0484030000000007", "0000000000bc02f4010000000007",
			"0000000000f4012c010000000007", "00000000002c0164000000000007"}, tail)
	}
	return false
}

func everyEffectPacket(t *testing.T, levels ...int) []packet {
	t.Helper()
	var out []packet
	for _, z := range master(t).Zones {
		for _, e := range Effects() {
			for speed := 1; speed <= MaxSpeed; speed++ {
				for _, percent := range levels {
					p, err := Look{Effect: e, Color: Color{R: 1, G: 2, B: 3}, Brightness: percent, Speed: speed}.packetFor(z)
					if err != nil {
						t.Fatal(err)
					}
					if !slices.Contains(out, p) {
						out = append(out, p)
					}
				}
			}
		}
	}
	return out
}

func TestOnlyTheTablePasses(t *testing.T) {
	packets := everyEffectPacket(t, 1, 50, 100)
	for _, p := range packets {
		if !inTheTable(p) || check(p[:]) != nil {
			t.Fatalf("% x: in the table %v, %v", p, inTheTable(p), check(p[:]))
		}
		for i := range p {
			for v := range 256 {
				q := p
				q[i] = byte(v)
				if err := check(q[:]); (err == nil) != inTheTable(q) {
					t.Errorf("% x with byte %d %02x: %v, in the table %v", p, i, v, err, inTheTable(q))
				} else if err != nil && !errors.Is(err, ErrRefused) {
					t.Errorf("% x: %v", q, err)
				}
			}
		}
	}
	for _, p := range packets {
		for _, other := range packets {
			for from := 11; from < 31; from++ {
				q := p
				copy(q[from:], other[from:])
				if (check(q[:]) == nil) != inTheTable(q) {
					t.Errorf("% x: %v, in the table %v", q, check(q[:]), inTheTable(q))
				}
			}
		}
	}
}

func TestATimingIsTakenWholeOrNotAtAll(t *testing.T) {
	rises := []uint16{0, 100, 300, 400, 500, 600, 700, 800, 900, 1100, 1200, 1600, 2200, 2400}
	for effect, want := range map[byte]int{effectStatic: 1, effectBreathing: 5, effectCycle: 5} {
		passed := 0
		for _, rise := range rises {
			for _, fall := range rises {
				for _, hold := range []uint16{0, 200} {
					for _, colors := range []byte{0, 1, 6, 7, 8} {
						p := packet{0xcc, 0x25, 0x20}
						p[11], p[12] = effect, 0x5a
						p[22], p[23], p[24], p[25] = byte(rise), byte(rise>>8), byte(fall), byte(fall>>8)
						p[26], p[30] = byte(hold), colors
						if check(p[:]) == nil {
							passed++
						}
					}
				}
			}
		}
		if passed != want {
			t.Errorf("effect %02x: %d timings pass, want %d", effect, passed, want)
		}
	}
}
