// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

type readDevice struct {
	c      device.HIDCollection
	sent   [][]byte
	answer func(request []byte) []byte
	closed bool
}

func (d *readDevice) SetFeature(b []byte) error { return d.Write(b) }

func (d *readDevice) Write(b []byte) error {
	d.sent = append(d.sent, bytes.Clone(b))
	return nil
}

func (d *readDevice) GetFeature(b []byte) error {
	if d.answer == nil {
		return errors.New("no answer")
	}
	request := b
	if len(d.sent) > 0 {
		request = d.sent[len(d.sent)-1]
	}
	copy(b, d.answer(request))
	return nil
}

func (d *readDevice) GetFeatureCount(b []byte) (int, error) { return len(b), d.GetFeature(b) }

func (d *readDevice) Read(time.Duration) ([]byte, error) {
	if d.answer == nil {
		return nil, device.ErrTimeout
	}
	b := make([]byte, d.c.InputLen)
	copy(b, d.answer(d.sent[len(d.sent)-1]))
	return b, nil
}

func (d *readDevice) Flush() error { return nil }
func (d *readDevice) Close() error { d.closed = true; return nil }

func (b *bench) reads(answer func(request []byte) []byte) *[]*readDevice {
	var all []*readDevice
	open := func(c device.HIDCollection) *readDevice {
		d := &readDevice{c: c, answer: answer}
		all = append(all, d)
		return d
	}
	b.sys.Access = deviceread.Access{
		OpenHIDPP:   func(uint16, uint16) (hidpp.Transport, error) { return &hidpp.Fake{}, nil },
		OpenFeature: func(c device.HIDCollection) (deviceread.FeatureTransport, error) { return open(c), nil },
		OpenReports: func(c device.HIDCollection) (deviceread.ReportTransport, error) { return open(c), nil },
		Sleep:       func(time.Duration) {},
		Clock:       b.sys.Now,
		Wait:        time.Millisecond,
	}
	return &all
}

func razerAnswers(request []byte) []byte {
	a := bytes.Clone(request)
	a[1] = 2
	return a
}

func TestAKrakenIsReadAtTheLengthWindowsLists(t *testing.T) {
	for product, length := range map[uint16]int{0x300c: 64, 0x3012: 512} {
		b := newBench(t, deviceOf(t, 0x1e71, 0x2012))
		b.cs = []device.HIDCollection{nzxtCollection(product, length, []byte{0x10, 0x30, 0x70, 0x72, 0x74}, []byte{0x11, 0x31, 0x75})}
		all := b.reads(func(request []byte) []byte {
			if request[0] == 0x74 {
				return filled(t, 64, "75 01 53 45 52 49 41 4c 20 34 32 31 32 33 34 1f 02 34 08 3c 00 00 00 84 03 28")
			}
			return []byte{request[0] + 1, request[1], 'S', 0, 0, 0, 'S', 'E', 'R', 'I', 'A', 'L'}
		})
		b.press("1", "", "n", "")
		if code := b.run(); code != 0 || b.opened != 0 {
			t.Fatalf("code %d, opened %d times for colors\n%s", code, b.opened, b.out.String())
		}
		if len(*all) != 1 || !(*all)[0].closed {
			t.Fatalf("opened %d collections", len(*all))
		}
		wantSent(t, (*all)[0].sent, length, "10 01", "74 01", "30 01")
		wants(t, "screen", b.out.String(), fmt.Sprintf("(1e71:%04x): read only\n", product), textNoSteps, "Reading the NZXT Kraken Elite", "The report now has the information from the NZXT Kraken Elite")
		wants(t, "report", b.report.String(),
			"\nKraken requests (", "output report 74 01 answer 75 01 + 13 bytes left out + 1f 02 34 08 3c 00 00 00 84 03 28 + ",
			"  status (74 01): liquid 31.2 \u00b0C, pump 2100 rpm at 60 %, fan 900 rpm at 40 %\n", "  serial number: not read\n")
		if strings.Contains(b.report.String(), "53") {
			t.Error("the report has a byte of the serial number")
		}
	}
}

func TestOtherRazerDevicesAreRead(t *testing.T) {
	b := newBench(t, deviceOf(t, 0x1532, 0x0099))
	b.cs = []device.HIDCollection{{Path: `\\?\hid#SECRETSERIAL`, Vendor: 0x1532, Product: 0x007d, Name: "Jane's DeathAdder", Interface: 0, Number: 1, UsagePage: 1, Usage: 2, FeatureLen: 91}}
	all := b.reads(razerAnswers)
	b.press("1", "", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if len(*all) != 1 || len((*all)[0].sent) != 10 {
		t.Fatalf("opened %d collections", len(*all))
	}
	for _, r := range (*all)[0].sent {
		if len(r) != 91 || r[8]&0x80 == 0 || r[7] == 0 && r[8] == 0x82 {
			t.Errorf("sent % x", r)
		}
	}
	wants(t, "report", b.report.String(), "\nRazer requests (", "OpenRazer lists it as DEATHADDER_V2_PRO_WIRELESS", "  firmware (00 81): v0.0\n")
}

func TestTheRazerReadsAreThoseOfTheDeviceTest(t *testing.T) {
	for product, want := range map[uint16][]string{0x0099: razerReads(), 0x0287: keyboardReadPackets()} {
		b := newBench(t)
		all := b.reads(razerAnswers)
		c := device.HIDCollection{Vendor: 0x1532, Product: product, Interface: 3, Number: -1, FeatureLen: 91}
		deviceread.Requests(io.Discard, deviceread.Device{Vendor: 0x1532, Product: product, Collections: []device.HIDCollection{c}}, b.sys.Access)
		wantSent(t, (*all)[0].sent, 91, want...)
	}
}

func TestDevicesThatDoNotAnswerTheirReads(t *testing.T) {
	b := newBench(t)
	kraken := nzxtCollection(0x3012, 512, []byte{0x10, 0x30, 0x74}, []byte{0x11, 0x31, 0x75})
	razer := device.HIDCollection{Vendor: 0x1532, Product: 0x007d, Name: "HID-compatible mouse", Interface: 0, Number: -1, FeatureLen: 91}
	receiver := device.HIDCollection{Vendor: 0x046d, Product: 0xc539, Name: "USB Receiver", Interface: 2, Number: 1, UsagePage: 0xff00, Usage: 1, InputLen: 7, OutputLen: 7}
	deck := deckCollections(3, 5)[0]
	other := device.HIDCollection{Vendor: 0x1b1c, Product: 0x1c1f, Name: "HID Device", Interface: -1, Number: -1, InputLen: 65, OutputLen: 65}
	b.cs = []device.HIDCollection{kraken, razer, receiver, deck, other}
	all := b.reads(nil)
	b.press("all", "", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if len(*all) != 3 {
		t.Errorf("opened %d collections, want those of the Kraken, the mouse and the Stream Deck", len(*all))
	}
	wants(t, "screen", b.out.String(),
		"1. Corsair HX1500i (1b1c:1c1f): read only\n", "The report now has the information from Windows about the Corsair HX1500i.\n",
		"The NZXT Kraken Elite V2 didn't answer. "+textNeedsStart+"\n",
		"The Razer DEATHADDER V2 PRO WIRELESS didn't answer. Make sure your device is turned on and Razer Synapse is closed.",
		"The Logitech receiver didn't answer. Make sure your device is turned on and Logitech G HUB is closed.",
		"The Stream Deck XL didn't answer.\n")
	wants(t, "report", b.report.String(), "\nHID++ requests, ", "no HID++ device answered\n", "the Razer device did not answer\n", "the Stream Deck did not answer\n",
		"didn't answer. "+textNeedsStart+"\n")
}

func TestAReceiverIsNamedAfterItsMouse(t *testing.T) {
	b := newBench(t)
	b.cs = []device.HIDCollection{{Path: "a", Vendor: 0x046d, Product: 0xc539, Name: "USB Receiver", Interface: 2, Number: 1, UsagePage: 0xff00, Usage: 1, InputLen: 7, OutputLen: 7}}
	b.reads(nil)
	b.sys.Access.OpenHIDPP = func(uint16, uint16) (hidpp.Transport, error) { return hidpp.NewFakeMouse().Transport(), nil }
	b.press("1", "", "y", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	const mouse = "G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO"
	wants(t, "screen", b.out.String(), "1. Logitech receiver (046d:c539): read only\n", "Reading the Logitech receiver.", "The report now has the information from the "+mouse+".\n")
	wants(t, "report", b.report.String(), "Device Logitech receiver (046d:c539), ", "\nWindows calls it: USB Receiver\n", "\nResults by step\n"+mouse+" (046d:c539): read only\n")
	if len(b.urls) != 1 || !strings.Contains(b.urls[0], "Device%20test%3A%20G703%20LIGHTSPEED") {
		t.Errorf("page %q", b.urls)
	}
}

func TestAPathInAnErrorStaysOutOfTheReport(t *testing.T) {
	path := `\\?\hid#vid_1532&pid_007d&mi_00#9&SECRETSERIAL&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`
	b := newBench(t)
	b.cs = []device.HIDCollection{
		nzxtCollection(0x3012, 512, []byte{0x10, 0x30, 0x74}, []byte{0x11, 0x31, 0x75}),
		{Vendor: 0x1532, Product: 0x007d, Name: "HID-compatible mouse", Interface: 0, Number: -1, FeatureLen: 91},
		{Vendor: 0x046d, Product: 0xc539, Name: "USB Receiver", Interface: 2, Number: 1, UsagePage: 0xff00, Usage: 1, InputLen: 7, OutputLen: 7},
		deckCollections(3, 5)[0],
	}
	b.reads(nil)
	err := fmt.Errorf("could not open %s: access denied", path)
	b.sys.Access.OpenHIDPP = func(uint16, uint16) (hidpp.Transport, error) { return nil, err }
	b.sys.Access.OpenFeature = func(device.HIDCollection) (deviceread.FeatureTransport, error) { return nil, err }
	b.sys.Access.OpenReports = func(device.HIDCollection) (deviceread.ReportTransport, error) { return nil, err }
	b.press("all", "", "s", "s", "s", "s", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if n := strings.Count(b.report.String(), "(device path left out)"); n != 4 {
		t.Errorf("%d errors in the report, want 4", n)
	}
	if strings.Contains(b.report.String()+b.out.String(), "SECRETSERIAL") {
		t.Error("a device path is in the report or on the screen")
	}
}

func TestNothingIsReadWithoutAReportOrAfterStopping(t *testing.T) {
	cs := []device.HIDCollection{nzxtCollection(0x3012, 512, []byte{0x10, 0x30, 0x74}, []byte{0x11, 0x31, 0x75})}
	b := newBench(t)
	b.cs = cs
	all := b.reads(nil)
	b.press("1").then(key2{do: func() { b.report.failAt = 1 }}).press("n", "")
	b.run()
	if len(*all) != 0 {
		t.Error("read without a report")
	}
	b = newBench(t)
	b.cs = append(cs, device.HIDCollection{Vendor: 0x046d, Product: 0xc539, Name: "Wireless receiver", Interface: -1, Number: -1})
	all = b.reads(nil)
	ctx, cancel := context.WithCancel(context.Background())
	open := b.sys.Access.OpenReports
	b.sys.Access.OpenReports = func(c device.HIDCollection) (deviceread.ReportTransport, error) { cancel(); return open(c) }
	b.sys.Access.OpenHIDPP = func(uint16, uint16) (hidpp.Transport, error) {
		t.Error("the second device is read after Ctrl+C")
		return nil, errors.New("no")
	}
	b.press("all", "")
	if code := Run(ctx, b.sys); code != 1 || len(*all) != 1 {
		t.Errorf("code %d, %d devices read", code, len(*all))
	}
}

func TestTheDryRunShowsTheReadsOfAKraken(t *testing.T) {
	var out bytes.Buffer
	if code := Run(context.Background(), DrySystem(AllDevices(), &out)); code != 0 {
		t.Errorf("code %d", code)
	}
	_, reads, _ := strings.Cut(out.String(), "Reading the NZXT Kraken Elite V2.")
	reads, _, _ = strings.Cut(reads, "The report now has")
	var got []string
	for line := range strings.SplitSeq(reads, "\n") {
		if strings.Contains(line, "packet: ") {
			got = append(got, strings.TrimSpace(line))
		}
	}
	want := []string{"packet: output report, 512 bytes: 10 01 + 510 x 00", "packet: output report, 512 bytes: 74 01 + 510 x 00", "packet: output report, 512 bytes: 30 01 + 510 x 00"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
