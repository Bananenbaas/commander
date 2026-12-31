// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func auraExample(id uint16) device.HIDCollection {
	c := collection(0x0b05, id, device.OutputReport, 65, 0xec)
	c.Caps[1].ReportID = 0xec
	c.UsagePage, c.Usage = 0xff72, 0xa1
	return c
}

func mysticExample(n int) device.HIDCollection {
	c := collection(0x1462, 0x7c02, device.FeatureReport, n, 0x52)
	c.UsagePage, c.Usage = 1, 0
	return c
}

func boardBench(t *testing.T, c device.HIDCollection) *bench {
	b := newBench(t)
	b.cs = []device.HIDCollection{c}
	b.sys.BoardMaker = exampleMaker(c.Vendor)
	b.sys.Open = func(got device.HIDCollection, u Use) (Handle, error) {
		d, ok := boardReader(got)
		if !ok || u.Feature != (got.Vendor != 0x0b05) || u.Output != (got.Vendor == 0x0b05) {
			t.Fatalf("unexpected open %04x:%04x %+v", got.Vendor, got.Product, u)
		}
		f := NewFake(d, got)
		if b.setup != nil {
			b.setup(f)
		}
		b.fakes = append(b.fakes, f)
		return f, nil
	}
	return b
}

func TestBoardSecondCheck(t *testing.T) {
	for _, c := range []device.HIDCollection{auraExample(0x18f3), mysticExample(162)} {
		d, ok := boardReader(c)
		if !ok {
			t.Fatal("board missing")
		}
		c.InputLen++
		c.FeatureLen++
		if d.takes(c) {
			t.Fatal("the collection changed")
		}
		for i := range d.Reads {
			calls := 0
			o := openGate(t, d, func() error {
				calls++
				if calls > 1 {
					return ErrRefused
				}
				return nil
			})
			if _, err := o.g.read(d.Reads[i]); !errors.Is(err, ErrRefused) || len(o.f.Sent)+o.f.Reads != 0 {
				t.Fatal("the guard was bypassed")
			}
		}
	}
}

func TestBoardCollections(t *testing.T) {
	for _, id := range []uint16{0x18f3, 0x1939, 0x1aa6, 0x1bed, 0x19af, 0x1867, 0x1872, 0x18a3, 0x18a5} {
		c := auraExample(id)
		if id != 0x19af {
			c.UsagePage, c.Usage = 0xff00, 1
		}
		d, ok := boardReader(c)
		if !ok || len(d.Reads) != 2 || len(d.Zones) != 0 {
			t.Errorf("ASUS %04x", id)
		}
	}
	for _, n := range []int{112, 162, 185} {
		for _, id := range []uint16{0x1720, 0xb926, 0x7b12, 0x7d99, 0x7e30} {
			c := mysticExample(n)
			c.Product = id
			d, ok := boardReader(c)
			if !ok || len(d.Reads) != 1 || len(d.Zones) != 0 || len(d.packets()) != 0 {
				t.Errorf("MSI %04x length %d", id, n)
			}
			c.Vendor, c.Product = 0x0db0, 0x0076
			for _, page := range []uint16{1, 0xff00} {
				c.UsagePage = page
				c.Usage = 0
				if page == 0xff00 {
					c.Usage = 1
				}
				if _, ok := boardReader(c); !ok {
					t.Errorf("shared MSI page %x", page)
				}
			}
		}
	}
}

func TestOtherCollectionsOnlyGetWindowsDetails(t *testing.T) {
	for _, edit := range []func(*device.HIDCollection){
		func(c *device.HIDCollection) { c.Usage = 1 },
		func(c *device.HIDCollection) { c.UsagePage = 0xff00 },
		func(c *device.HIDCollection) { c.UsagePage, c.Usage = 0xff00, 1 },
		func(c *device.HIDCollection) { c.Vendor, c.Product = 0xdb0, 0x77 },
		func(c *device.HIDCollection) { c.Vendor, c.Product, c.UsagePage = 0xdb0, 0x76, 0xff00 },
		func(c *device.HIDCollection) { c.Vendor = 0x1463 },
		func(c *device.HIDCollection) { c.Caps = nil },
		func(c *device.HIDCollection) { c.Caps[0].ReportID = 0x53 },
	} {
		c := mysticExample(185)
		edit(&c)
		testNoBoardOpen(t, c)
	}
	for _, n := range []int{0, 111, 113, 161, 163, 184, 186, 512} {
		testNoBoardOpen(t, mysticExample(n))
	}
	for _, edit := range []func(*device.HIDCollection){
		func(c *device.HIDCollection) { c.Product = 0x1b29 },
		func(c *device.HIDCollection) { c.Product = 0x1889 },
		func(c *device.HIDCollection) { c.Product = 0x1234 },
		func(c *device.HIDCollection) { c.Vendor++ },
		func(c *device.HIDCollection) { c.UsagePage++ },
		func(c *device.HIDCollection) { c.Usage++ },
		func(c *device.HIDCollection) { c.InputLen-- },
		func(c *device.HIDCollection) { c.OutputLen++ },
		func(c *device.HIDCollection) { c.Caps = c.Caps[:1] },
		func(c *device.HIDCollection) { c.Caps[0].ReportID++ },
	} {
		c := auraExample(0x19af)
		edit(&c)
		testNoBoardOpen(t, c)
	}
}

func testNoBoardOpen(t *testing.T, c device.HIDCollection) {
	t.Helper()
	b := boardBench(t, c)
	opened := b.reads(nil)
	if c.Name == "" {
		b.cs[0].Name = b.sys.Personal[0] + "'s controller"
	}
	b.press("1", "", "n", "")
	if b.run() != 0 || len(b.fakes)+len(*opened) != 0 {
		t.Errorf("opened or failed: %+v", c)
	}
	name := c.Name
	if name == "" {
		name = textNameLeftOut
	}
	wants(t, "report", b.report.String(), name, fmt.Sprintf("feature %d bytes", c.FeatureLen))
	noBoardSecrets(t, b.report.String(), "SECRETSERIAL", b.sys.Personal[0])
}

func TestBoardPacketsAtTheGate(t *testing.T) {
	for _, c := range []device.HIDCollection{auraExample(0x19af), mysticExample(112), mysticExample(162), mysticExample(185), sharedMystic()} {
		d, ok := boardReader(c)
		if !ok {
			t.Fatal("missing board")
		}
		o := openGate(t, d, nil)
		for id := range 256 {
			if c.Vendor != 0x0b05 {
				for _, p := range []Packet{outputPacket(byte(id)), {Kind: device.FeatureReport, Bytes: []byte{byte(id)}}} {
					if !errors.Is(o.g.send(p), ErrRefused) {
						t.Fatalf("allowed %s %02x", p.Kind, id)
					}
				}
			}
			for _, kind := range []device.ReportKind{device.FeatureReport, device.OutputReport} {
				p := Packet{Kind: kind, Bytes: []byte{0xec, byte(id)}}
				err := o.g.send(p)
				allowed := c.Vendor == 0x0b05 && kind == device.OutputReport && (id == 0x82 || id == 0xb0)
				if allowed != (err == nil) {
					t.Fatalf("%s %x: %v", kind, id, err)
				}
			}
			_, err := o.g.read(Read{Answer: Packet{Kind: device.FeatureReport, Bytes: []byte{byte(id)}}})
			if (err == nil) != (c.Vendor != 0x0b05 && id == 0x52) {
				t.Fatalf("get %x: %v", id, err)
			}
		}
		if c.Vendor != 0x0b05 {
			if len(o.f.attempts) != 1 || o.f.attempts[0].op != "counted get" || o.f.Reads != 1 {
				t.Fatal("MSI got something other than a get")
			}
			continue
		}
		for _, id := range []byte{0x31, 0xb1, 0x35, 0x36, 0x3b, 0x3f, 0x40, 0x52} {
			p := outputPacket(0xec, id)
			if !errors.Is(o.g.send(p), ErrRefused) {
				t.Fatalf("allowed ec %02x", id)
			}
		}
		for _, cmd := range []byte{0x82, 0xb0} {
			for i := range 66 {
				p := make([]byte, max(65, i+1))
				p[0], p[1] = 0xec, cmd
				p[i] ^= 1
				if !errors.Is(o.g.send(Packet{Kind: device.OutputReport, Bytes: p}), ErrRefused) {
					t.Fatalf("changed byte %d", i)
				}
			}
		}
		wantSent(t, o.f.Sent, 65, "ec 82", "ec b0")
	}
}

func TestBoardReadsOnly(t *testing.T) {
	for _, id := range []uint16{0x18f3, 0x1867} {
		b := boardBench(t, auraExample(id))
		b.setup = func(f *Fake) {
			f.OnSend = func(p []byte) error {
				f.Queue = append(f.Queue, []byte{0x00, 0x02}, []byte{0xec, 0x99})
				a := make([]byte, 65)
				a[0], a[1] = 0xec, 2
				copy(a[2:], "AURA-GHIJKLM-NOPQ")
				if p[1] == 0xb0 {
					clear(a[2:])
					a[1], a[4], a[6], a[31], a[33], a[63] = 0x30, 0xaa, 3, 9, 2, 0xfe
				}
				f.Queue = append(f.Queue, a)
				return nil
			}
		}
		b.press("1", "", "n", "")
		if b.run() != 0 || len(b.fakes) != 1 {
			t.Fatal(b.out.String())
		}
		wantSent(t, b.fakes[0].Sent, 65, "ec 82", "ec b0")
		noBoardSecrets(t, b.report.String(), "AURA-GHIJKLM-NOPQ", "aa 00", " fe ", "x fe")
		wants(t, "report", b.report.String(), "firmware: AURA-GHIJKLM-NOP\n", "addressable headers: 3", "ec 30 + 4 bytes left out + 03", "The test only read information about this device.")
		if strings.Contains(b.report.String(), "RGB headers: 2") != (id == 0x18f3) {
			t.Error("old board or RGB count")
		}
		wants(t, "screen", b.out.String(), textNoSteps, "read only", "firmware", "headers")
	}
}

func TestMSIReadsOnly(t *testing.T) {
	for _, n := range []int{112, 162, 185} {
		c := mysticExample(n)
		b := boardBench(t, c)
		b.setup = func(f *Fake) {
			f.OnGet = func(p []byte) error {
				if len(p) != n || p[0] != 0x52 || !zero(p[1:]) {
					t.Fatalf("get % x", p)
				}
				return nil
			}
		}
		b.press("1", "", "n", "")
		if b.run() != 0 || len(b.fakes) != 1 || b.fakes[0].Reads != 1 || len(b.fakes[0].Sent) != 0 {
			t.Fatal(b.out.String())
		}
		wants(t, "screen", b.out.String(), textNoSteps, "read only", "lighting settings")
		wants(t, "report", b.report.String(), "read feature report 52", "JRGB1", "save flag", "The test only read information about this device.")
		if strings.Count(b.report.String(), "read feature report 52") != 1 {
			t.Error("expected the feature answer once")
		}
	}
}

func TestBoardRetryResumesAndStopEndsTheRead(t *testing.T) {
	for _, key := range []string{"", "stop"} {
		b := boardBench(t, auraExample(0x18f3))
		b.setup = func(f *Fake) {
			f.OnSend = func(p []byte) error {
				if p[1] == 0x82 {
					b.running = []string{"AuraService.exe"}
				}
				return nil
			}
		}
		b.press("1", "").then(key2{text: key, after: 3 * time.Second, do: func() { b.running = nil }}).press("n", "")
		code := b.run()
		var sent [][]byte
		for _, f := range b.fakes {
			sent = append(sent, f.Sent...)
		}
		if key == "stop" {
			if code != 1 || len(sent) != 1 {
				t.Fatal("sent after stop")
			}
		} else {
			wantSent(t, sent, 65, "ec 82", "ec b0")
		}
	}
}

type shortInput struct {
	Handle
	first []byte
}

func (h *shortInput) Read(wait time.Duration) ([]byte, error) {
	if h.first != nil {
		first := h.first
		h.first = nil
		return first, nil
	}
	return h.Handle.Read(wait)
}

func TestBoardWrongAnswers(t *testing.T) {
	c := auraExample(0x18f3)
	d, _ := boardReader(c)
	for _, bad := range [][]byte{{0xec, 2}, make([]byte, 66)} {
		bad[0], bad[1] = 0xec, 2
		o := openGate(t, d, nil)
		o.g.h = &shortInput{Handle: o.f, first: bad}
		a, err := o.g.read(d.Reads[0])
		if err != nil || a.Size() != 65 || !bytes.Equal(a.Bytes(), d.Reads[0].Example) {
			t.Error("accepted a different input length")
		}
	}
	b := boardBench(t, mysticExample(112))
	b.setup = func(f *Fake) {
		f.reads[0].Example[0] = 0x53
		copy(f.reads[0].Example[1:], "hidden")
	}
	b.press("1", "", "n", "")
	b.run()
	if strings.Contains(b.report.String(), "JRGB1:") || strings.Contains(b.report.String(), "read feature report 53") {
		t.Error("wrong feature report in the report")
	}
	noBoardSecrets(t, b.report.String(), "hidden")
	wants(t, "report", b.report.String(), "Not the expected answer: feature report of 112 bytes left out, because it has another report number\n")
}

func TestMSIGateChecksTheReportNumber(t *testing.T) {
	d, _ := boardReader(mysticExample(112))
	o := openGate(t, d, nil)
	o.f.reads[0].Example[0] = 0x53
	_, err := o.g.read(Read{Answer: d.Reads[0].Answer})
	if err == nil || len(o.seen) != 1 || o.seen[0].answer != "" {
		t.Error("the gate passed on a different report")
	}
}

func TestBoardLostReportAndStop(t *testing.T) {
	for _, c := range []device.HIDCollection{auraExample(0x18f3), mysticExample(185)} {
		b := boardBench(t, c)
		b.press("1", "").then(key2{text: "stop"}).press("n", "")
		if b.run() != 1 || len(b.fakes) != 0 {
			t.Error("opened after stop")
		}
		b = boardBench(t, c)
		b.press("1", "", "s", "n", "")
		b.sys.Programs = func() ([]string, error) { return nil, errors.New("list failed") }
		b.run()
		if len(b.fakes) != 0 {
			t.Fatal("opened when the program list failed")
		}
	}
}

func TestBoardProgramStops(t *testing.T) {
	for _, name := range []string{"ArmouryCrate", "LightingService", "AuraService", "MSI.CentralServer", "MSI_Central_Service", "Mystic_Light", "LEDKeeper2", "Dragon Center", "MSI Center", "OpenRGB"} {
		c := mysticExample(185)
		if slices.Contains([]string{"ArmouryCrate", "LightingService", "AuraService"}, name) {
			c = auraExample(0x19af)
		}
		b := boardBench(t, c)
		b.running = []string{name + ".exe"}
		b.press("1", "", "stop", "n", "")
		if b.run() != 1 || len(b.fakes) != 0 {
			t.Errorf("%s: %s", name, b.out.String())
		}
		wants(t, "screen", b.out.String(), "Still running", textStopped)
	}
	b := boardBench(t, auraExample(0x18f3))
	b.setup = func(f *Fake) {
		f.OnSend = func([]byte) error {
			b.running = []string{"LightingService.exe"}
			return nil
		}
	}
	b.press("1", "", "s", "n", "")
	b.run()
	if len(b.fakes) != 1 || len(b.fakes[0].Sent) != 1 || !b.fakes[0].Closed {
		t.Fatal("a second request got through")
	}
}

func TestBoardUnexpectedPacketInDefinition(t *testing.T) {
	for _, c := range []device.HIDCollection{auraExample(0x18f3), mysticExample(185)} {
		d, _ := boardReader(c)
		for _, kind := range []device.ReportKind{device.FeatureReport, device.OutputReport} {
			p := Packet{Kind: kind, Bytes: []byte{0x52, 1}}
			if c.Vendor == 0x0b05 {
				p.Bytes = []byte{0xec, 0x82, 1}
			}
			changed := d
			changed.Start = []Packet{p}
			if _, err := newGate(changed, c); err == nil {
				t.Fatal("a board accepted an extra command")
			}
		}
	}
}

func TestBoardNoOtherGetsEvenWhenListed(t *testing.T) {
	c := mysticExample(185)
	other := c.Caps[0]
	other.ReportID = 0x51
	c.Caps = append(c.Caps, other)
	d, _ := boardReader(c)
	d.Reads[0].Answer.Bytes[0] = 0x51
	if _, err := newGate(d, c); err == nil {
		t.Error("accepted a different feature report")
	}
}

func TestBoardCannotChangeSizeAtTheGate(t *testing.T) {
	for _, c := range []device.HIDCollection{auraExample(0x18f3), mysticExample(112)} {
		d, _ := boardReader(c)
		c.OutputLen++
		c.FeatureLen++
		if _, err := newGate(d, c); err == nil {
			t.Error("accepted a different report length")
		}
	}
}

func TestBoardDescriptionAndNames(t *testing.T) {
	for _, c := range []device.HIDCollection{auraExample(0x19af), mysticExample(112)} {
		c.Name = "HID Device"
		b := boardBench(t, c)
		b.press("1", "", "n", "")
		b.run()
		wants(t, "report", b.report.String(), "motherboard (", "HID Device", textReadOnly)
		if strings.Contains(b.out.String(), "Step 1") || strings.Contains(b.out.String(), "What color") {
			t.Fatal("color step on a board")
		}
	}
	b := boardBench(t, auraExample(0x18f3))
	b.setup = func(f *Fake) {
		copy(f.reads[0].Example[2:], b.sys.Personal[0]+"\x00hidden")
	}
	b.press("1", "", "n", "")
	b.run()
	noBoardSecrets(t, b.report.String(), b.sys.Personal[0], "hidden")
	wants(t, "report", b.report.String(), "read input report ec 02 + 63 bytes left out\n", textNoFirmwareName+"\n")
}

func TestBoardSkipAndNewCollection(t *testing.T) {
	c := mysticExample(162)
	b := boardBench(t, c)
	b.running = []string{"MSI.CentralServer.exe"}
	b.press("1", "", "s", "n", "")
	b.run()
	wants(t, "report", b.report.String(), "Skipped because MSI Center was running: MSI motherboard.")
	if len(b.fakes) != 0 {
		t.Error("read after skip")
	}
	b = boardBench(t, c)
	b.press("1", "").then(key2{text: "s", after: 3 * time.Second}).press("n", "")
	lists := 0
	b.sys.List = func() ([]device.HIDCollection, error) {
		lists++
		if lists > 1 {
			c.FeatureLen = 185
		}
		return []device.HIDCollection{c}, nil
	}
	b.run()
	if len(b.fakes) != 0 {
		t.Error("opened a changed collection")
	}
}

func TestBoardTextBeforeTheChoice(t *testing.T) {
	b := boardBench(t, mysticExample(185))
	b.press("1", "stop", "n", "")
	b.run()
	wants(t, "intro", b.out.String(), "Devices marked \"read only\" keep their colors.")
	if len(b.fakes) != 0 {
		t.Error("opened before Enter")
	}
}

func TestBoardAndColorJob(t *testing.T) {
	d := featureDevice()
	b := newBench(t, d)
	c := mysticExample(185)
	c.Path = "board"
	b.cs = append(b.cs, c)
	b.sys.BoardMaker = "MSI"
	var board *Fake
	open := b.sys.Open
	b.sys.Open = func(got device.HIDCollection, u Use) (Handle, error) {
		if got.Path == c.Path {
			rd, _ := boardReader(c)
			f := NewFake(rd, c)
			board = f
			return f, nil
		}
		return open(got, u)
	}
	b.press("all", "", "stop", "n", "")
	b.run()
	if board == nil || !board.Closed || len(board.Sent) > 0 || board.Reads != 1 {
		t.Fatal("expected a single get before the colors")
	}
	wants(t, "screen", b.out.String(), "MSI motherboard", textBoardOnly, textMSIRead)
}

func TestBoardExamples(t *testing.T) {
	seen := map[int]bool{}
	for _, d := range boardExamples() {
		if n := d.Example.FeatureLen; n > 0 {
			if !slices.Contains([]uint16{0x7c02, 0x7c34, 0x7c35}, d.Product) {
				t.Errorf("unknown example %04x", d.Product)
			}
			seen[n] = true
		}
	}
	for _, n := range []int{112, 162, 185} {
		if !seen[n] {
			t.Errorf("missing %d-byte example", n)
		}
	}
}

func TestDryBoards(t *testing.T) {
	var out bytes.Buffer
	if Run(context.Background(), DrySystem(AllDevices(), &out)) != 0 {
		t.Fatal("dry run failed")
	}
	wants(t, "screen", out.String(), "ASUS motherboard", "MSI motherboard", "ec 82 + 63 x 00", "ec b0 + 63 x 00", "feature report, 185 bytes: 52")
}

func TestASUSCountsAndName(t *testing.T) {
	d, _ := boardReader(auraExample(0x1bed))
	a := make([]byte, 65)
	a[0], a[1] = 0xec, 2
	copy(a[2:], "AURA\x00private")
	wants(t, "name", strings.Join(d.Reads[0].Facts(a), "\n"), "firmware: AURA")
	a[1], a[6], a[0x1f], a[0x21] = 0x30, 1, 2, 3
	wants(t, "table", strings.Join(d.Reads[1].Facts(a), "\n"), "addressable headers: 1", "LEDs including RGB headers: 2", "RGB headers: 3")
}

func TestMSISettings(t *testing.T) {
	for _, n := range []int{112, 162, 185} {
		d, _ := boardReader(mysticExample(n))
		a := make([]byte, n)
		a[0], a[n-1] = 0x52, 0x99
		offsets := map[int]string{1: "JRGB1", 11: "JRAINBOW1", 21: "JCORSAIR", 31: "outer ring", 41: "onboard"}
		first, count := 51, 6
		if n == 162 {
			count, offsets[151] = 10, "JRGB2"
		}
		if n == 185 {
			first, count = 84, 9
			offsets = map[int]string{1: "JRGB1", 11: "JPIPE1", 21: "JPIPE2", 31: "JRAINBOW1", 42: "JRAINBOW2", 53: "JCORSAIR", 64: "outer ring", 74: "onboard", 174: "JRGB2"}
		}
		for i := range count {
			offsets[first+10*i] = fmt.Sprintf("onboard %d", i+1)
		}
		for at := range offsets {
			copy(a[at:], []byte{byte(at % 47), 1, 2, 3, 0xde, 4, 5, 6, 0xff, 0xee})
			if n == 185 && at >= 31 && at <= 53 {
				a[at+10] = 19
			}
		}
		facts := d.Reads[0].Facts(a)
		if len(facts) != len(offsets)+1 {
			t.Fatalf("%d: %q", n, facts)
		}
		for at, name := range offsets {
			effect := fmt.Sprint(at % 47)
			switch at % 47 {
			case 0:
				effect = "off"
			case 2:
				effect = "breathing"
			case 1:
				effect = "one color"
			}
			size := 10
			if n == 185 && at >= 31 && at <= 53 {
				size++
			}
			if size == 11 {
				name += " (count 19)"
			}
			if n == 162 && at == 141 {
				name += " / JRAINBOW2"
			}
			want := fmt.Sprintf("%s: %s, #010203, #040506, speed 2, brightness 23, flags de ff", name, effect)
			if !slices.Contains(facts, want) {
				t.Errorf("missing %q", want)
			}
		}
		wants(t, "flag", facts[len(facts)-1], "save flag: 99")
		a[1], a[11] = 0, 2
		wants(t, "effects", strings.Join(d.Reads[0].Facts(a), "\n"), "JRGB1: off,", ": breathing,")
		a[1] = 83
		wants(t, "odd effect", strings.Join(d.Reads[0].Facts(a), "\n"), "JRGB1: effect 83, which the test doesn't know, so its settings are left out\n")
	}
}

func noBoardSecrets(t *testing.T, report string, words ...string) {
	t.Helper()
	for _, word := range words {
		for _, form := range []string{word, fmt.Sprintf("% x", word), fmt.Sprintf("%x", word)} {
			if strings.Contains(strings.ToLower(report), strings.ToLower(form)) {
				t.Errorf("report contains %q", form)
			}
		}
	}
}

func sharedMystic() device.HIDCollection {
	c := mysticExample(185)
	c.Vendor, c.Product = 0x0db0, 0x0076
	c.UsagePage, c.Usage = 0xff00, 1
	return c
}

func TestASUSRejectedInput(t *testing.T) {
	b := boardBench(t, auraExample(0x18f3))
	b.setup = func(f *Fake) {
		f.OnSend = func(p []byte) error {
			if p[1] == 0x82 {
				bad := make([]byte, 65)
				copy(bad, "hidden")
				f.Queue = append(f.Queue, bad)
			}
			return nil
		}
	}
	b.press("1", "", "n", "")
	b.run()
	noBoardSecrets(t, b.report.String(), "hidden")
	wants(t, "report", b.report.String(), "Not the expected answer: input report of 65 bytes left out, because it belongs to another command\n", "firmware: AURA-EXAMPLE-001")
}

func TestBoardNeedsAKnownMaker(t *testing.T) {
	for _, c := range []device.HIDCollection{auraExample(0x18f3), mysticExample(162), sharedMystic()} {
		c.Name = "A board"
		b := boardBench(t, c)
		b.sys.BoardMaker = ""
		opened := b.reads(nil)
		b.press("1", "", "n", "")
		if b.run() != 0 || len(b.fakes)+len(*opened) != 0 {
			t.Errorf("opened %04x without a maker", c.Vendor)
		}
	}
}

func TestBoardMaker(t *testing.T) {
	for _, c := range []device.HIDCollection{auraExample(0x18f3), mysticExample(162), sharedMystic()} {
		for _, maker := range []string{"ASUS", " ASUSTeK COMPUTER INC. ", "Micro-Star International Co., Ltd.", "msi", "Other", "Not MSI", "ASUStek Mouse"} {
			c.Name = "A board"
			b := boardBench(t, c)
			b.sys.BoardMaker = maker
			opened := b.reads(nil)
			b.press("1", "", "n", "")
			want := 0
			if c.Vendor == 0x0b05 && (maker == "ASUS" || maker == " ASUSTeK COMPUTER INC. ") ||
				c.Vendor != 0x0b05 && (maker == "msi" || maker == "Micro-Star International Co., Ltd.") {
				want = 1
			}
			if b.run() != 0 || len(b.fakes) != want || len(*opened) != 0 {
				t.Errorf("maker %q, vendor %04x: opened %d times", maker, c.Vendor, len(b.fakes))
			}
		}
	}
}

func TestBoardPeripherals(t *testing.T) {
	for _, id := range []uint16{0x7abc, 0x1234, 0xffff, 0x7e31} {
		c := mysticExample(112)
		c.Name, c.Product = "MSI Headset", id
		testNoBoardOpen(t, c)
	}
	for _, id := range []uint16{0x18f3, 0x1939, 0x1aa6, 0x1bed, 0x1867, 0x1872, 0x18a3, 0x18a5} {
		c := auraExample(id)
		c.Name, c.UsagePage, c.Usage = "ASUS Keyboard", 1, 6
		testNoBoardOpen(t, c)
		c.Name, c.UsagePage, c.Usage = "ASUS Mouse", 0xfeff, 2
		testNoBoardOpen(t, c)
	}
}

func TestMSIAnswerLength(t *testing.T) {
	for _, size := range []int{112, 162, 185} {
		for _, n := range []int{0, 1, size - 1, size + 1} {
			b := boardBench(t, mysticExample(size))
			b.setup = func(f *Fake) {
				a := make([]byte, n)
				copy(a, "\x52hidden")
				f.reads[0].Example = a
			}
			b.press("1", "", "n", "")
			b.run()
			report := b.report.String()
			unit := "bytes"
			if n == 1 {
				unit = "byte"
			}
			wants(t, "report", report, fmt.Sprintf("Not the expected answer: feature report of %d %s left out, because it", n, unit))
			noBoardSecrets(t, report, "hidden")
			if strings.Contains(report, "JRGB1:") || strings.Contains(report, "read feature report 52") {
				t.Errorf("used %d bytes for %d", n, size)
			}
		}
	}
}

func TestMSIAttempts(t *testing.T) {
	for _, c := range []device.HIDCollection{mysticExample(162), sharedMystic()} {
		for _, tc := range []struct {
			name  string
			keys  []string
			gets  int
			block bool
		}{
			{"normal", []string{"1", "", "n", ""}, 1, false},
			{"retry", []string{"1", "", "", "n", ""}, 1, true},
			{"skip", []string{"1", "", "s", "n", ""}, 0, true},
			{"stop at choice", []string{"stop"}, 0, false},
			{"stop before start", []string{"1", "stop", "n", ""}, 0, false},
			{"stop at retry", []string{"1", "", "stop", "n", ""}, 0, true},
			{"stop at page", []string{"1", "", "stop", ""}, 1, false},
			{"stop at close", []string{"1", "", "n", "stop"}, 1, false},
		} {
			t.Run(fmt.Sprintf("%04x/%s", c.Vendor, tc.name), func(t *testing.T) {
				b := boardBench(t, c)
				if tc.block {
					b.setup = func(f *Fake) { b.running = []string{"MSI.CentralServer.exe"} }
					b.press(tc.keys[:2]...)
					b.then(key2{text: tc.keys[2], after: 3 * time.Second, do: func() {
						if len(b.fakes) != 1 || !b.fakes[0].Closed {
							t.Fatal("expected a closed handle before the choice")
						}
						b.running, b.setup = nil, nil
					}}).press(tc.keys[3:]...)
				} else {
					b.press(tc.keys...)
				}
				code := b.run()
				stopped := slices.Contains(tc.keys, "stop") && tc.gets == 0
				if len(b.keys) != 0 || (code == 1) != stopped {
					t.Fatalf("code %d, %d answers left", code, len(b.keys))
				}
				gets := 0
				for _, f := range b.fakes {
					for _, a := range f.attempts {
						if a.op != "counted get" || len(a.report) != c.FeatureLen || a.report[0] != 0x52 || !zero(a.report[1:]) {
							t.Fatalf("unexpected %s of %d bytes", a.op, len(a.report))
						}
						gets++
					}
				}
				if gets != tc.gets {
					t.Errorf("%d gets, want %d", gets, tc.gets)
				}
			})
		}
	}
}

func TestFakeRecordsRefusedAttempts(t *testing.T) {
	f := NewFake(Device{}, mysticExample(112))
	b := []byte{0x53}
	for _, call := range []func([]byte) error{f.Write, f.SetFeature} {
		if call(b) == nil {
			t.Fatal("accepted a wrong report")
		}
	}
	if _, err := f.GetFeatureCount(b); err == nil {
		t.Fatal("accepted a wrong report")
	}
	if len(f.attempts) != 3 || len(f.Sent)+f.Reads != 0 {
		t.Fatal("missed a refused attempt")
	}
	for i, op := range []string{"write", "set", "counted get"} {
		if f.attempts[i].op != op || !bytes.Equal(f.attempts[i].report, b) {
			t.Errorf("missing %s", op)
		}
	}
}

func TestALineTellsNoMoreThanItsBytes(t *testing.T) {
	d := boardExamples()[1]
	r := d.Reads[0]
	b := make([]byte, r.Need)
	copy(b, "\x52\x01KLMNOPQR")
	b[11] = 1
	a, err := r.rule().Take(b, len(b))
	if err != nil {
		t.Fatal(err)
	}
	lines := r.facts(a)
	if lines[0] != "JRGB1: left out, because it has text where numbers belong" || !strings.HasPrefix(lines[1], "JRAINBOW1: one color, #000000") {
		t.Errorf("%q", lines[:2])
	}
	wants(t, "the bytes", a.String(), "52 01 + 8 bytes left out")
}
