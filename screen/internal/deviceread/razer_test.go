// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// Source: the data sizes in driver/razerchromacommon.c and driver/razerkbd_driver.c, OpenRazer (GPL-2.0-or-later)
var designRazer = map[razerCmd]byte{
	{0x00, 0x81}: 0x02,
	{0x00, 0x84}: 0x02,
	{0x00, 0x86}: 0x02,
	{0x00, 0x85}: 0x01,
	{0x00, 0xc0}: 0x01,
	{0x04, 0x85}: 0x07,
	{0x04, 0x86}: 0x26,
	{0x07, 0x80}: 0x02,
	{0x07, 0x84}: 0x02,
	{0x07, 0x83}: 0x02,
	{0x07, 0x81}: 0x01,
	{0x03, 0x83}: 0x03,
	{0x0f, 0x84}: 0x03,
}

func TestRazerAllowlistIsTheDesignList(t *testing.T) {
	if len(razerAllowlist) != len(designRazer) {
		t.Errorf("allowlist has %d commands, the design %d", len(razerAllowlist), len(designRazer))
	}
	for _, c := range razerAllowlist {
		if _, ok := designRazer[c]; !ok {
			t.Errorf("allowlist has %02x %02x: not in the design", c.Class, c.ID)
		}
		if c.ID&0x80 == 0 {
			t.Errorf("allowlist has %02x %02x: bit 7 clear", c.Class, c.ID)
		}
		if c == razerSerial {
			t.Error("allowlist has the serial number")
		}
	}
}

func TestRazerTable(t *testing.T) {
	var kb, mice int
	for pid, p := range razerProducts {
		switch p.Kind {
		case razerKeyboard:
			kb++
			want := []razerRead{{0x00, 0x81, 0xff, 0x02, 0, 0}, {0x00, 0x84, 0xff, 0x02, 0, 0}, {0x00, 0x86, 0xff, 0x02, 0, 0}}
			if len(p.Reads) < 3 || !slices.Equal(p.Reads[:3], want) {
				t.Errorf("%04x %s: does not start with firmware, device mode and layout at ff", pid, p.Name)
			}
		case razerMouse:
			mice++
		}
		if !slices.Contains([]int{0, 1, 2, 3}, p.Interface) {
			t.Errorf("%04x %s: interface %d", pid, p.Name, p.Interface)
		}
		if !slices.Contains([]int{600, 4900, 31000, 59900, 400000}, p.WaitUS) {
			t.Errorf("%04x %s: wait %d us", pid, p.Name, p.WaitUS)
		}
		s := &razerSession{p: p}
		for _, r := range p.Reads {
			size, ok := designRazer[razerCmd{r.Class, r.ID}]
			if !ok || r.Size != size {
				t.Errorf("%04x %s: read %+v not in the design or of another size", pid, p.Name, r)
			}
			if !slices.Contains([]byte{0xff, 0x3f, 0x1f, 0x9f}, r.Tx) {
				t.Errorf("%04x %s: transaction id %02x", pid, p.Name, r.Tx)
			}
			if err := s.check(r); err != nil {
				t.Errorf("%04x %s: read %+v refused", pid, p.Name, r)
			}
		}
	}
	if kb != 126 || mice != 118 {
		t.Errorf("%d keyboards and %d mice, want 126 and 118", kb, mice)
	}

	// Source: driver/razermouse_driver.c and driver/razerkbd_driver.c, OpenRazer (GPL-2.0-or-later)
	for pid, want := range map[uint16]razerProduct{
		0x025c: {"BLACKWIDOW_V3_PRO_WIRELESS", razerKeyboard, 2, 4900, []razerRead{
			{0x00, 0x81, 0xff, 0x02, 0, 0}, {0x00, 0x84, 0xff, 0x02, 0, 0}, {0x00, 0x86, 0xff, 0x02, 0, 0},
			{0x07, 0x80, 0x9f, 0x02, 0, 0}, {0x07, 0x84, 0x9f, 0x02, 0, 0}, {0x07, 0x81, 0xff, 0x01, 0, 0},
			{0x0f, 0x84, 0x9f, 0x03, 0x01, 0x05},
		}},
		0x0203: {"BLACKWIDOW_CHROMA", razerKeyboard, 1, 600, []razerRead{
			{0x00, 0x81, 0xff, 0x02, 0, 0}, {0x00, 0x84, 0xff, 0x02, 0, 0}, {0x00, 0x86, 0xff, 0x02, 0, 0},
			{0x03, 0x83, 0xff, 0x03, 0x01, 0x05},
		}},
		0x007d: {"DEATHADDER_V2_PRO_WIRELESS", razerMouse, 0, 59900, []razerRead{
			{0x00, 0x81, 0x3f, 0x02, 0, 0}, {0x00, 0x84, 0x3f, 0x02, 0, 0}, {0x00, 0x85, 0x3f, 0x01, 0, 0},
			{0x04, 0x85, 0x3f, 0x07, 0, 0}, {0x04, 0x86, 0xff, 0x26, 0x01, 0}, {0x07, 0x80, 0x3f, 0x02, 0, 0},
			{0x07, 0x84, 0x3f, 0x02, 0, 0}, {0x07, 0x83, 0xff, 0x02, 0, 0}, {0x07, 0x81, 0xff, 0x01, 0, 0},
			{0x0f, 0x84, 0x3f, 0x03, 0x01, 0x04},
		}},
	} {
		got := razerProducts[pid]
		if got.Name != want.Name || got.Kind != want.Kind || got.Interface != want.Interface || got.WaitUS != want.WaitUS || !slices.Equal(got.Reads, want.Reads) {
			t.Errorf("%04x = %+v, want %+v", pid, got, want)
		}
	}
	for pid, want := range map[uint16]struct{ iface, wait int }{
		0x0099: {3, 600},
		0x0062: {0, 400000},
		0x00c1: {0, 59900},
		0x0088: {0, 31000},
		0x0271: {3, 4900},
	} {
		if p := razerProducts[pid]; p.Interface != want.iface || p.WaitUS != want.wait {
			t.Errorf("%04x: interface %d, wait %d, want %d, %d", pid, p.Interface, p.WaitUS, want.iface, want.wait)
		}
	}
	for _, pid := range []uint16{0x0013, 0x0016, 0x0029} {
		if _, ok := razerProducts[pid]; ok {
			t.Errorf("%04x is in the table", pid)
		}
	}
}

// Source: the example request in driver/razerchromacommon.c, OpenRazer (GPL-2.0-or-later)
func TestRazerCRC(t *testing.T) {
	for _, c := range []struct {
		r    razerRead
		head []byte
		crc  byte
	}{
		{razerRead{0x0f, 0x84, 0x3f, 0x03, 0x01, 0x04}, []byte{0x00, 0x3f, 0x00, 0x00, 0x00, 0x03, 0x0f, 0x84, 0x01, 0x04}, 0x8d},
		{razerRead{0x00, 0x81, 0xff, 0x02, 0, 0}, []byte{0x00, 0xff, 0x00, 0x00, 0x00, 0x02, 0x00, 0x81, 0x00, 0x00}, 0x83},
		{razerRead{0x04, 0x86, 0x1f, 0x26, 0x01, 0}, []byte{0x00, 0x1f, 0x00, 0x00, 0x00, 0x26, 0x04, 0x86, 0x01, 0x00}, 0xa5},
	} {
		b := razerReport(c.r)
		if len(b) != 90 {
			t.Fatalf("report of %d bytes", len(b))
		}
		want := make([]byte, 90)
		copy(want, c.head)
		want[88] = c.crc
		if !bytes.Equal(b, want) {
			t.Errorf("report %+v = % x, want % x", c.r, b, want)
		}
	}
}

type fakeRazer struct {
	log    []string
	sets   [][]byte
	answer func(req []byte) []byte
	next   []byte
	closed bool
}

func (f *fakeRazer) SetFeature(buf []byte) error {
	f.sets = append(f.sets, bytes.Clone(buf))
	f.log = append(f.log, "set")
	f.next = nil
	if f.answer != nil && len(buf) == razerBufLen {
		f.next = f.answer(bytes.Clone(buf[1:]))
	}
	return nil
}

func (f *fakeRazer) GetFeature(buf []byte) error {
	f.log = append(f.log, "get")
	if f.next == nil {
		return errors.New("the request was not answered")
	}
	copy(buf[1:], f.next)
	return nil
}

func (f *fakeRazer) GetFeatureCount(buf []byte) (int, error) { return len(f.next), f.GetFeature(buf) }

func (f *fakeRazer) Close() error { f.closed = true; return nil }

func (f *fakeRazer) sleep(d time.Duration) { f.log = append(f.log, "sleep "+d.String()) }

func answers(args map[razerCmd][]byte) func(req []byte) []byte {
	return func(req []byte) []byte {
		a := slices.Clone(req)
		defer func() { a[razerCRCAt] = razerCRC(a) }()
		v, ok := args[razerCmd{req[razerClassAt], req[razerIDAt]}]
		if (razerCmd{req[razerClassAt], req[razerIDAt]}) == (razerCmd{0x00, 0xc0}) {
			a[razerSizeAt] = 2
		}
		if !ok {
			a[razerStatusAt] = razerNotSupported
			return a
		}
		a[razerStatusAt] = razerSuccess
		copy(a[razerArgsAt:], v)
		return a
	}
}

var keyboardArgs = map[razerCmd][]byte{
	{0x00, 0x81}: {0x01, 0x02},
	{0x00, 0x84}: {0x00, 0x00},
	{0x00, 0x86}: {0x01},
	{0x07, 0x80}: {0x00, 204},
	{0x07, 0x84}: {0x00, 0x01},
	{0x07, 0x81}: {63},
	{0x0f, 0x84}: {0x01, 0x05, 128},
}

var mouseArgs = map[razerCmd][]byte{
	{0x00, 0x81}: {0x02, 0x05},
	{0x00, 0x84}: {0x03, 0x00},
	{0x00, 0x85}: {0x01},
	{0x04, 0x85}: {0x00, 0x06, 0x40, 0x03, 0x20},
	{0x04, 0x86}: {0x01, 0x02, 0x03, 0x01, 0x01, 0x90, 0x01, 0x90, 0, 0, 0x02, 0x03, 0x20, 0x03, 0x20, 0, 0, 0x03, 0x06, 0x40, 0x06, 0x40},
	{0x07, 0x80}: {0x00, 255},
	{0x07, 0x84}: {0x00, 0x00},
	{0x07, 0x83}: {0x01, 0x2c},
	{0x07, 0x81}: {38},
	{0x0f, 0x84}: {0x01, 0x04, 255},
}

const (
	razerKeyboardPath = `\\?\hid#vid_1532&pid_025c&mi_02&col01#9&RAZERSERIAL77&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`
	razerMousePath    = `\\?\hid#vid_1532&pid_007d&mi_00&col01#9&RAZERSERIAL77&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`
)

func razerKeyboardCollections() []device.HIDCollection {
	c := func(iface, number, featureLen int) device.HIDCollection {
		return device.HIDCollection{
			Path:   strings.Replace(razerKeyboardPath, "mi_02&col01", fmt.Sprintf("mi_%02x&col%02x", iface, number), 1),
			Vendor: razerVendor, Product: 0x025c, Name: "Razer BlackWidow V3 Pro",
			Interface: iface, Number: number, UsagePage: 0x0001, Usage: 0x0006, InputLen: 9, FeatureLen: featureLen,
		}
	}
	return []device.HIDCollection{c(0, -1, 0), c(1, -1, 0), c(2, 2, razerBufLen), c(2, 1, razerBufLen), c(3, 1, razerBufLen)}
}

func razerMouseCollections() []device.HIDCollection {
	return []device.HIDCollection{
		{Path: razerMousePath, Vendor: razerVendor, Product: 0x007d, Name: "Razer DeathAdder V2 Pro",
			Interface: 0, Number: 1, UsagePage: 0x0001, Usage: 0x0002, InputLen: 8, FeatureLen: razerBufLen},
		{Path: strings.Replace(razerMousePath, "mi_00", "mi_01", 1), Vendor: razerVendor, Product: 0x007d, Name: "Razer DeathAdder V2 Pro",
			Interface: 1, Number: 1, UsagePage: 0x0001, Usage: 0x0006, InputLen: 9, FeatureLen: razerBufLen},
	}
}

func runRazer(t *testing.T, cs []device.HIDCollection, f *fakeRazer) (out, report string, opened []device.HIDCollection) {
	t.Helper()
	out, report = readAll(cs, Access{
		OpenHIDPP: noHIDPP(t),
		OpenFeature: func(c device.HIDCollection) (FeatureTransport, error) {
			opened = append(opened, c)
			return f, nil
		},
		Sleep: f.sleep,
		Clock: fixedClock,
	})
	return out, report, opened
}

func checkSent(t *testing.T, f *fakeRazer, p razerProduct) {
	t.Helper()
	if len(f.sets) == 0 {
		t.Fatal("nothing sent")
	}
	var sent []razerRead
	for _, b := range f.sets {
		if len(b) != 91 || b[0] != 0 {
			t.Fatalf("sent % x: not 91 bytes with report id 0", b)
		}
		req := b[1:]
		r := razerRead{req[6], req[7], req[1], req[5], req[8], req[9]}
		if _, ok := designRazer[razerCmd{r.Class, r.ID}]; !ok || r.ID&0x80 == 0 {
			t.Errorf("sent %02x %02x: not in the design's list", r.Class, r.ID)
		}
		if !slices.Contains(p.Reads, r) {
			t.Errorf("sent %+v: not in the product's list", r)
		}
		var crc byte
		for _, x := range req[2:88] {
			crc ^= x
		}
		if req[88] != crc || req[0] != 0 || req[2] != 0 || req[3] != 0 || req[4] != 0 || req[89] != 0 || slices.ContainsFunc(req[10:88], func(x byte) bool { return x != 0 }) {
			t.Errorf("sent % x: not a read request with its CRC", req)
		}
		sent = append(sent, r)
	}
	if !slices.Equal(sent, p.Reads) {
		t.Errorf("sent %+v, want the product's reads in order %+v", sent, p.Reads)
	}
	wait := "sleep " + p.wait().String()
	var want []string
	for range p.Reads {
		want = append(want, "set", wait, "get")
	}
	if !slices.Equal(f.log, want) {
		t.Errorf("steps %q, want %q", f.log, want)
	}
	if !f.closed {
		t.Error("the collection was not closed")
	}
}

func TestRazerFullRunKeyboard(t *testing.T) {
	f := &fakeRazer{answer: answers(keyboardArgs)}
	out, text, opened := runRazer(t, razerKeyboardCollections(), f)
	if len(opened) != 1 || opened[0].Interface != 2 || opened[0].Number != 1 {
		t.Fatalf("opened %+v, want interface 2 collection 1", opened)
	}
	checkSent(t, f, razerProducts[0x025c])
	for _, want := range []string{
		"\nRazer requests (the protocol as OpenRazer describes it), with the answer and the time each took\n",
		"class 00 id 81 args 00 00 interface 2 transaction ff try 1 answer 00 02 ff 00 00 00 02 00 81 01 02 + 78 x 00 + 80 + 1 x 00 (0.0 ms)\n",
		"class 0f id 84 args 01 05 interface 2 transaction 9f try 1 answer 00 02 9f 00 00 00 03 0f 84 01 05 80 + 77 x 00 + 0c + 1 x 00 (0.0 ms)\n",
		" (0.0 ms)\n",
		"OpenRazer lists it as BLACKWIDOW_V3_PRO_WIRELESS, a keyboard; reports to interface 2, 4900 us between request and answer\n",
		"  firmware (00 81): v1.2\n",
		"  device mode (00 84): 00 00, normal\n",
		"  keyboard layout (00 86): 01\n",
		"  battery (07 80): 80% (204 of 255)\n",
		"  charging (07 84): yes\n",
		"  low battery threshold (07 81): 25% (63 of 255)\n",
		"  brightness of LED 05, backlight (0f 84): 128 of 255\n",
	} {
		if !strings.Contains(out+text, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if strings.Contains(out, silentRazer) || strings.Contains(text, "did not answer") {
		t.Error("said the device did not answer")
	}
	checkNoRazerSerial(t, out)
	checkNoRazerSerial(t, text)
	if t.Failed() {
		t.Log(text)
	}
}

func TestRazerFullRunMouse(t *testing.T) {
	f := &fakeRazer{answer: answers(mouseArgs)}
	out, text, opened := runRazer(t, razerMouseCollections(), f)
	if len(opened) != 1 || opened[0].Interface != 0 {
		t.Fatalf("opened %+v, want interface 0", opened)
	}
	checkSent(t, f, razerProducts[0x007d])
	for _, want := range []string{
		"class 00 id 81 args 00 00 interface 0 transaction 3f try 1 answer 00 02 3f 00 00 00 02 00 81 02 05 + 78 x 00 + 84",
		"class 04 id 86 args 01 00 interface 0 transaction ff try 1 answer 00 02 ff 00 00 00 26 04 86 01 02 03 01 01 90",
		"OpenRazer lists it as DEATHADDER_V2_PRO_WIRELESS, a mouse; reports to interface 0, 59900 us between request and answer\n",
		"  firmware (00 81): v2.5\n",
		"  device mode (00 84): 03 00, driver mode\n",
		"  polling rate (00 85): 1000 Hz\n",
		"  DPI (04 85): x 1600, y 800\n",
		"  DPI stages (04 86): 3, active 2: 400x400, 800x800, 1600x1600\n",
		"  battery (07 80): 100% (255 of 255)\n",
		"  charging (07 84): no\n",
		"  idle time (07 83): 300 s\n",
		"  low battery threshold (07 81): 15% (38 of 255)\n",
		"  brightness of LED 04, logo (0f 84): 255 of 255\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	checkNoRazerSerial(t, out)
	checkNoRazerSerial(t, text)
	if t.Failed() {
		t.Log(text)
	}
}

func checkNoRazerSerial(t *testing.T, s string) {
	t.Helper()
	checkNoSerial(t, s)
	if strings.Contains(strings.ToLower(s), "razerserial77") {
		t.Error("the serial of the device path appears")
	}
}

func razerSessionFor(p razerProduct) (*razerSession, *fakeRazer) {
	f := &fakeRazer{answer: answers(keyboardArgs)}
	return &razerSession{t: f, p: p, w: &bytes.Buffer{}, sleep: f.sleep, clock: fixedClock, stop: Access{}.stop}, f
}

func TestRazerRefusesWritesAndSerial(t *testing.T) {
	serial := razerRead{0x00, 0x82, 0xff, 0x16, 0, 0}
	modeSet := razerRead{0x00, 0x04, 0xff, 0x02, 0x03, 0x00}
	effect := razerRead{0x03, 0x0a, 0xff, 0x01, 0x00, 0}
	dpiSet := razerRead{0x04, 0x05, 0x1f, 0x07, 0x01, 0x03}
	pollSet := razerRead{0x00, 0x05, 0xff, 0x01, 0x01, 0}
	p := razerProducts[0x025c]
	p.Reads = append(slices.Clone(p.Reads), serial, modeSet, effect, dpiSet, pollSet)
	for _, c := range []struct {
		name string
		r    razerRead
	}{
		{"serial number 00 82", serial},
		{"device mode set 00 04", modeSet},
		{"effect 03 0a", effect},
		{"DPI set 04 05", dpiSet},
		{"polling rate set 00 05", pollSet},
		{"a read of the list the product does not get (DPI)", razerRead{0x04, 0x85, 0xff, 0x07, 0, 0}},
		{"a read of the product with another transaction id", razerRead{0x00, 0x81, 0x1f, 0x02, 0, 0}},
		{"a read of the product with another LED", razerRead{0x0f, 0x84, 0x9f, 0x03, 0x01, 0x04}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, f := razerSessionFor(p)
			if _, err := s.ask(c.r); !errors.Is(err, errRefused) {
				t.Errorf("ask = %v, want errRefused", err)
			}
			if len(f.sets) != 0 || len(f.log) != 0 {
				t.Errorf("sent %d reports, steps %q; want none", len(f.sets), f.log)
			}
			if !strings.Contains(s.w.(*bytes.Buffer).String(), "refused, not sent") {
				t.Error("the refusal is not in the report")
			}
		})
	}

	s, f := razerSessionFor(p)
	if _, err := s.ask(razerRead{0x00, 0x81, 0xff, 0x02, 0, 0}); err != nil {
		t.Errorf("the allowed read: %v", err)
	}
	if len(f.sets) != 1 {
		t.Errorf("the allowed read wrote %d reports, want 1", len(f.sets))
	}
}

func TestRazerAnswers(t *testing.T) {
	p := razerProducts[0x025c]
	tries := map[razerCmd]int{}
	f := &fakeRazer{answer: func(req []byte) []byte {
		cmd := razerCmd{req[razerClassAt], req[razerIDAt]}
		tries[cmd]++
		a := answers(keyboardArgs)(req)
		switch cmd {
		case razerCmd{0x00, 0x81}:
			a[razerStatusAt] = razerBusy
		case razerCmd{0x00, 0x84}:
			if tries[cmd] == 1 {
				a[razerIDAt] = 0x81
			}
		case razerCmd{0x00, 0x86}:
			a[razerStatusAt] = razerFailure
		case razerCmd{0x07, 0x80}:
			a[razerStatusAt] = razerNotSupported
		}
		a[razerCRCAt] = razerCRC(a)
		return a
	}}
	var raw bytes.Buffer
	sum, answered := readRazer(&raw, f, p, Access{Sleep: f.sleep, Clock: fixedClock})
	if !answered {
		t.Error("answered = false")
	}
	for cmd, want := range map[razerCmd]int{{0x00, 0x81}: 1, {0x00, 0x84}: 2, {0x00, 0x86}: 3, {0x07, 0x80}: 1, {0x07, 0x84}: 1} {
		if tries[cmd] != want {
			t.Errorf("%02x %02x sent %d times, want %d", cmd.Class, cmd.ID, tries[cmd], want)
		}
	}
	text := raw.String() + strings.Join(sum, "\n") + "\n"
	for _, want := range []string{
		"class 00 id 84 args 00 00 interface 2 transaction ff try 1 answer of 91 bytes left out, because it belongs to another command (0.0 ms)\n",
		"class 00 id 86 args 00 00 interface 2 transaction ff try 3 answer of 91 bytes left out, because the device says: failed (0.0 ms)\n",
		"answer of 91 bytes left out, because the device says: not supported (0.0 ms)\n",
		"  firmware (00 81): the device says: busy\n",
		"  device mode (00 84): 00 00, normal\n",
		"  keyboard layout (00 86): the device says: failed\n",
		"  battery (07 80): not supported\n",
		"  charging (07 84): yes\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	wait := "sleep " + p.wait().String()
	if want := []string{"set", wait, "get", "sleep 10ms", "set", wait, "get"}; !slices.Equal(f.log[3:10], want) {
		t.Errorf("steps of the device mode read %q, want %q", f.log[3:10], want)
	}
	if t.Failed() {
		t.Log(text)
	}
}

func TestRazerNoAnswer(t *testing.T) {
	for _, c := range []struct {
		name   string
		answer func([]byte) []byte
	}{
		{"nothing to read", nil},
		{"zeros", func([]byte) []byte { return make([]byte, razerReportLen) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeRazer{answer: c.answer}
			out, text, _ := runRazer(t, razerMouseCollections(), f)
			if !strings.Contains(out, silentRazer) {
				t.Errorf("output lacks the Razer no-answer text:\n%s", out)
			}
			if !strings.Contains(text, "\nthe Razer device did not answer\n") {
				t.Error("the summary does not say it")
			}
			p := razerProducts[0x007d]
			if n := len(f.sets); n != razerTries*len(p.Reads) {
				t.Errorf("%d reports sent, want %d tries of %d reads", n, razerTries, len(p.Reads))
			}
		})
	}
}

func TestRazerUnlistedSendsNothing(t *testing.T) {
	cs := razerMouseCollections()
	for i := range cs {
		cs[i].Product = 0xfff0
	}
	if _, ok := razerProducts[0xfff0]; ok {
		t.Fatal("fff0 is in the table")
	}
	f := &fakeRazer{answer: answers(mouseArgs)}
	out, text, opened := runRazer(t, cs, f)
	if len(opened) != 0 || len(f.log) != 0 {
		t.Errorf("opened %d collections, steps %q; want none", len(opened), f.log)
	}
	if !strings.Contains(text, "a Razer product OpenRazer does not list: nothing sent\n") {
		t.Errorf("report:\n%s", text)
	}
	if strings.Contains(text, "Razer requests") || strings.Contains(out, silentRazer) {
		t.Error("the report has a Razer part")
	}
}

func TestRazerNoCollectionOnTheInterface(t *testing.T) {
	cs := razerKeyboardCollections()
	cs = slices.DeleteFunc(cs, func(c device.HIDCollection) bool { return c.Interface == 2 })
	f := &fakeRazer{answer: answers(keyboardArgs)}
	out, text, opened := runRazer(t, cs, f)
	if len(opened) != 0 || len(f.sets) != 0 {
		t.Errorf("opened %+v, sent %d", opened, len(f.sets))
	}
	if !strings.Contains(text, "no collection with a 90-byte feature report on interface 2: nothing sent\n") {
		t.Errorf("report:\n%s", text)
	}
	if strings.Contains(out, silentRazer) {
		t.Error("said the device did not answer")
	}
}

func TestRazerCollection(t *testing.T) {
	one := device.HIDCollection{Vendor: razerVendor, Product: 0x0084, Interface: -1, Number: -1, FeatureLen: razerBufLen}
	dev := Group([]device.HIDCollection{one})[0]
	if _, ok := razerCollection(dev, 0); !ok {
		t.Error("a device with one interface is not interface 0")
	}
	if _, ok := razerCollection(dev, 3); ok {
		t.Error("a device with one interface is interface 3")
	}
	dev.Collections[0].FeatureLen = 65
	if _, ok := razerCollection(dev, 0); ok {
		t.Error("took a collection without the 90-byte report")
	}
}

func TestARazerDeviceThatCannotBeOpened(t *testing.T) {
	out, report := readAll(razerMouseCollections(), Access{
		OpenFeature: func(device.HIDCollection) (FeatureTransport, error) { return nil, errors.New("access denied") }, Clock: fixedClock,
	})
	if !strings.HasSuffix(out, silentRazer) || !strings.Contains(report, "\nthe Razer device could not be opened\n") {
		t.Errorf("outcome %q, report:\n%s", out, report)
	}
}
