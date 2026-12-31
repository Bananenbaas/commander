// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

var rgbAnswers = map[[2]byte][]byte{
	{0xff, 0xff}: {0xff, 0x00, 0x02, 0x00, 0x0b, 0x00, 0x04},
	{0x00, 0xff}: {0x00, 0x00, 0x00, 0x01, 0x04},
	{0x01, 0xff}: {0x01, 0x00, 0x00, 0x02, 0x04},
	{0x00, 0x02}: {0x00, 0x02, 0x00, 0x03, 0xc0, 0x05, 0x03, 0xe0},
	{0x00, 0x03}: {0x00, 0x03, 0x00, 0x0a, 0xc0, 0x01, 0x1e, 0x0b},
}

func fakeG703(t *testing.T, cable bool) (*hidpp.Fake, *hidpp.FakeMouse) {
	t.Helper()
	m := hidpp.NewFakeMouse()
	for sector, file := range map[uint16]string{0x0000: "sector-0000.bin", 0x0001: "sector-0001.bin"} {
		b, err := os.ReadFile(filepath.Join("..", "g703", "testdata", file))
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

type sentRequest struct {
	device   byte
	feature  uint16
	function byte
	params   []byte
}

func sentRequests(f *hidpp.Fake, m *hidpp.FakeMouse) []sentRequest {
	var out []sentRequest
	for _, w := range f.Written() {
		id := uint16(0xffff)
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

func readFake(t *testing.T, cable bool) (string, []sentRequest) {
	t.Helper()
	f, m := fakeG703(t, cable)
	var raw bytes.Buffer
	sum, names := readHIDPP(&raw, f, Access{Clock: fixedClock})
	if !slices.Equal(names, []string{"G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO"}) {
		t.Fatalf("the fake G703 answered as %q", names)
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
				"feature 0000 index 00 function 1 params 00 00 aa answer 04 02 aa + 13 x 00 (0.0 ms)\n",
				"feature 1001 index 06 function 0 params - answer 10 5b 00 + 13 x 00 (0.0 ms)\n",
				"feature 8071 index 07 function 0 params ff ff 00 answer ff 00 02 00 0b 00 04 00 + 8 x 00 (0.0 ms)\n",
				"feature 8100 index 08 function 5 params 00 00 00 ef answer 16 bytes of the profile memory (0.0 ms)\n",
				"sector 0000 bytes 0 to 15: 00 01 01 ff 00 02 00 ff 00 03 00 ff 00 04 00 ff\n",
				"sector 0001 bytes 0 to 15: 01 01 00 90 01 20 03 40 06 80 0c 00 00 ff ff ff\n",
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

func refusalSession() (*session, *hidpp.Fake) {
	f := &hidpp.Fake{}
	s := newSession(hidpp.New(f, hidpp.MouseIndex), &bytes.Buffer{}, Access{Clock: fixedClock})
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

	s, f := refusalSession()
	s.ask(featOnboard, 5, 0x00, 0x01, 0x00, 0xef)
	if n := len(f.Written()); n != 1 {
		t.Errorf("the allowed read wrote %d reports, want 1", n)
	}
}

func TestLookupRefusesAnIndexTheFeatureSetDisagreesWith(t *testing.T) {
	f := &hidpp.Fake{Answer: func(req []byte) [][]byte {
		r := bytes.Clone(req)
		clear(r[4:])
		if req[2] == 0 && req[3]>>4 == 0 {
			r[4] = 7
		}
		return [][]byte{r}
	}}
	s := newSession(hidpp.New(f, hidpp.MouseIndex), &bytes.Buffer{}, Access{Clock: fixedClock})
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

func TestStrangeCountsAreBounded(t *testing.T) {
	features := []uint16{featSet, featName, featBattery, featVoltage, featUnified, featControls, featDPI, featRate, featLED, featRGB, featOnboard}
	type call struct {
		id uint16
		fn byte
	}
	calls := map[call]int{}
	f := &hidpp.Fake{Answer: func(req []byte) [][]byte {
		r := bytes.Repeat([]byte{0xff}, hidpp.LongLen)
		copy(r, req[:4])
		fn := req[3] >> 4
		switch {
		case req[2] == 0 && fn == 0:
			r[4] = byte(slices.Index(features, uint16(req[4])<<8|uint16(req[5])) + 1)
		case req[2] == 0:
			r[4], r[5], r[6] = 4, 2, req[6]
		default:
			id := features[req[2]-1]
			calls[call{id, fn}]++
			if id == featRGB || id == featDPI || id == featLED {
				copy(r[4:], req[4:min(4+map[uint16]int{featRGB: 2, featDPI: 1, featLED: 1}[id], len(req))])
				if id == featLED && fn == 0 || id == featDPI && fn == 0 {
					r[4] = 0xff
				}
			}
			if id == featSet && fn == 1 && int(req[4]) <= len(features) {
				listed := features[req[4]-1]
				r[4], r[5] = byte(listed>>8), byte(listed)
			}
		}
		return [][]byte{r}
	}}
	readHIDPP(&bytes.Buffer{}, f, Access{Clock: fixedClock})
	for c, want := range map[call]int{
		{featSet, 1}:      64,
		{featName, 1}:     16,
		{featControls, 1}: 32,
		{featDPI, 1}:      4,
		{featDPI, 2}:      4,
		{featLED, 1}:      16,
		{featRGB, 0}:      1 + 16 + 16*16,
		{featOnboard, 5}:  0,
	} {
		if calls[c] != want {
			t.Errorf("feature %04x function %d was asked %d times, want %d", c.id, c.fn, calls[c], want)
		}
	}
}
