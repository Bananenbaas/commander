// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/answer"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

func featureDevice() Device {
	send := func(b ...byte) Packet { return Packet{Kind: device.FeatureReport, Bytes: b} }
	zone := func(name string, n byte) Zone {
		show := func(color string, r, g, b byte) Show {
			return Show{Color: color, Packets: []Packet{send(0xcc, 0x20+n, r, g, b), send(0xcc, 0x28, 1<<n)}}
		}
		return Zone{Name: name, Shows: []Show{show(Red, 255, 0, 0), show(Green, 0, 255, 0), show(Blue, 0, 0, 255), show(Off, 0, 0, 0)}}
	}
	return Device{
		Name: "Test Board", Vendor: 0x1234, Product: 0x0001,
		Match:    func(c device.HIDCollection) bool { return c.Usage == 0xcc },
		Programs: []Program{{Name: "Board Studio", Exact: []string{"boardstudio"}}},
		Reads: []Read{{
			Name:    "information",
			Ask:     send(0xcc, 0x60),
			Answer:  Packet{Kind: device.FeatureReport, Bytes: []byte{0xcc}},
			Mask:    []Span{{From: 8, To: 12}},
			Zero:    true,
			Known:   answer.Spans(Span{From: 0, To: 8}),
			Needed:  true,
			Check:   func(a []byte) error { return startsWith(a, 0x00, 0x01) },
			Facts:   func(a []byte) []string { return []string{"Version " + string('0'+rune(a[2]))} },
			Example: []byte{0x00, 0x01, 0x07, 0, 0, 0, 0, 0, 0xde, 0xad, 0xbe, 0xef},
		}},
		Start:   []Packet{{Kind: device.FeatureReport, Bytes: []byte{0xcc, 0x32}, Wait: 50 * time.Millisecond}},
		Zones:   []Zone{zone("Header 1", 1), zone("Header 2", 2), zone("Header 3", 3)},
		WayBack: "To get your old lighting back, start Board Studio.",
		Never:   []Forbidden{{Kind: device.FeatureReport, Prefix: []byte{0xcc, 0x5e}, Why: "saves"}},
		Example: collection(0x1234, 0x0001, device.FeatureReport, 64, 0xcc),
	}
}

func outputDevice(product uint16, id byte, length int) Device {
	send := func(b ...byte) Packet {
		return Packet{Kind: device.OutputReport, Bytes: append([]byte{id}, b...)}
	}
	show := func(color string, r, g, b byte) Show {
		return Show{Color: color, Packets: []Packet{send(0x30, r, b, g), send(0x10, 0x01)}}
	}
	return Device{
		Name: "Test Hub", Vendor: 0x1234, Product: product,
		Reads: []Read{{
			Name:    "channels",
			Ask:     send(0x20, 0x03),
			Answer:  Packet{Kind: device.InputReport, Bytes: []byte{0x21, 0x03}},
			Mask:    []Span{{From: 2, To: 10}},
			Known:   answer.Spans(Span{From: 10, To: 11}),
			Example: []byte{0x21, 0x03, 'S', 'E', 'R', 'I', 'A', 'L', '4', '2', 0x02},
		}},
		Zones:   []Zone{{Name: "Channel 1", Shows: []Show{show(Red, 255, 0, 0), show(Green, 0, 255, 0), show(Blue, 0, 0, 255), show(Off, 0, 0, 0)}}},
		Restore: []Packet{send(0x11)},
		WayBack: "To get your old lighting back, start Hub Studio.",
		Never: []Forbidden{
			{Kind: device.OutputReport, Prefix: []byte{id, 0x10, 0x30}, Why: "settings"},
			{Kind: device.OutputReport, Prefix: []byte{id, 0x20, 0x04}, Why: "fan speed"},
		},
		Example: collection(0x1234, product, device.OutputReport, length, id),
	}
}

func collection(vendor, product uint16, kind device.ReportKind, length int, ids ...byte) device.HIDCollection {
	c := device.HIDCollection{
		Path: `\\?\hid#vid_1234&pid_0001#7&SECRETSERIAL&0&0000#{guid}`, Vendor: vendor, Product: product, Release: 0x0100,
		Interface: -1, Number: -1, UsagePage: 0xff89, Usage: 0xcc,
	}
	for _, id := range ids {
		c.Caps = append(c.Caps, device.HIDCap{Kind: kind, ReportID: id})
	}
	switch kind {
	case device.FeatureReport:
		c.FeatureLen = length
	case device.OutputReport:
		c.OutputLen, c.InputLen = length, length
		c.Caps = append(c.Caps, device.HIDCap{Kind: device.InputReport, ReportID: 0x21})
	}
	return c
}

func startsWith(a []byte, want ...byte) error {
	if !bytes.HasPrefix(a, want) {
		return errors.New("another device")
	}
	return nil
}

func meaning(b []byte) string {
	return string(bytes.TrimRight(b, "\x00"))
}

func neverPacket(f Forbidden) Packet {
	return Packet{Kind: f.Kind, Bytes: append(make([]byte, f.At), f.Prefix...)}
}

func testDevices() []Device {
	return []Device{featureDevice(), outputDevice(2, 0xe0, 353), outputDevice(3, 0x22, 512)}
}

func allDevices() []Device {
	return append(testDevices(), AllDevices()...)
}

type opened struct {
	g    *gate
	f    *Fake
	seen []exchange
	wait time.Duration
}

func openGate(t *testing.T, d Device, guard func() error) *opened {
	t.Helper()
	g, err := newGate(d, d.Example)
	if err != nil {
		t.Fatal(err)
	}
	o := &opened{g: g, f: NewFake(d, d.Example)}
	if guard == nil {
		guard = func() error { return nil }
	}
	err = g.open(func(device.HIDCollection, Use) (Handle, error) { return o.f, nil }, hooks{
		guard: guard,
		note:  func(e exchange) { o.seen = append(o.seen, e) },
		sleep: func(d time.Duration) { o.wait += d },
		now:   time.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestPacketsAreFilledToTheListedLength(t *testing.T) {
	for _, d := range allDevices() {
		o := openGate(t, d, nil)
		for _, p := range d.packets() {
			want := o.g.length(p.Kind)
			if err := o.g.send(p); err != nil {
				t.Fatalf("%d bytes: % x: %v", want, p.Bytes, err)
			}
			got := o.f.Sent[len(o.f.Sent)-1]
			if len(got) != want || !bytes.Equal(got[:len(p.Bytes)], p.Bytes) || !zero(got[len(p.Bytes):]) {
				t.Errorf("% x went out as %d bytes: % x", p.Bytes, len(got), got)
			}
		}
		if d.Name == "Test Board" && o.wait != 50*time.Millisecond {
			t.Errorf("waited %v", o.wait)
		}
	}
}

func TestTheFakeRefusesAnyOtherLength(t *testing.T) {
	for _, d := range allDevices() {
		f := NewFake(d, d.Example)
		send, length, id := f.SetFeature, d.Example.FeatureLen, d.Example.Caps[0].ReportID
		if d.Example.OutputLen > 0 {
			send, length = f.Write, d.Example.OutputLen
		}
		for _, n := range []int{length - 1, length + 1} {
			if b := append([]byte{id}, make([]byte, n-1)...); send(b) == nil {
				t.Errorf("%d bytes passed where %d is listed", n, length)
			}
		}
		unlisted := make([]byte, length)
		unlisted[0] = 0xee
		if send(unlisted) == nil {
			t.Error("a report id that isn't listed passed")
		}
		if len(f.Sent) != 0 {
			t.Errorf("%d reports counted as sent", len(f.Sent))
		}
	}
}

func TestOnlyTheListPasses(t *testing.T) {
	for _, d := range allDevices() {
		o := openGate(t, d, nil)
		onList := map[string]bool{}
		for _, p := range d.packets() {
			onList[meaning(p.Bytes)] = true
		}
		kind := d.Example.Caps[0].Kind
		for _, id := range d.Example.ReportIDs(kind) {
			for n := range 1 << 16 {
				b := []byte{id, byte(n >> 8), byte(n)}
				want := onList[meaning(b)]
				err := o.g.send(Packet{Kind: kind, Bytes: b})
				if (err == nil) != want {
					t.Errorf("% x: %v, want allowed %v", b, err, want)
				}
				if err != nil && !errors.Is(err, ErrRefused) {
					t.Fatalf("% x: %v", b, err)
				}
			}
		}
		for _, f := range d.Never {
			if err := o.g.send(neverPacket(f)); !errors.Is(err, ErrRefused) {
				t.Errorf("% x (%s): %v", f.Prefix, f.Why, err)
			}
		}
		for _, p := range d.packets() {
			for i := range p.Bytes {
				b := bytes.Clone(p.Bytes)
				b[i] ^= 0x55
				if onList[meaning(b)] {
					continue
				}
				if err := o.g.send(Packet{Kind: p.Kind, Bytes: b}); !errors.Is(err, ErrRefused) {
					t.Errorf("% x: %v", b, err)
				}
			}
			tail := append(bytes.Clone(p.Bytes), make([]byte, 20)...)
			tail[len(tail)-1] = 1
			if err := o.g.send(Packet{Kind: p.Kind, Bytes: tail}); !errors.Is(err, ErrRefused) {
				t.Errorf("% x: %v", tail, err)
			}
			other := device.FeatureReport
			if p.Kind == device.FeatureReport {
				other = device.OutputReport
			}
			if err := o.g.send(Packet{Kind: other, Bytes: p.Bytes}); !errors.Is(err, ErrRefused) {
				t.Errorf("% x as %s report: %v", p.Bytes, other, err)
			}
		}
		if err := o.g.send(Packet{Kind: kind, Bytes: make([]byte, 600)}); !errors.Is(err, ErrRefused) {
			t.Errorf("600 bytes: %v", err)
		}
	}
}

func TestAForbiddenPacketOnTheListIsFound(t *testing.T) {
	for _, d := range allDevices() {
		z := slices.IndexFunc(d.Zones, func(z Zone) bool { return len(z.Shows[0].Packets) > 0 })
		d.Zones[z].Shows[0].Packets[0] = neverPacket(d.Never[0])
		if _, err := newGate(d, d.Example); err == nil || !strings.Contains(err.Error(), d.Never[0].Why) {
			t.Errorf("%s: %v", d.Name, err)
		}
	}
}

func TestReportsWindowsDoesNotList(t *testing.T) {
	d := featureDevice()
	for name, change := range map[string]func(*device.HIDCollection){
		"other id":      func(c *device.HIDCollection) { c.Caps[0].ReportID = 0x5a },
		"other kind":    func(c *device.HIDCollection) { c.Caps[0].Kind = device.OutputReport },
		"shorter":       func(c *device.HIDCollection) { c.FeatureLen = 4 },
		"short answers": func(c *device.HIDCollection) { c.FeatureLen = 11 },
		"nothing":       func(c *device.HIDCollection) { c.FeatureLen, c.Caps = 0, nil },
	} {
		c := collection(0x1234, 1, device.FeatureReport, 64, 0xcc)
		change(&c)
		if _, err := newGate(d, c); !errors.Is(err, ErrNotListed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	longer := collection(0x1234, 1, device.FeatureReport, 65, 0xcc)
	if _, err := newGate(d, longer); err != nil {
		t.Errorf("longer reports: %v", err)
	}
	hub := outputDevice(2, 0xe0, 353)
	hub.Example.Caps = hub.Example.Caps[:1]
	if _, err := newGate(hub, hub.Example); !errors.Is(err, ErrNotListed) {
		t.Errorf("an answer that isn't listed: %v", err)
	}
}

func TestTheGuardIsAskedBeforeEveryWrite(t *testing.T) {
	d := featureDevice()
	blocked := errors.New("blocked")
	asked := 0
	var block bool
	o := openGate(t, d, func() error {
		asked++
		if block {
			return blocked
		}
		return nil
	})
	before := asked
	for i, p := range d.packets() {
		if err := o.g.send(p); err != nil {
			t.Fatal(err)
		}
		if asked != before+i+1 {
			t.Fatalf("asked %d times for %d packets", asked-before, i+1)
		}
	}
	sent := len(o.f.Sent)
	block = true
	for _, p := range d.packets() {
		if err := o.g.send(p); !errors.Is(err, blocked) {
			t.Errorf("% x: %v", p.Bytes, err)
		}
	}
	if _, err := o.g.read(d.Reads[0]); !errors.Is(err, blocked) {
		t.Errorf("read: %v", err)
	}
	if len(o.f.Sent) != sent || o.f.Reads != 0 {
		t.Errorf("%d reports sent and %d read while blocked", len(o.f.Sent)-sent, o.f.Reads)
	}
	g, err := newGate(d, d.Example)
	if err != nil {
		t.Fatal(err)
	}
	opens := 0
	err = g.open(func(device.HIDCollection, Use) (Handle, error) { opens++; return o.f, nil }, hooks{guard: func() error { return blocked }})
	if !errors.Is(err, blocked) || opens != 0 {
		t.Errorf("open: %v, opened %d times", err, opens)
	}
}

func TestNothingIsSentBeforeOpenOrAfterClose(t *testing.T) {
	d := featureDevice()
	g, err := newGate(d, d.Example)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.send(d.Start[0]); !errors.Is(err, errClosed) {
		t.Errorf("before open: %v", err)
	}
	o := openGate(t, d, nil)
	o.g.close()
	if err := o.g.send(d.Start[0]); !errors.Is(err, errClosed) || !o.f.Closed {
		t.Errorf("after close: %v, closed %v", err, o.f.Closed)
	}
	if _, err := o.g.read(d.Reads[0]); !errors.Is(err, errClosed) {
		t.Errorf("read after close: %v", err)
	}
}

func TestOpenOnlyWhatIsUsed(t *testing.T) {
	for i, want := range []Use{{Feature: true}, {Output: true}, {Output: true}} {
		d := testDevices()[i]
		g, err := newGate(d, d.Example)
		if err != nil {
			t.Fatal(err)
		}
		if g.use != want {
			t.Errorf("%s: %+v, want %+v", d.Name, g.use, want)
		}
	}
}

func TestReadsHideSerialNumbers(t *testing.T) {
	d := featureDevice()
	o := openGate(t, d, nil)
	read, err := o.g.read(d.Reads[0])
	if err != nil {
		t.Fatal(err)
	}
	a := read.Bytes()
	if len(a) != 64 || a[2] != 7 || !zero(a[8:12]) {
		t.Errorf("answer % x", a)
	}
	if got := o.seen[0].hex(); got != "cc 60 + 62 x 00" {
		t.Errorf("sent shown as %q", got)
	}
	if got := o.seen[1].hex(); got != "00 01 07 00 00 00 00 00 xx xx xx xx + 52 x 00" {
		t.Errorf("answer shown as %q", got)
	}

	hub := outputDevice(3, 0x22, 512)
	o = openGate(t, hub, nil)
	o.f.Queue = [][]byte{{0x75, 'S', 'E', 'R', 'I', 'A', 'L'}}
	if _, err := o.g.read(hub.Reads[0]); err != nil {
		t.Fatal(err)
	}
	last := o.seen[len(o.seen)-1]
	if got := last.hex(); got != "21 03 xx xx xx xx xx xx xx xx 02 + 501 x 00" || last.others != 1 {
		t.Errorf("answer shown as %q, %d others", got, last.others)
	}
}

func TestAnEmptyReportIsShown(t *testing.T) {
	if got := (exchange{sent: make([]byte, 65)}).hex(); got != "65 x 00" {
		t.Errorf("%q", got)
	}
}

func TestAReadWithoutAnAnswer(t *testing.T) {
	hub := outputDevice(3, 0x22, 512)
	hub.Reads[0].Example = nil
	o := openGate(t, hub, nil)
	var de *DeviceError
	if _, err := o.g.read(hub.Reads[0]); !errors.As(err, &de) || !errors.Is(err, device.ErrTimeout) {
		t.Errorf("%v", err)
	}
	o.f.Queue = make([][]byte, 5000)
	for i := range o.f.Queue {
		o.f.Queue[i] = []byte{0x75}
	}
	if _, err := o.g.read(hub.Reads[0]); !errors.Is(err, device.ErrTimeout) {
		t.Errorf("a stream of other reports: %v", err)
	}

	d := featureDevice()
	o = openGate(t, d, nil)
	gone := errors.New("gone")
	o.f.OnSend = func([]byte) error { return gone }
	if err := o.g.send(d.Start[0]); !errors.As(err, &de) || !errors.Is(err, gone) {
		t.Errorf("%v", err)
	}
	if last := o.seen[len(o.seen)-1]; !errors.Is(last.err, gone) {
		t.Errorf("noted %+v", last)
	}
}

func TestOnlyListedReportsAreAskedFor(t *testing.T) {
	d := featureDevice()
	o := openGate(t, d, nil)
	serial := Read{Name: "serial number", Answer: Packet{Kind: device.FeatureReport, Bytes: []byte{0x06}}}
	if _, err := o.g.read(serial); !errors.Is(err, ErrRefused) || o.f.Reads != 0 {
		t.Errorf("%v, %d reads", err, o.f.Reads)
	}
}
