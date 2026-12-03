// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// rgbAnswers are the answers of our G703 to RGB effects function 0
// (docs/G703.md, rgb 2026-12-01), by the first two parameter bytes: the
// device, zone 0, zone 1, and effects 2 and 3 of zone 0. Other effects were
// not read; the fake gives an error for them.
var rgbAnswers = map[[2]byte][]byte{
	{0xff, 0xff}: {0xff, 0x00, 0x02, 0x00, 0x0b, 0x00, 0x04},
	{0x00, 0xff}: {0x00, 0x00, 0x00, 0x01, 0x04},
	{0x01, 0xff}: {0x01, 0x00, 0x00, 0x02, 0x04},
	{0x00, 0x02}: {0x00, 0x02, 0x00, 0x03, 0xc0, 0x05, 0x03, 0xe0},
	{0x00, 0x03}: {0x00, 0x03, 0x00, 0x0a, 0xc0, 0x01, 0x1e, 0x0b},
}

// fakeG703 is our G703 (hidpp.FakeMouse, with the directory and
// the profile sector of internal/g703/testdata) on a transport that
// records every report written. On the cable it answers as index ff; on
// the receiver as index 1, and the receiver answers for the others.
func fakeG703(t *testing.T, cable bool) (*hidpp.Fake, *hidpp.FakeMouse) {
	t.Helper()
	m := hidpp.NewFakeMouse()
	for sector, file := range map[uint16]string{0x0000: "sector-0000.bin", 0x0001: "sector-0001.bin"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "internal", "g703", "testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		m.Sectors[sector] = b
	}
	rgb := byte(slices.Index(m.Features, featRGB) + 1)
	f := m.Transport()
	inner := f.Answer
	f.Answer = func(req []byte) [][]byte {
		dev := req[1]
		if cable {
			if dev != cableIndex {
				return nil
			}
			req = bytes.Clone(req)
			req[1] = hidpp.MouseIndex
		}
		var out [][]byte
		if req[1] == hidpp.MouseIndex && req[2] == rgb && req[3]>>4 == 0 {
			r := make([]byte, hidpp.LongLen)
			if a, ok := rgbAnswers[[2]byte{req[4], req[5]}]; ok {
				copy(r, req[:4])
				copy(r[4:], a)
			} else {
				r[0], r[1], r[2], r[3], r[4], r[5] = hidpp.ReportLong, req[1], 0xff, req[2], req[3], 2
			}
			out = [][]byte{r}
		} else {
			out = inner(req)
		}
		if cable {
			for _, r := range out {
				r[1] = cableIndex
			}
		}
		return out
	}
	return f, m
}

// sent decodes the reports written to the fake mouse: the device index,
// the feature id behind the feature index, the function and the parameters.
type sentRequest struct {
	device   byte
	feature  uint16
	function byte
	params   []byte
}

func sentRequests(f *hidpp.Fake, m *hidpp.FakeMouse) []sentRequest {
	var out []sentRequest
	for _, w := range f.Written() {
		id := uint16(0xffff) // an index the mouse does not have
		switch {
		case w[2] == 0:
			id = 0
		case int(w[2]) <= len(m.Features):
			id = m.Features[w[2]-1]
		}
		out = append(out, sentRequest{device: w[1], feature: id, function: w[3] >> 4, params: w[4:]})
	}
	return out
}

// designTable is the table of reads in docs/design/device-test.md, minus
// 1004 function 0 (left out: neither source sends it).
var designTable = map[uint16][]byte{
	0x0000: {0, 1},
	0x0001: {0, 1},
	0x0005: {0, 1, 2},
	0x1000: {0},
	0x1001: {0},
	0x1004: {1},
	0x1b04: {0, 1},
	0x2201: {0, 1, 2},
	0x8060: {0, 1},
	0x8070: {0, 1},
	0x8071: {0},
	0x8100: {0, 2, 4, 5},
}

func TestAllowlistIsTheDesignTable(t *testing.T) {
	if !maps.EqualFunc(allowlist, designTable, slices.Equal[[]byte]) {
		t.Errorf("allowlist = %v, want %v", allowlist, designTable)
	}
}

var t0 = time.Date(2026, 12, 1, 14, 3, 0, 0, time.UTC)

func fixedClock() time.Time { return t0 }

func readFake(t *testing.T, cable bool) (string, []sentRequest) {
	t.Helper()
	f, m := fakeG703(t, cable)
	var raw bytes.Buffer
	sum, ok := readHIDPP(&raw, f, 0, fixedClock)
	if !ok {
		t.Fatal("the fake G703 did not answer")
	}
	return raw.String() + strings.Join(sum, "\n") + "\n", sentRequests(f, m)
}

func TestFullRunSendsOnlyAllowlisted(t *testing.T) {
	for _, cable := range []bool{false, true} {
		t.Run(fmt.Sprintf("cable=%v", cable), func(t *testing.T) {
			_, reqs := readFake(t, cable)
			if len(reqs) == 0 {
				t.Fatal("nothing sent")
			}
			var sectors []uint16
			for _, r := range reqs {
				fns, ok := designTable[r.feature]
				if !ok || !slices.Contains(fns, r.function) {
					t.Errorf("sent feature %04x function %d to index %02x: not in the design's table", r.feature, r.function, r.device)
				}
				if r.feature == featOnboard && r.function == onboardRead {
					sector := uint16(r.params[0])<<8 | uint16(r.params[1])
					off := int(r.params[2])<<8 | int(r.params[3])
					if off+readChunk > 255 {
						t.Errorf("read of sector %04x at %d reaches past it", sector, off)
					}
					if len(sectors) == 0 || sectors[len(sectors)-1] != sector {
						sectors = append(sectors, sector)
					}
				}
			}
			// The directory, then the five sectors it lists; 0002 to 0005
			// are not in the fake, so each stops at its first read.
			if want := []uint16{0, 1, 2, 3, 4, 5}; !slices.Equal(sectors, want) {
				t.Errorf("sectors read %04x, want %04x", sectors, want)
			}
		})
	}
}

func TestReceiverIndexes(t *testing.T) {
	_, reqs := readFake(t, false)
	pinged := map[byte]bool{}
	for _, r := range reqs {
		if r.feature == featRoot && r.function == 1 {
			pinged[r.device] = true
		}
		if r.device != hidpp.MouseIndex && !(r.feature == featRoot && r.function == 1) {
			t.Errorf("index %02x got more than the ping: feature %04x function %d", r.device, r.feature, r.function)
		}
	}
	for _, ix := range []byte{0xff, 1, 2, 3, 4, 5, 6} {
		if !pinged[ix] {
			t.Errorf("index %02x not pinged", ix)
		}
	}
	if len(pinged) != 7 {
		t.Errorf("pinged %v, want ff and 1 to 6", pinged)
	}
}

func TestFullRunReportLines(t *testing.T) {
	for _, cable := range []bool{false, true} {
		t.Run(fmt.Sprintf("cable=%v", cable), func(t *testing.T) {
			text, _ := readFake(t, cable)
			ix := "01"
			if cable {
				ix = "ff"
			}
			for _, want := range []string{
				"device index " + ix + "\n",
				"feature 0000 index 00 function 1 params 00 00 aa answer 04 02 aa 00 00 00 00 00 00 00 00 00 00 00 00 00 (0.0 ms)\n",
				"feature 1001 index 06 function 0 params - answer 10 5b 00 00 00 00 00 00 00 00 00 00 00 00 00 00 (0.0 ms)\n",
				"feature 8071 index 07 function 0 params ff ff 00 answer ff 00 02 00 0b 00 04 00 00 00 00 00 00 00 00 00 (0.0 ms)\n",
				"feature 8100 index 08 function 5 params 00 00 00 ef answer ",
				"device index " + ix + ": HID++ 4.2\n",
				"  features: 28\n",
				"    07 8071 RGB_EFFECTS\n",
				"  name: G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO\n",
				"  battery (1001): 4187 mV, flags 00, about 100% (Solaar's table)\n",
				"  DPI sensors (2201): 1\n",
				"    sensor 0: DPI 100 to 25600 in steps of 50\n",
				"  report rates (8060): 1, 2, 4, 8 ms (1000, 500, 250, 125 Hz)\n",
				"  RGB effects (8071): 2 zones\n",
				"    zone 0: location 0001, 4 effects, effect ids read: 0003 000a\n",
				"    zone 1: location 0002, 4 effects\n",
				"  onboard profiles (8100): memory model 1, profile format 4, macro format 1, 5 profiles (1 out of the box), 6 buttons, 16 sectors of 255 bytes\n",
				"  onboard mode: 01, the device's own memory\n",
				"  current profile: sector 0001\n",
				"  directory: 0001 enabled, 0002 not enabled, 0003 not enabled, 0004 not enabled, 0005 not enabled\n",
				"  sector 0000: read whole, its CRC matches\n",
				"  sector 0001: read whole, its CRC matches\n",
				"  sector 0002: not read whole\n",
			} {
				if !strings.Contains(text, want) {
					t.Errorf("report lacks %q", want)
				}
			}
			if t.Failed() {
				t.Log(text)
			}
		})
	}
}

// session on a transport that answers nothing, with the state a read of
// the G703 leaves: the sector size known and sector 0001 listed.
func refusalSession() (*session, *hidpp.Fake) {
	f := &hidpp.Fake{}
	s := newSession(hidpp.New(f, hidpp.MouseIndex), &bytes.Buffer{}, fixedClock)
	s.size = 255
	s.allow[0x0001] = true
	for id, ix := range map[uint16]byte{featOnboard: 8, featRGB: 7, featDPI: 11, featRate: 10, 0x0003: 2, featUnified: 12} {
		s.index[id] = ix
	}
	return s, f
}

func TestAllowlistRefusesWrites(t *testing.T) {
	for _, c := range []struct {
		name   string
		id     uint16
		fn     byte
		params []byte
	}{
		{"8100 set the onboard mode", featOnboard, 1, []byte{0x02}},
		{"8100 select a profile", featOnboard, 3, []byte{0x00, 0x01}},
		{"8100 write start", featOnboard, 6, []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0xff}},
		{"8100 write data", featOnboard, 7, make([]byte, 16)},
		{"8100 write end", featOnboard, 8, nil},
		{"8100 read of a sector the directory does not list", featOnboard, 5, []byte{0x00, 0x09, 0x00, 0x00}},
		{"8100 read past the sector", featOnboard, 5, []byte{0x00, 0x01, 0x00, 0xf0}},
		{"8100 read without a sector", featOnboard, 5, nil},
		{"8071 set cluster effect", featRGB, 1, []byte{0x00, 0x01}},
		{"2201 set the DPI", featDPI, 3, []byte{0x00, 0x03, 0x20}},
		{"8060 set the report rate", featRate, 2, []byte{0x01}},
		{"0003 firmware and serial", 0x0003, 0, nil},
		{"1004 capabilities", featUnified, 0, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, f := refusalSession()
			if _, err := s.ask(c.id, c.fn, c.params...); !errors.Is(err, errRefused) {
				t.Errorf("ask = %v, want errRefused", err)
			}
			if n := len(f.Written()); n != 0 {
				t.Errorf("%d reports written, want none", n)
			}
		})
	}

	// The control: an allowed read of a listed sector reaches the transport.
	s, f := refusalSession()
	s.ask(featOnboard, 5, 0x00, 0x01, 0x00, 0xef)
	if n := len(f.Written()); n != 1 {
		t.Errorf("the allowed read wrote %d reports, want 1", n)
	}
}

func TestLookupRefusesAnIndexTheFeatureSetDisagreesWith(t *testing.T) {
	// Root says 8100 is at index 7; the feature set has 8071 there.
	f := &hidpp.Fake{Answer: func(req []byte) [][]byte {
		r := bytes.Clone(req)
		clear(r[4:])
		if req[2] == 0 && req[3]>>4 == 0 {
			r[4] = 7
		}
		return [][]byte{r}
	}}
	s := newSession(hidpp.New(f, hidpp.MouseIndex), &bytes.Buffer{}, fixedClock)
	s.list = map[byte]uint16{0: featRoot, 7: featRGB, 8: featOnboard}
	if s.lookup(featOnboard) {
		t.Error("lookup took index 7 for 8100")
	}
	if _, err := s.ask(featOnboard, 0); !errors.Is(err, errNoIndex) {
		t.Errorf("ask after a refused lookup = %v, want errNoIndex", err)
	}
	if n := len(f.Written()); n != 1 {
		t.Errorf("%d reports written, want only the root lookup", n)
	}
}

const testPath = `\\?\hid#vid_1234&pid_5678&mi_01&col02#7&SERIAL4242&0&0001#{4d1e55b2-f16f-11cf-88cb-001111000030}`

func testCollections() []device.HIDCollection {
	return []device.HIDCollection{
		{
			Path: testPath, Vendor: 0x1234, Product: 0x5678, Release: 0x0102, Name: "Test device",
			Interface: 1, Number: 2, UsagePage: 0x0001, Usage: 0x0002, InputLen: 8,
			Caps: []device.HIDCap{
				{Kind: device.InputReport, ReportID: 0x01, Button: true, UsagePage: 0x0009, UsageMin: 1, UsageMax: 5},
				{Kind: device.InputReport, ReportID: 0x01, UsagePage: 0x0001, UsageMin: 0x30, UsageMax: 0x31, BitSize: 16, Count: 2},
			},
		},
		{Path: `\\?\hid#vid_046d&pid_c539&mi_02&col01#8&2a5b&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`,
			Vendor: 0x046d, Product: 0xc539, Name: "USB Receiver", Interface: 2, Number: 1, UsagePage: 0xff00, Usage: 1, InputLen: 7, OutputLen: 7},
		{Path: `\\?\hid#vid_046d&pid_c539&mi_02&col02#8&2a5b&0&0001#{4d1e55b2-f16f-11cf-88cb-001111000030}`,
			Vendor: 0x046d, Product: 0xc539, Name: "USB Receiver", Interface: 2, Number: 2, UsagePage: 0xff00, Usage: 2, InputLen: 20, OutputLen: 20},
	}
}

func TestListLines(t *testing.T) {
	devs := groupDevices(append(testCollections(),
		device.HIDCollection{Vendor: 0x046d, Product: 0xc090, Name: "G703 LIGHTSPEED"},
		device.HIDCollection{Vendor: 0x1234, Product: 0x9999}))
	got := listLines(devs)
	want := []string{
		"1. 1234:9999",
		"2. G703 LIGHTSPEED (046d:c090)",
		"3. Test device (1234:5678)",
		"4. USB Receiver (046d:c539)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("list = %q, want %q", got, want)
	}
	if n := len(devs[3].Collections); n != 2 {
		t.Errorf("the receiver has %d collections, want 2", n)
	}
}

// Collections of one device that Windows names differently are one device,
// named after the first name that is not Windows' own word for a collection
// (seen 2026-12-02: one device listed four times, as "HID-apparaat",
// "HID-muis" and so on).
func TestOneDeviceWithDifferentlyNamedCollections(t *testing.T) {
	devs := groupDevices([]device.HIDCollection{
		{Vendor: 0x1e7d, Product: 0x0006, Name: "HID-apparaat"},
		{Vendor: 0x1e7d, Product: 0x0006, Name: "HID-muis"},
		{Vendor: 0x046d, Product: 0xc090, Name: "HID-muis"},
		{Vendor: 0x046d, Product: 0xc090, Name: "G703 LIGHTSPEED"},
		{Vendor: 0x1e7d, Product: 0x0006, Name: "HID-toetsenbordapparaat"},
	})
	got := listLines(devs)
	want := []string{"1. G703 LIGHTSPEED (046d:c090)", "2. HID-apparaat (1e7d:0006)"}
	if !slices.Equal(got, want) {
		t.Errorf("list = %q, want %q", got, want)
	}
	if n := len(devs[1].Collections); n != 3 {
		t.Errorf("1e7d:0006 has %d collections, want 3", n)
	}
}

func TestAskDevices(t *testing.T) {
	var out bytes.Buffer
	sc := bufio.NewScanner(strings.NewReader("0\nabc\n+1\n3\n\n1;2\nall 2\n1 x\n 2 \n"))
	got, ok := askDevices(sc, &out, 2)
	if !ok || !slices.Equal(got, []int{2}) {
		t.Fatalf("askDevices = %v, %v, want [2], true", got, ok)
	}
	want := textWhich + "\n" + strings.Repeat("Type numbers from 1 to 2 with spaces between them, or all.\n", 8)
	if out.String() != want {
		t.Errorf("output %q, want %q", out.String(), want)
	}

	out.Reset()
	if _, ok := askDevices(bufio.NewScanner(strings.NewReader("10\n")), &out, 9); ok {
		t.Error("the end of the input gave devices")
	}
	if !strings.Contains(out.String(), "Type numbers from 1 to 9 with spaces between them, or all.\n") {
		t.Errorf("output %q", out.String())
	}
}

func TestParseDevices(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []int
	}{
		{"3", []int{3}},
		{"1 3 5", []int{1, 3, 5}},
		{"5 1 3", []int{1, 3, 5}},
		{"  4\t2   2 4 ", []int{2, 4}},
		{"all", []int{1, 2, 3, 4, 5}},
		{" ALL ", []int{1, 2, 3, 4, 5}},
		{"All", []int{1, 2, 3, 4, 5}},
		{"", nil},
		{"0", nil},
		{"6", nil},
		{"1 6", nil},
		{"01", nil},
		{"1,3", []int{1, 3}},
		{"1, 3, 5", []int{1, 3, 5}},
		{",", nil},
		{"1,,x", nil},
		{"all 1", nil},
		{"a l l", nil},
	} {
		if got := parseDevices(c.in, 5); !slices.Equal(got, c.want) {
			t.Errorf("parseDevices(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func testSystem(t *testing.T, open func(vendor, product uint16) (hidpp.Transport, error), opened *[]string) system {
	return system{
		list:      func() ([]device.HIDCollection, error) { return testCollections(), nil },
		openHIDPP: open,
		openURL: func(u string) error {
			*opened = append(*opened, u)
			return nil
		},
		showFile: func(path string) error {
			*opened = append(*opened, "file "+path)
			return nil
		},
		windows: "Windows 10.0.26200",
		dir:     t.TempDir(),
		now:     t0,
		clock:   fixedClock,
	}
}

func TestRunReceiver(t *testing.T) {
	f, m := fakeG703(t, false)
	m.Canned[0x0003] = map[byte][]byte{0: []byte("SER1AL9876"), 1: []byte("SER1AL9876"), 2: []byte("SER1AL9876")}
	var opened []string
	sys := testSystem(t, func(v, p uint16) (hidpp.Transport, error) {
		if v != 0x046d || p != 0xc539 {
			t.Errorf("opened %04x:%04x", v, p)
		}
		return f, nil
	}, &opened)
	var out bytes.Buffer
	code := run(strings.NewReader("2\ny\n\n"), &out, sys)
	if code != 0 {
		t.Errorf("exit code %d", code)
	}
	name := "devicetest-2026-12-01-1403.txt"
	path := filepath.Join(sys.dir, name)
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	o := out.String()
	wantOut := textTitle + "\n" + textIntro + "\n\n" + textList + "\n1. Test device (1234:5678)\n2. USB Receiver (046d:c539)\n\n" + textWhich + "\n" +
		"\n" +
		"Reading device 1 of 1: the USB Receiver. Do not unplug it.\n" +
		"USB Receiver (046d:c539): read.\n" +
		"\n" +
		"The report of 1 device is saved as " + name + " next to this program.\n" +
		"\n" +
		textAsk + "\n" +
		textShown + "\n" +
		"\n" +
		textEnd + "\n"
	if o != wantOut {
		t.Errorf("output:\n%s\nwant:\n%s", o, wantOut)
	}
	text := string(saved)
	for _, want := range []string{
		"Commander device test dev\nWindows 10.0.26200\nDate 2026-12-01 14:03 +0000\n\nDevice USB Receiver (046d:c539), release 0000\n",
		"1. interface 2, collection 1, usage page ff00 usage 0001, input 7, output 7, feature 0 bytes\n",
		"  name: G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if strings.Contains(o, "HID collections") {
		t.Error("the report is shown in the window")
	}
	if !t.Failed() && len(opened) != 2 {
		t.Fatalf("opened %q, want the page and the file", opened)
	}
	want := "https://github.com/Bananenbaas/commander/issues/new?body=Drag%20the%20report%20file%20here%3A%20devicetest-2026-12-01-1403.txt%0A%0ADevices%3A%0AUSB%20Receiver%20%28046d%3Ac539%29&title=Device%20test%3A%20USB%20Receiver%20%28046d%3Ac539%29"
	if opened[0] != want {
		t.Errorf("opened %q, want %q", opened[0], want)
	}
	if opened[1] != "file "+path {
		t.Errorf("showed %q, want the file %q", opened[1], path)
	}
	// The serial number of 0003 is never asked for.
	for _, r := range sentRequests(f, m) {
		if r.feature == 0x0003 {
			t.Errorf("sent function %d of 0003", r.function)
		}
	}
	checkNoSerial(t, text)
	checkNoSerial(t, o)
	if testing.Verbose() {
		t.Log(o)
	}
}

func checkNoSerial(t *testing.T, s string) {
	t.Helper()
	for _, bad := range []string{
		"SER1AL9876", "53 45 52 31 41 4c", // 0003's answer, as text and in hex
		"SERIAL4242", `\\?\`, "hid#", "4d1e55b2", "2a5b", // the device paths
	} {
		if strings.Contains(strings.ToLower(s), strings.ToLower(bad)) {
			t.Errorf("%q appears", bad)
		}
	}
}

func TestRunOtherDeviceSendsNothing(t *testing.T) {
	var opened []string
	sys := testSystem(t, func(v, p uint16) (hidpp.Transport, error) {
		t.Errorf("HID++ opened for %04x:%04x", v, p)
		return nil, errors.New("not here")
	}, &opened)
	var out bytes.Buffer
	run(strings.NewReader("1\nn\n\n"), &out, sys)
	saved, err := os.ReadFile(filepath.Join(sys.dir, "devicetest-2026-12-01-1403.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(saved)
	for _, want := range []string{
		"Device Test device (1234:5678), release 0102\n",
		"1. interface 1, collection 2, usage page 0001 usage 0002, input 8, output 0, feature 0 bytes\n",
		"   input report 01: buttons, usage page 0009 usages 0001 to 0005\n",
		"   input report 01: value, usage page 0001 usages 0030 to 0031, 16 bits x 2\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if strings.Contains(text, "HID++") {
		t.Error("the report has a HID++ part")
	}
	if len(opened) != 0 {
		t.Errorf("opened %q after n", opened)
	}
	checkNoSerial(t, text)
}

func TestRunNoAnswer(t *testing.T) {
	var opened []string
	silent := &hidpp.Fake{}
	sys := testSystem(t, func(uint16, uint16) (hidpp.Transport, error) { return silent, nil }, &opened)
	sys.wait = time.Millisecond
	var out bytes.Buffer
	run(strings.NewReader("2\nn\n\n"), &out, sys)
	if !strings.Contains(out.String(), textNoAnswer+"\n") {
		t.Errorf("output lacks the no-answer text:\n%s", out.String())
	}
	// Only pings went out: ff, then 1 to 6.
	for _, w := range silent.Written() {
		if w[2] != 0 || w[3]>>4 != 1 {
			t.Errorf("sent % x", w)
		}
	}
	if n := len(silent.Written()); n != 7 {
		t.Errorf("%d pings, want 7", n)
	}
}

func TestRunOpenErrorIsScrubbed(t *testing.T) {
	var opened []string
	sys := testSystem(t, func(uint16, uint16) (hidpp.Transport, error) {
		return nil, fmt.Errorf("could not open %s: access denied", testPath)
	}, &opened)
	var out bytes.Buffer
	run(strings.NewReader("2\nn\n\n"), &out, sys)
	checkNoSerial(t, out.String())
	if !strings.Contains(out.String(), textNoAnswer) {
		t.Error("no no-answer text")
	}
}

func TestRunNoDevices(t *testing.T) {
	var opened []string
	sys := testSystem(t, nil, &opened)
	sys.list = func() ([]device.HIDCollection, error) { return nil, nil }
	var out bytes.Buffer
	if code := run(strings.NewReader("\n"), &out, sys); code != 1 {
		t.Errorf("exit code %d", code)
	}
	want := textTitle + "\n" + textIntro + "\n\n" + textNoDevices + "\n" + textEnd + "\n"
	if out.String() != want {
		t.Errorf("output %q, want %q", out.String(), want)
	}
}

func TestRunCouldNotSave(t *testing.T) {
	var opened []string
	sys := testSystem(t, nil, &opened)
	sys.dir = filepath.Join(sys.dir, "missing")
	var out bytes.Buffer
	run(strings.NewReader("1\n\n"), &out, sys)
	o := out.String()
	if !strings.Contains(o, "Device Test device (1234:5678)") || !strings.HasSuffix(o, textNotSaved+"\n\n"+textEnd+"\n") {
		t.Errorf("output:\n%s", o)
	}
	if strings.Contains(o, textAsk) {
		t.Error("asked to open the page without a file")
	}
}

// threeDevices is testCollections plus a third device that gets nothing
// sent: the list is Test device, USB Receiver, Zeta pad.
func threeDevices() []device.HIDCollection {
	return append(testCollections(), device.HIDCollection{
		Vendor: 0x2222, Product: 0x0001, Name: "Zeta pad", Interface: -1, Number: -1, UsagePage: 0x000c, Usage: 0x0001, InputLen: 4,
	})
}

// Three devices in one run, the receiver in the middle silent: the run goes
// on with the third, and one file holds every part in list order.
func TestRunSeveralDevices(t *testing.T) {
	var opened []string
	silent := &hidpp.Fake{}
	sys := testSystem(t, func(v, p uint16) (hidpp.Transport, error) {
		if v != 0x046d || p != 0xc539 {
			t.Errorf("HID++ opened for %04x:%04x", v, p)
		}
		return silent, nil
	}, &opened)
	sys.list = func() ([]device.HIDCollection, error) { return threeDevices(), nil }
	sys.wait = time.Millisecond
	var out bytes.Buffer
	// A wrong answer first, then the three in another order, one twice.
	if code := run(strings.NewReader("1 and 2\n3, 1 2 1\ny\n\n"), &out, sys); code != 0 {
		t.Errorf("exit code %d", code)
	}
	name := "devicetest-2026-12-01-1403.txt"
	path := filepath.Join(sys.dir, name)
	o := out.String()
	wantOut := textTitle + "\n" + textIntro + "\n\n" + textList + "\n" +
		"1. Test device (1234:5678)\n2. USB Receiver (046d:c539)\n3. Zeta pad (2222:0001)\n\n" +
		textWhich + "\n" +
		"Type numbers from 1 to 3 with spaces between them, or all.\n" +
		"\n" +
		"Reading device 1 of 3: the Test device. Do not unplug it.\n" +
		"Test device (1234:5678): read.\n" +
		"Reading device 2 of 3: the USB Receiver. Do not unplug it.\n" +
		"USB Receiver (046d:c539): " + textNoAnswer + "\n" +
		"Reading device 3 of 3: the Zeta pad. Do not unplug it.\n" +
		"Zeta pad (2222:0001): read.\n" +
		"\n" +
		"The report of 3 devices is saved as " + name + " next to this program.\n" +
		"\n" +
		textAsk + "\n" +
		textShown + "\n" +
		"\n" +
		textEnd + "\n"
	if o != wantOut {
		t.Errorf("output:\n%s\nwant:\n%s", o, wantOut)
	}
	if testing.Verbose() {
		t.Log(o)
	}

	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(saved)
	if n := strings.Count(text, "Commander device test dev\n"); n != 1 {
		t.Errorf("the header is there %d times", n)
	}
	if !strings.HasPrefix(text, "Commander device test dev\nWindows 10.0.26200\nDate 2026-12-01 14:03 +0000\n\nDevice Test device (1234:5678), release 0102\n") {
		t.Errorf("report starts:\n%s", text)
	}
	// Every part as one device's report holds it, in list order.
	at := 0
	for _, want := range []string{
		"\nDevice Test device (1234:5678), release 0102\n",
		"\nSummary\nTest device (1234:5678), 1 HID collections\n",
		"\nDevice USB Receiver (046d:c539), release 0000\n",
		"\nHID++ requests, with the raw answer and the time each took\n",
		"\nSummary\nUSB Receiver (046d:c539), 2 HID collections\nno HID++ device answered\n",
		"\nDevice Zeta pad (2222:0001), release 0000\n",
		"1. usage page 000c usage 0001, input 4, output 0, feature 0 bytes\n",
		"\nSummary\nZeta pad (2222:0001), 1 HID collections\n",
	} {
		i := strings.Index(text[at:], want)
		if i < 0 {
			t.Errorf("report lacks %q after byte %d", want, at)
			continue
		}
		at += i + len(want)
	}
	if !strings.HasSuffix(text, "\nSummary\nZeta pad (2222:0001), 1 HID collections\n") {
		t.Error("the report does not end with the last device")
	}
	checkNoSerial(t, text)
	checkNoSerial(t, o)
	if t.Failed() {
		t.Log(text)
	}

	// Only pings went out, to the receiver alone.
	for _, w := range silent.Written() {
		if w[2] != 0 || w[3]>>4 != 1 {
			t.Errorf("sent % x", w)
		}
	}
	if n := len(silent.Written()); n != 7 {
		t.Errorf("%d pings, want 7", n)
	}

	if len(opened) != 2 {
		t.Fatalf("opened %q, want the page and the file", opened)
	}
	want := "https://github.com/Bananenbaas/commander/issues/new?" +
		"body=Drag%20the%20report%20file%20here%3A%20devicetest-2026-12-01-1403.txt%0A%0ADevices%3A%0A" +
		"Test%20device%20%281234%3A5678%29%0AUSB%20Receiver%20%28046d%3Ac539%29%0AZeta%20pad%20%282222%3A0001%29" +
		"&title=Device%20test%3A%203%20devices%20%28Test%20device%2C%20USB%20Receiver%2C%20Zeta%20pad%29"
	if opened[0] != want {
		t.Errorf("opened %q, want %q", opened[0], want)
	}
	if testing.Verbose() {
		t.Log(opened[0])
	}
	if opened[1] != "file "+path {
		t.Errorf("showed %q, want the file %q", opened[1], path)
	}
}

// "all" reads every device; after n nothing is opened.
func TestRunAllThenNo(t *testing.T) {
	var opened []string
	sys := testSystem(t, func(uint16, uint16) (hidpp.Transport, error) {
		return nil, fmt.Errorf("busy: %w", device.ErrNoReports)
	}, &opened)
	sys.list = func() ([]device.HIDCollection, error) { return threeDevices(), nil }
	var out bytes.Buffer
	run(strings.NewReader(" All \nn\n\n"), &out, sys)
	o := out.String()
	for _, want := range []string{
		"Reading device 1 of 3: the Test device.",
		"Reading device 2 of 3: the USB Receiver.",
		"Reading device 3 of 3: the Zeta pad.",
		"USB Receiver (046d:c539): read.\n",
		"The report of 3 devices is saved as devicetest-2026-12-01-1403.txt next to this program.\n",
	} {
		if !strings.Contains(o, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	if strings.Contains(o, textShown) {
		t.Error("said the folder is open after n")
	}
	if len(opened) != 0 {
		t.Errorf("opened %q after n", opened)
	}
	saved, err := os.ReadFile(filepath.Join(sys.dir, "devicetest-2026-12-01-1403.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(saved), "\nDevice "); n != 3 {
		t.Errorf("%d device parts, want 3", n)
	}
}

// When neither the browser nor the folder opens, the address and the full
// path of the file are shown instead.
func TestRunNothingOpens(t *testing.T) {
	var opened []string
	sys := testSystem(t, nil, &opened)
	sys.openURL = func(string) error { return errors.New("no browser") }
	sys.showFile = func(string) error { return errors.New("no explorer") }
	var out bytes.Buffer
	run(strings.NewReader("1\ny\n\n"), &out, sys)
	path := filepath.Join(sys.dir, "devicetest-2026-12-01-1403.txt")
	want := textAsk + "\n" + issuePage + "?body=Drag%20the%20report%20file%20here%3A%20devicetest-2026-12-01-1403.txt%0A%0ADevices%3A%0ATest%20device%20%281234%3A5678%29&title=Device%20test%3A%20Test%20device%20%281234%3A5678%29\n" +
		path + "\n\n" + textEnd + "\n"
	if o := out.String(); !strings.HasSuffix(o, want) || strings.Contains(o, textShown) {
		t.Errorf("output:\n%s\nwant it to end with:\n%s", o, want)
	}
}

func TestIssueURLLength(t *testing.T) {
	var devs []testDevice
	for i := range 60 {
		devs = append(devs, testDevice{Vendor: 0x1234, Product: uint16(i), Name: fmt.Sprintf("A rather long product name %02d", i)})
	}
	for _, n := range []int{1, 2, 5, 20, 60} {
		u := issueURL(devs[:n], "devicetest-2026-12-03-2150.txt")
		if len(u) >= issueMax {
			t.Errorf("%d devices: %d characters", n, len(u))
		}
		q, err := url.ParseQuery(strings.TrimPrefix(u, issuePage+"?"))
		if err != nil {
			t.Fatal(err)
		}
		title, body := q.Get("title"), q.Get("body")
		if !strings.HasPrefix(body, "Drag the report file here: devicetest-2026-12-03-2150.txt\n\nDevices:\nA rather long product name 00 (1234:0000)") {
			t.Errorf("%d devices: body %q", n, body)
		}
		if n == 1 {
			if title != "Device test: A rather long product name 00 (1234:0000)" {
				t.Errorf("title %q", title)
			}
			continue
		}
		prefix := fmt.Sprintf("Device test: %d devices (A rather long product name 00, ", n)
		if !strings.HasPrefix(title, prefix) || !strings.HasSuffix(title, ")") || strings.Contains(title, "(1234:") {
			t.Errorf("%d devices: title %q", n, title)
		}
		if n <= 5 {
			// Short enough: every name in the title, every device in the body.
			if strings.Contains(title, "...") || strings.Contains(body, "...") {
				t.Errorf("%d devices cut short: %q, %q", n, title, body)
			}
			if !strings.HasSuffix(body, fmt.Sprintf("\nA rather long product name %02d (1234:%04x)", n-1, n-1)) {
				t.Errorf("%d devices: body %q", n, body)
			}
		}
		if n == 60 && (!strings.HasSuffix(title, ", ...)") || !strings.HasSuffix(body, "\n...")) {
			t.Errorf("60 devices not cut short: %q, %q", title, body)
		}
		if t.Failed() {
			t.Log(u)
		}
	}
	// 20 devices: the names in the title are cut before the list in the body.
	u := issueURL(devs[:20], "devicetest-2026-12-03-2150.txt")
	q, _ := url.ParseQuery(strings.TrimPrefix(u, issuePage+"?"))
	if !strings.HasSuffix(q.Get("title"), ", ...)") || strings.Contains(q.Get("body"), "...") {
		t.Errorf("20 devices: %q, %q", q.Get("title"), q.Get("body"))
	}
}
