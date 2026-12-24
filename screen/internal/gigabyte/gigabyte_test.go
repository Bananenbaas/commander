// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"bytes"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func report(t *testing.T, start string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(start, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return append(b, make([]byte, 64-len(b))...)
}

func ready(t *testing.T) (*Board, *Fake) {
	t.Helper()
	f := &Fake{Answer: ExampleAnswer()}
	b := New(f, nil)
	b.sleep = func(time.Duration) {}
	if _, err := b.ReadInfo(); err != nil {
		t.Fatal(err)
	}
	f.Sent = nil
	return b, f
}

func wantSent(t *testing.T, f *Fake, want ...string) {
	t.Helper()
	if len(f.Sent) != len(want) {
		t.Fatalf("%d packets sent, want %d: % x", len(f.Sent), len(want), f.Sent)
	}
	for i, w := range want {
		if !bytes.Equal(f.Sent[i], report(t, w)) {
			t.Errorf("packet %d\n got % x\nwant % x", i, f.Sent[i], report(t, w))
		}
	}
}

func all(zones []Zone, e Effect, c Color) []ZoneLook {
	looks := make([]ZoneLook, len(zones))
	for i, z := range zones {
		looks[i] = ZoneLook{Zone: z, Look: Look{Effect: e, Color: c, Brightness: 100, Speed: 3}}
	}
	return looks
}

func TestInfoPacketAndAnswer(t *testing.T) {
	answer := report(t, "cc 01 00 01 02 03 04 05 10 00 00 00"+
		"49 54 38 32 39 37 42 58 2d 47 42 58 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00"+
		"00 00 00 00 02 00 01 00 00 01 02 00 02 01 00 00 00 01 97 82")
	f := &Fake{Answer: answer}
	var seen []Exchange
	info, err := New(f, func(e Exchange) { seen = append(seen, e) }).ReadInfo()
	if err != nil {
		t.Fatal(err)
	}
	wantSent(t, f, "cc 60")
	want := Info{
		Name:        "IT8297BX-GBX",
		Version:     "2.3.4.5",
		HeaderLEDs:  [2]int{32, 64},
		HeaderOrder: [2]string{"GRB", "BGR"},
		BoardOrder:  "RGB",
	}
	if info != want {
		t.Errorf("got %+v, want %+v", info, want)
	}
	if len(seen) != 2 || seen[0].Read || !seen[1].Read {
		t.Fatalf("exchanges %+v", seen)
	}
	if got := seen[0].Hex(); got != "cc 60 + 62 x 00" {
		t.Errorf("sent shown as %q", got)
	}
	if got := seen[1].Hex(); !strings.HasSuffix(got, "02 01 00 00 xx xx xx xx + 4 x 00") || strings.Contains(got, "97 82") {
		t.Errorf("answer shown as %q", got)
	}
}

func TestLEDCounts(t *testing.T) {
	for code, want := range map[byte]int{0: 32, 1: 64, 2: 256, 3: 512, 4: 1024, 5: 0, 15: 0} {
		if got := ledCount(code); got != want {
			t.Errorf("code %d: %d, want %d", code, got, want)
		}
	}
}

func TestColorOrder(t *testing.T) {
	for in, want := range map[[4]byte]string{
		{0, 1, 2, 0}: "BGR",
		{1, 0, 2, 0}: "GBR",
		{2, 0, 1, 0}: "GRB",
		{0, 2, 1, 0}: "BRG",
		{2, 1, 0, 0}: "RGB",
		{1, 2, 0, 0}: "RBG",
		{0, 0, 0, 0}: "off",
		{1, 1, 0, 0}: "unknown",
		{3, 1, 0, 0}: "unknown",
		{2, 1, 0, 9}: "unknown",
	} {
		if got := colorOrder(in[:]); got != want {
			t.Errorf("% x: %q, want %q", in, got, want)
		}
	}
}

func TestStaticPerZone(t *testing.T) {
	c := Color{R: 0xff, G: 0x21, B: 0x07}
	for i, want := range [][]string{
		{"cc 32", "cc 25 20 00000000000000 00 01 5a 00 07 21 ff", "cc 28 20"},
		{"cc 32", "cc 26 40 00000000000000 00 01 5a 00 07 21 ff", "cc 28 40"},
		{"cc 23 08 00000000000000 00 01 5a 00 07 21 ff", "cc 28 08"},
		{"cc 24 10 00000000000000 00 01 5a 00 07 21 ff", "cc 28 10"},
	} {
		b, f := ready(t)
		if err := b.Show(all(master(t).Zones[i:i+1], EffectColor, c)); err != nil {
			t.Fatal(err)
		}
		wantSent(t, f, want...)
	}
}

func TestOffIsStaticBlack(t *testing.T) {
	b, f := ready(t)
	if err := b.Show(all(master(t).Zones[2:3], EffectOff, Color{R: 9, G: 9, B: 9})); err != nil {
		t.Fatal(err)
	}
	wantSent(t, f, "cc 23 08 00000000000000 00 01 5a", "cc 28 08")
}

func TestEffectsOnAllZones(t *testing.T) {
	b, f := ready(t)
	var waited time.Duration
	b.sleep = func(d time.Duration) { waited += d }
	if err := b.Show(all(master(t).Zones, EffectBreathing, Color{B: 0xff})); err != nil {
		t.Fatal(err)
	}
	if err := b.Show(all(master(t).Zones, EffectCycle, Color{})); err != nil {
		t.Fatal(err)
	}
	const (
		breathing = " 00000000000000 00 02 5a 00 ff 00 00 00 00000000 2003 2003 c800 0000 00"
		cycle     = " 00000000000000 00 04 5a 00 00 00 00 00 00000000 bc02 f401 0000 0000 07"
	)
	wantSent(t, f,
		"cc 32",
		"cc 25 20"+breathing, "cc 26 40"+breathing, "cc 23 08"+breathing, "cc 24 10"+breathing,
		"cc 28 78",
		"cc 25 20"+cycle, "cc 26 40"+cycle, "cc 23 08"+cycle, "cc 24 10"+cycle,
		"cc 28 78")
	if waited != 50*time.Millisecond {
		t.Errorf("waited %v after the header command, want 50ms once", waited)
	}
}

func TestOnlyListedCommandsPass(t *testing.T) {
	never := map[byte]string{
		0x31: "beat mode",
		0x33: "calibration",
		0x34: "LED counts",
		0x47: "keep lighting after power off",
		0x48: "lamp array",
		0x58: "LED colors",
		0x59: "LED colors",
		0x5e: "save to flash",
	}
	for cmd := range 256 {
		for _, fill := range []byte{0, 1, 0x08, 0x20, 0xff} {
			p := make([]byte, PacketLen)
			p[0], p[1], p[2] = 0xcc, byte(cmd), fill
			err := check(p)
			want := fill == 0 && (cmd == 0x60 || cmd == 0x32) || cmd == 0x28 && (fill == 0x08 || fill == 0x20)
			if (err == nil) != want {
				t.Errorf("command %02x %02x: err %v, want allowed %v (%s)", cmd, fill, err, want, never[byte(cmd)])
			}
			if err != nil && !errors.Is(err, ErrRefused) {
				t.Errorf("command %02x: %v", cmd, err)
			}
		}
	}
}

func TestResetIsRefused(t *testing.T) {
	for cmd := byte(0x20); cmd <= 0x27; cmd++ {
		if check(report(t, hex.EncodeToString([]byte{0xcc, cmd}))) == nil {
			t.Errorf("an all-zero effect %02x passed", cmd)
		}
	}
	for _, p := range []string{"cc 28", "cc 28 ff", "cc 28 ff 07", "cc 28 20 01"} {
		if check(report(t, p)) == nil {
			t.Errorf("%s passed", p)
		}
	}
}

func TestEveryChangedByteIsRefused(t *testing.T) {
	valid := append([]packet{infoPacket(), headersPacket(), applyPacket(master(t).Zones)}, everyEffectPacket(t, 100)...)
	for _, p := range valid {
		if err := check(p[:]); err != nil {
			t.Fatalf("% x: %v", p, err)
		}
		if check(p[:63]) == nil || check(append(p[:], 0)) == nil {
			t.Errorf("% x passed with another length", p)
		}
		for i := range p {
			isEffect := p[1] >= 0x20 && p[1] <= 0x27
			if i == 1 || p[1] == 0x28 && i == 2 || isEffect && i >= 14 && i <= 16 && p[11] != effectCycle {
				continue
			}
			for v := range 256 {
				q := p
				q[i] = byte(v)
				if q != p && check(q[:]) == nil && !(isEffect && i == 12 && v >= 1 && v <= 0x5a) {
					t.Errorf("% x passed with byte %d changed to %02x", p, i, v)
				}
			}
		}
	}
	if check(nil) == nil || check([]byte{0xcc}) == nil {
		t.Error("a short packet passed")
	}
}

func TestNothingRefusedReachesTheDevice(t *testing.T) {
	b, f := ready(t)
	if err := b.send(packet{0xcc, 0x5e}); !errors.Is(err, ErrRefused) {
		t.Errorf("err %v", err)
	}
	if err := b.Show(all([]Zone{{ID: "made up"}}, EffectColor, Color{R: 1})); !errors.Is(err, ErrRefused) {
		t.Errorf("err %v", err)
	}
	if err := b.Show(all(nil, EffectColor, Color{R: 1})); !errors.Is(err, ErrNoZone) {
		t.Errorf("err %v", err)
	}
	if len(f.Sent) != 0 {
		t.Errorf("sent % x", f.Sent)
	}
}

func TestNoLightBeforeTheControllerIsKnown(t *testing.T) {
	other := ExampleAnswer()
	copy(other[12:], "IT5711")
	second := ExampleAnswer()
	second[2] = 1
	for name, f := range map[string]*Fake{
		"empty":        {},
		"other name":   {Answer: other},
		"other number": {Answer: second},
		"read failed":  {Answer: ExampleAnswer(), GetErr: errors.New("gone")},
		"send failed":  {Answer: ExampleAnswer(), SetErr: errors.New("gone"), FailSet: 1},
	} {
		b := New(f, nil)
		if _, err := b.ReadInfo(); err == nil {
			t.Errorf("%s: no error", name)
		}
		if err := b.Show(all(master(t).Zones, EffectColor, Color{R: 1})); !errors.Is(err, ErrNotIdentified) {
			t.Errorf("%s: err %v", name, err)
		}
		if len(f.Sent) != 1 {
			t.Errorf("%s: %d packets sent, want 1", name, len(f.Sent))
		}
	}
}

func TestAFailedPacketStopsTheRest(t *testing.T) {
	b, f := ready(t)
	gone := errors.New("gone")
	f.SetErr, f.FailSet = gone, 3
	if err := b.Show(all(master(t).Zones, EffectColor, Color{R: 1})); !errors.Is(err, gone) {
		t.Errorf("err %v", err)
	}
	if len(f.Sent) != 3 {
		t.Errorf("%d packets sent, want 3", len(f.Sent))
	}
	if err := b.Close(); err != nil || !f.Closed {
		t.Errorf("close: %v, closed %v", err, f.Closed)
	}
}

func TestFind(t *testing.T) {
	good := device.HIDCollection{
		Vendor: 0x048d, Product: 0x8297, UsagePage: 0xff89, Usage: 0xcc, FeatureLen: 64,
		Caps: []device.HIDCap{{Kind: device.FeatureReport, ReportID: 0xcc, Button: true}},
	}
	with := func(change func(*device.HIDCollection)) device.HIDCollection {
		c := good
		c.Caps = slices.Clone(good.Caps)
		change(&c)
		return c
	}
	sibling := with(func(c *device.HIDCollection) { c.Usage, c.FeatureLen, c.Number = 0x10, 17, 1 })
	refused := errors.New("refused")
	for name, tt := range map[string]struct {
		in   []device.HIDCollection
		want error
	}{
		"found":         {[]device.HIDCollection{sibling, good}, nil},
		"nothing":       {nil, ErrNotFound},
		"other vendor":  {[]device.HIDCollection{with(func(c *device.HIDCollection) { c.Vendor = 0x0414 })}, ErrNotFound},
		"other product": {[]device.HIDCollection{with(func(c *device.HIDCollection) { c.Product = 0x5702 })}, ErrNotFound},
		"other page":    {[]device.HIDCollection{with(func(c *device.HIDCollection) { c.UsagePage = 0xff00 })}, refused},
		"other usage":   {[]device.HIDCollection{sibling}, refused},
		"new release":   {[]device.HIDCollection{sibling, with(func(c *device.HIDCollection) { c.Release = 0x7777 })}, nil},
		"twice on one":  {[]device.HIDCollection{good, with(func(c *device.HIDCollection) { c.Number = 2 })}, refused},
		"two":           {[]device.HIDCollection{good, good}, ErrMoreThanOne},
		"other length":  {[]device.HIDCollection{with(func(c *device.HIDCollection) { c.FeatureLen = 65 })}, refused},
		"other report":  {[]device.HIDCollection{with(func(c *device.HIDCollection) { c.Caps[0].ReportID = 0x5a })}, refused},
	} {
		c, err := Find(tt.in)
		var le *device.LayoutError
		if errors.As(err, &le) {
			if le.Version != "" {
				t.Errorf("%s: a version that was never measured: %q", name, le.Version)
			}
			err = refused
		}
		if !errors.Is(err, tt.want) || (err == nil) != (c.Vendor != 0) {
			t.Errorf("%s: %v, %v", name, c, err)
		}
		is, perr := present(func() ([]device.HIDCollection, error) { return tt.in, nil })
		if is != (tt.want == nil) || (perr == nil) != (tt.want == nil || tt.want == ErrNotFound) {
			t.Errorf("%s: present = %v, %v", name, is, perr)
		}
	}
}

func TestRealAnswerIsAccepted(t *testing.T) {
	answer := make([]byte, PacketLen)
	copy(answer, []byte{0x00, 0x01, 0x00, 0x01, 0x01, 0x00, 0x06, 0x00})
	copy(answer[12:], "IT8297BX-GBX570")
	copy(answer[44:], []byte{0x02, 0x00, 0x01, 0x00, 0x02, 0x01, 0x00, 0x00, 0x00, 0x01, 0x02, 0x00})
	for _, first := range []byte{0x00, ReportID} {
		answer[0] = first
		info, err := parseInfo(packet(answer))
		if err != nil {
			t.Fatalf("first byte %02x: %v", first, err)
		}
		if info.Name != "IT8297BX-GBX570" || info.Version != "1.0.6.0" {
			t.Errorf("first byte %02x: got %+v", first, info)
		}
	}
	answer[0] = 0x5a
	if _, err := parseInfo(packet(answer)); !errors.Is(err, ErrUnexpectedAnswer) {
		t.Errorf("first byte 5a: %v, want %v", err, ErrUnexpectedAnswer)
	}
}

func TestShowOwnLookPerZone(t *testing.T) {
	b, f := ready(t)
	z := master(t).Zones
	err := b.Show([]ZoneLook{
		{Zone: z[0], Look: Look{Effect: EffectColor, Color: Color{R: 255, G: 128, B: 1}, Brightness: 50, Speed: 1}},
		{Zone: z[1], Look: Look{Effect: EffectCycle, Color: Color{R: 255}, Brightness: 40, Speed: 5}},
		{Zone: z[2], Look: Look{Effect: EffectBreathing, Color: Color{B: 200}, Brightness: 10, Speed: 5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantSent(t, f,
		"cc 32",
		"cc 25 20 00000000000000 00 01 2d 00 01 80 ff",
		"cc 26 40 00000000000000 00 04 24 00 00 00 00 00 00000000 2c01 6400 0000 0000 07",
		"cc 23 08 00000000000000 00 02 09 00 c8 00 00 00 00000000 9001 9001 c800",
		"cc 28 68")
}

func TestShowRefusesBeforeTheFirstPacket(t *testing.T) {
	b, f := ready(t)
	z := master(t).Zones
	good := Look{Effect: EffectColor, Color: Color{R: 1}, Brightness: 100, Speed: 3}
	for name, bad := range map[string]ZoneLook{
		"no effect":      {Zone: z[1], Look: Look{Brightness: 100, Speed: 3}},
		"unknown effect": {Zone: z[1], Look: Look{Effect: "wave", Brightness: 100, Speed: 3}},
		"brightness 0":   {Zone: z[1], Look: Look{Effect: EffectColor, Speed: 3}},
		"brightness 101": {Zone: z[1], Look: Look{Effect: EffectColor, Brightness: 101, Speed: 3}},
		"speed 0":        {Zone: z[1], Look: Look{Effect: EffectCycle, Brightness: 100}},
		"speed 6":        {Zone: z[1], Look: Look{Effect: EffectCycle, Brightness: 100, Speed: 6}},
		"unknown zone":   {Zone: Zone{ID: "x", index: 1}, Look: good},
		"no register":    {Zone: Zone{ID: "x", index: 9}, Look: good},
	} {
		if err := b.Show([]ZoneLook{{Zone: z[0], Look: good}, bad}); err == nil || len(f.Sent) != 0 {
			t.Errorf("%s: err %v, %d packets sent", name, err, len(f.Sent))
		}
	}
}

func TestAdjustsSaysWhatReachesTheController(t *testing.T) {
	z := master(t).Zones[2]
	for _, e := range Effects() {
		sent := func(brightness, speed int) packet {
			p, err := Look{Effect: e, Color: Color{R: 200}, Brightness: brightness, Speed: speed}.packetFor(z)
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		if got := sent(100, 3) != sent(50, 3); got != Adjusts(e).Brightness {
			t.Errorf("%s: brightness changes the packet %v, Adjusts says %v", e, got, !got)
		}
		if got := sent(100, 1) != sent(100, 5); got != Adjusts(e).Speed {
			t.Errorf("%s: speed changes the packet %v, Adjusts says %v", e, got, !got)
		}
	}
}
