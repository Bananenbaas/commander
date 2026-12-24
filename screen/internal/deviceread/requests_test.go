// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

var t0 = time.Date(2026, 12, 1, 14, 3, 0, 0, time.UTC)

func fixedClock() time.Time { return t0 }

const (
	wasRead        = ": read\n"
	silentLogitech = ": silent, Logitech\n"
	silentRazer    = ": silent, Razer\n"
	silentKraken   = ": silent, Kraken\n"
	silentPlain    = ": silent\n"
)

var silences = map[Silence]string{
	NotSilent: wasRead, SilentLogitech: silentLogitech, SilentRazer: silentRazer, SilentKraken: silentKraken, SilentPlain: silentPlain,
}

func readAll(cs []device.HIDCollection, a Access) (outcome, report string) {
	var o, b strings.Builder
	for _, d := range Group(cs) {
		label := fmt.Sprintf("%s (%04x:%04x)", d.Name, d.Vendor, d.Product)
		fmt.Fprintf(&b, "\nDevice %s\n", label)
		res := Requests(&b, d, a)
		b.WriteString(strings.Join(append(res.Summary, ""), "\n"))
		o.WriteString(label + silences[res.Silence])
	}
	return o.String(), b.String()
}

func noHIDPP(t *testing.T) func(vendor, product uint16) (hidpp.Transport, error) {
	return func(v, p uint16) (hidpp.Transport, error) {
		t.Errorf("HID++ opened for %04x:%04x", v, p)
		return nil, errors.New("not here")
	}
}

const testPath = `\\?\hid#vid_1234&pid_5678&mi_01&col02#7&SERIAL4242&0&0001#{4d1e55b2-f16f-11cf-88cb-001111000030}`

func testCollections() []device.HIDCollection {
	return []device.HIDCollection{
		{Path: testPath, Vendor: 0x1234, Product: 0x5678, Release: 0x0102, Name: "Test device",
			Interface: 1, Number: 2, UsagePage: 0x0001, Usage: 0x0002, InputLen: 8},
		{Path: `\\?\hid#vid_046d&pid_c539&mi_02&col01#8&2a5b&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`,
			Vendor: 0x046d, Product: 0xc539, Name: "USB Receiver", Interface: 2, Number: 1, UsagePage: 0xff00, Usage: 1, InputLen: 7, OutputLen: 7},
		{Path: `\\?\hid#vid_046d&pid_c539&mi_02&col02#8&2a5b&0&0001#{4d1e55b2-f16f-11cf-88cb-001111000030}`,
			Vendor: 0x046d, Product: 0xc539, Name: "USB Receiver", Interface: 2, Number: 2, UsagePage: 0xff00, Usage: 2, InputLen: 20, OutputLen: 20},
	}
}

func checkNoSerial(t *testing.T, s string) {
	t.Helper()
	for _, bad := range []string{
		"SER1AL9876", "53 45 52 31 41 4c",
		"SERIAL4242", `\\?\`, "hid#", "4d1e55b2", "2a5b",
	} {
		if strings.Contains(strings.ToLower(s), strings.ToLower(bad)) {
			t.Errorf("%q appears", bad)
		}
	}
}

func names(ds []Device) []string {
	var out []string
	for _, d := range ds {
		out = append(out, fmt.Sprintf("%s (%04x:%04x)", d.Name, d.Vendor, d.Product))
	}
	return out
}

func TestGroup(t *testing.T) {
	devs := Group(append(testCollections(),
		device.HIDCollection{Vendor: 0x046d, Product: 0xc090, Name: "G703 LIGHTSPEED"},
		device.HIDCollection{Vendor: 0x1234, Product: 0x9999}))
	want := []string{" (1234:9999)", "G703 LIGHTSPEED (046d:c090)", "Logitech receiver (046d:c539)", "Test device (1234:5678)"}
	if got := names(devs); !slices.Equal(got, want) {
		t.Errorf("list = %q, want %q", got, want)
	}
	if n := len(devs[2].Collections); n != 2 {
		t.Errorf("the receiver has %d collections, want 2", n)
	}
}

func TestOneDeviceWithDifferentlyNamedCollections(t *testing.T) {
	devs := Group([]device.HIDCollection{
		{Vendor: 0x1e7d, Product: 0x0006, Name: "HID-apparaat"},
		{Vendor: 0x1e7d, Product: 0x0006, Name: "HID-muis"},
		{Vendor: 0x046d, Product: 0xc090, Name: "HID-muis"},
		{Vendor: 0x046d, Product: 0xc090, Name: "G703 LIGHTSPEED"},
		{Vendor: 0x1e7d, Product: 0x0006, Name: "HID-toetsenbordapparaat"},
	})
	want := []string{"G703 LIGHTSPEED (046d:c090)", "HID-apparaat (1e7d:0006)"}
	if got := names(devs); !slices.Equal(got, want) {
		t.Errorf("list = %q, want %q", got, want)
	}
	if n := len(devs[1].Collections); n != 3 {
		t.Errorf("1e7d:0006 has %d collections, want 3", n)
	}
}

func TestAReceiverIsRead(t *testing.T) {
	f, m := fakeG703(t, false)
	m.Canned[0x0003] = map[byte][]byte{0: []byte("SER1AL9876"), 1: []byte("SER1AL9876"), 2: []byte("SER1AL9876")}
	outcome, report := readAll(testCollections()[1:], Access{OpenHIDPP: func(v, p uint16) (hidpp.Transport, error) {
		if v != 0x046d || p != 0xc539 {
			t.Errorf("opened %04x:%04x", v, p)
		}
		return f, nil
	}, Clock: fixedClock})
	if !strings.HasSuffix(outcome, "(046d:c539)"+wasRead) {
		t.Errorf("outcome %q", outcome)
	}
	if !strings.Contains(report, "\nHID++ requests, with the raw answer and the time each took\n") ||
		!strings.Contains(report, "  name: G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO\n") {
		t.Errorf("report:\n%s", report)
	}
	for _, r := range sentRequests(f, m) {
		if r.feature == 0x0003 {
			t.Errorf("sent function %d of 0003", r.function)
		}
	}
	checkNoSerial(t, report)
}

func TestTheNameBehindAReceiver(t *testing.T) {
	for _, c := range []struct {
		paired []byte
		want   string
	}{
		{[]byte{1}, "G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO"},
		{[]byte{3}, "G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO"},
		{[]byte{1, 2}, ""},
		{nil, ""},
	} {
		f, _ := fakeG703(t, false)
		inner := f.Answer
		f.Answer = func(req []byte) [][]byte {
			at := req[1]
			if !slices.Contains(c.paired, at) {
				return nil
			}
			req = slices.Clone(req)
			req[1] = hidpp.MouseIndex
			out := inner(req)
			for _, r := range out {
				r[1] = at
			}
			return out
		}
		res := Requests(io.Discard, Group(testCollections())[0], Access{
			OpenHIDPP: func(uint16, uint16) (hidpp.Transport, error) { return f, nil }, Clock: fixedClock, Wait: time.Millisecond,
		})
		if res.Name != c.want || (res.Silence == NotSilent) != (len(c.paired) > 0) {
			t.Errorf("paired % x: %q, silence %d", c.paired, res.Name, res.Silence)
		}
	}
}

func TestOnlyAReceiverOfLogitechIsRenamed(t *testing.T) {
	devs := Group([]device.HIDCollection{
		{Vendor: 0x046d, Product: 0xc52b, Name: "USB Receiver"},
		{Vendor: 0x046d, Product: 0xc539, Name: "HID Device"},
		{Vendor: 0x1234, Product: 0x0001, Name: "USB Receiver"},
	})
	want := []string{"Logitech receiver (046d:c52b)", "Logitech receiver (046d:c539)", "USB Receiver (1234:0001)"}
	if got := names(devs); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestAnUnknownDeviceGetsNothing(t *testing.T) {
	outcome, report := readAll(testCollections()[:1], Access{OpenHIDPP: noHIDPP(t),
		OpenFeature: func(device.HIDCollection) (FeatureTransport, error) {
			t.Error("opened for feature reports")
			return nil, errors.New("not here")
		},
		OpenReports: func(device.HIDCollection) (ReportTransport, error) {
			t.Error("opened for output reports")
			return nil, errors.New("not here")
		},
	})
	if outcome != "Test device (1234:5678)"+wasRead || report != "\nDevice Test device (1234:5678)\n" {
		t.Errorf("outcome %q, report %q", outcome, report)
	}
}

func TestASilentReceiverGetsOnlyPings(t *testing.T) {
	silent := &hidpp.Fake{}
	outcome, report := readAll(testCollections(), Access{
		OpenHIDPP: func(uint16, uint16) (hidpp.Transport, error) { return silent, nil }, Clock: fixedClock, Wait: time.Millisecond,
	})
	if !strings.Contains(outcome, "(046d:c539)"+silentLogitech) || !strings.Contains(report, "\nno HID++ device answered\n") {
		t.Errorf("outcome %q, report:\n%s", outcome, report)
	}
	for _, w := range silent.Written() {
		if w[2] != 0 || w[3]>>4 != 1 {
			t.Errorf("sent % x", w)
		}
	}
	if n := len(silent.Written()); n != 7 {
		t.Errorf("%d pings, want 7", n)
	}
}

func TestAReceiverThatCannotBeOpened(t *testing.T) {
	for err, want := range map[error]string{
		errors.New("access denied"):                 silentLogitech,
		fmt.Errorf("busy: %w", device.ErrNoReports): wasRead,
	} {
		outcome, _ := readAll(testCollections()[1:], Access{OpenHIDPP: func(uint16, uint16) (hidpp.Transport, error) { return nil, err }})
		if !strings.HasSuffix(outcome, "(046d:c539)"+want) {
			t.Errorf("%v: %q", err, outcome)
		}
	}
}
