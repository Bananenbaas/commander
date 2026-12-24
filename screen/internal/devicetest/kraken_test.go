// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// designKraken is the list of requests in docs/design/device-test.md
// (Stream Deck and Kraken reads), in the order they are sent.
var designKraken = []krakenCmd{{0x10, 0x01}, {0x74, 0x01}, {0x30, 0x01}}

// krakenRequest is the 64 bytes of a request, written out here rather
// than built by the code under test.
func krakenRequest(first, second byte) []byte {
	b := make([]byte, 64)
	b[0], b[1] = first, second
	return b
}

func TestKrakenAllowlistIsTheDesignList(t *testing.T) {
	if !slices.Equal(krakenAllowlist, designKraken) {
		t.Errorf("allowlist %v, the design %v", krakenAllowlist, designKraken)
	}
	for i, cmd := range designKraken {
		if got := krakenReport(krakenAllowlist[i], 64); !bytes.Equal(got, krakenRequest(cmd[0], cmd[1])) {
			t.Errorf("request %v = % x", cmd, got)
		}
		if _, never := krakenNever[cmd[0]]; never {
			t.Errorf("request %v has a report id that is never sent", cmd)
		}
	}
	for _, never := range []byte{0x70, 0x72, 0x20} {
		if _, ok := krakenNever[never]; !ok {
			t.Errorf("report id %02x is not in the never list", never)
		}
	}
}

// fakeKraken is a Kraken's collection: it records every output report
// written and every step, and queues the input reports answer gives for a
// request. Flush drops what is queued.
type fakeKraken struct {
	t      *testing.T
	log    []string
	writes [][]byte
	queue  [][]byte
	answer func(req []byte) [][]byte
	length int
	closed bool
}

func (f *fakeKraken) Flush() error {
	f.log = append(f.log, "flush")
	f.queue = nil
	return nil
}

// Write is where the safety of the Kraken part is checked, in every test
// that uses the fake: nothing but the three requests of the design may
// arrive, each 64 bytes, zeros after its two bytes.
func (f *fakeKraken) Write(report []byte) error {
	f.log = append(f.log, "write")
	f.writes = append(f.writes, bytes.Clone(report))
	ok := false
	for _, cmd := range designKraken {
		want := krakenRequest(cmd[0], cmd[1])
		want = append(want, make([]byte, max(f.length-64, 0))...)
		ok = ok || bytes.Equal(report, want)
	}
	if !ok && f.t != nil {
		f.t.Errorf("sent % x: not a request of the design's list", report)
	}
	if f.answer != nil {
		f.queue = append(f.queue, f.answer(bytes.Clone(report))...)
	}
	return nil
}

func (f *fakeKraken) Read(time.Duration) ([]byte, error) {
	f.log = append(f.log, "read")
	if len(f.queue) == 0 {
		return nil, device.ErrTimeout
	}
	r := f.queue[0]
	f.queue = f.queue[1:]
	return r, nil
}

func (f *fakeKraken) Close() error { f.closed = true; return nil }

// krakenInput is an input report of 64 bytes in which every byte the
// summary does not use is ab: none of those may reach the report.
func krakenInput(set map[int]byte) []byte {
	b := bytes.Repeat([]byte{0xab}, 64)
	for i, v := range set {
		b[i] = v
	}
	return b
}

var (
	krakenFirmwareAnswer = krakenInput(map[int]byte{0: 0x11, 1: 0x01, 3: 0x00, 4: 0x00, 5: 0x00, 17: 2, 18: 1, 19: 0})
	// 31.2 degrees, pump 2100 rpm (0834) at 60 %, fan 900 rpm (0384) at 40 %.
	krakenStatusAnswer = krakenInput(map[int]byte{0: 0x75, 1: 0x01, 15: 31, 16: 2, 17: 0x34, 18: 0x08, 19: 60, 23: 0x84, 24: 0x03, 25: 40})
	krakenScreenAnswer = krakenInput(map[int]byte{0: 0x31, 1: 0x01, 24: 80, 26: 1})
)

// krakenAnswers answers each request with its canned answer.
func krakenAnswers(req []byte) [][]byte {
	switch (krakenCmd{req[0], req[1]}) {
	case krakenFirmware:
		return [][]byte{krakenFirmwareAnswer}
	case krakenStatus:
		return [][]byte{krakenStatusAnswer}
	case krakenScreen:
		return [][]byte{krakenScreenAnswer}
	}
	return nil
}

const krakenPath = `\\?\hid#vid_1e71&pid_3012&mi_01#8&KRAKENSERIAL66&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`

// krakenIDs is the report ids of the reads and of everything that must
// never be sent: Windows lists them all, so only the list holds a request
// back.
var (
	krakenOutIDs = []byte{0x10, 0x20, 0x22, 0x26, 0x28, 0x2a, 0x30, 0x36, 0x38, 0x70, 0x72, 0x74}
	krakenInIDs  = []byte{0x11, 0x21, 0x23, 0x27, 0x29, 0x2b, 0x31, 0x37, 0x39, 0x71, 0x73, 0x75}
)

// krakenCollections is a Kraken with one collection of 64-byte reports
// that lists these output and input report ids, and feature reports with
// the ids of the output reports, as the Elite 2023 has them.
func krakenCollections(product uint16, out, in []byte) []device.HIDCollection {
	c := device.HIDCollection{
		Path: krakenPath, Vendor: nzxtVendor, Product: product, Release: 0x0200, Name: "NZXT Kraken",
		Interface: 1, Number: -1, UsagePage: 0xff00, Usage: 0x0001, InputLen: 64, OutputLen: 64, FeatureLen: 64,
	}
	add := func(kind device.ReportKind, ids []byte) {
		for _, id := range ids {
			c.Caps = append(c.Caps, device.HIDCap{Kind: kind, ReportID: id, UsagePage: 0xff00, UsageMin: 1, UsageMax: 1, BitSize: 8, Count: 63})
		}
	}
	add(device.InputReport, in)
	add(device.OutputReport, out)
	add(device.FeatureReport, out)
	return []device.HIDCollection{c}
}

// krakenSystem is a computer with these collections; a collection opened
// for output and input reports is f. Opening anything for feature reports
// or HID++ fails the test.
func krakenSystem(t *testing.T, cs []device.HIDCollection, f *fakeKraken, opened *[]device.HIDCollection) System {
	var pages []string
	sys := testSystem(t, func(v, p uint16) (hidpp.Transport, error) {
		t.Errorf("HID++ opened for %04x:%04x", v, p)
		return nil, errors.New("not here")
	}, &pages)
	sys.List = func() ([]device.HIDCollection, error) { return cs, nil }
	sys.OpenFeature = func(c device.HIDCollection) (FeatureTransport, error) {
		t.Errorf("a collection of %04x:%04x opened for feature reports", c.Vendor, c.Product)
		return nil, errors.New("not here")
	}
	sys.OpenReports = func(c device.HIDCollection) (ReportTransport, error) {
		*opened = append(*opened, c)
		return f, nil
	}
	return sys
}

// runKraken runs the whole test on the first device of cs and returns the
// output, the saved report and the collections opened.
func runKraken(t *testing.T, cs []device.HIDCollection, f *fakeKraken) (out, report string, opened []device.HIDCollection) {
	t.Helper()
	f.t = t
	sys := krakenSystem(t, cs, f, &opened)
	var o bytes.Buffer
	if code := Run(strings.NewReader("1\nn\n\n"), &o, sys); code != 0 {
		t.Errorf("exit code %d", code)
	}
	saved, err := os.ReadFile(filepath.Join(sys.Dir, reportName(sys.Now)))
	if err != nil {
		t.Fatal(err)
	}
	return o.String(), string(saved), opened
}

// checkKrakenWrites checks the output reports written against bytes
// written out here: these requests, in this order.
func checkKrakenWrites(t *testing.T, f *fakeKraken, want ...[]byte) {
	t.Helper()
	if !slices.EqualFunc(f.writes, want, bytes.Equal) {
		t.Errorf("sent % x, want % x", f.writes, want)
	}
}

// checkKrakenPrivate checks that nothing of a device path and none of the
// bytes the summary does not use (ab in the canned answers) is in s.
func checkKrakenPrivate(t *testing.T, s string) {
	t.Helper()
	checkNoSerial(t, s)
	for _, bad := range []string{"krakenserial66", " ab ", " ab\n", "abab"} {
		if strings.Contains(strings.ToLower(s), bad) {
			t.Errorf("%q appears", bad)
		}
	}
}

const (
	krakenFirmwareLine = "output report 10 01 answer 11 01 .. 00 00 00 .. .. .. .. .. .. .. .. .. .. .. 02 01 00" +
		" .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. (0.0 ms)\n"
	krakenStatusLine = "output report 74 01 answer 75 01 .. .. .. .. .. .. .. .. .. .. .. .. .. 1f 02 34 08 3c .. .. .. 84 03 28" +
		" .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. (0.0 ms)\n"
	krakenScreenLine = "output report 30 01 answer 31 01 .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. 50 .. 01" +
		" .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. .. (0.0 ms)\n"
)

func TestKrakenFullRun(t *testing.T) {
	for product, name := range krakenProducts {
		t.Run(name, func(t *testing.T) {
			f := &fakeKraken{answer: krakenAnswers}
			// Reports that were queued before the first request are dropped.
			f.queue = [][]byte{krakenStatusAnswer, krakenStatusAnswer}
			out, text, opened := runKraken(t, krakenCollections(product, krakenOutIDs, krakenInIDs), f)
			if len(opened) != 1 || opened[0].OutputLen != 64 || opened[0].InputLen != 64 {
				t.Fatalf("opened %+v, want the collection with the 64-byte reports", opened)
			}
			checkKrakenWrites(t, f, krakenRequest(0x10, 0x01), krakenRequest(0x74, 0x01), krakenRequest(0x30, 0x01))
			if want := []string{"flush", "write", "read", "flush", "write", "read", "flush", "write", "read"}; !slices.Equal(f.log, want) {
				t.Errorf("steps %q, want %q", f.log, want)
			}
			if !f.closed {
				t.Error("the collection was not closed")
			}
			for _, want := range []string{
				"Reading device 1 of 1: the NZXT Kraken. Do not unplug it.\n",
				fmt.Sprintf("NZXT Kraken (1e71:%04x): read.\n", product),
				"\nKraken requests (the protocol as the Linux nzxt-kraken3 driver and liquidctl's protocol notes describe it), with the answer and the time each took\n" +
					"Of each answer only the bytes the summary uses are shown; every other byte is written as .. so that no serial number can end up in this report.\n",
				krakenFirmwareLine,
				krakenStatusLine,
				krakenScreenLine,
				"  firmware (10 01): bytes 17-19 read as 2.1.0, bytes 3-5 read as 0.0.0\n",
				"  status (74 01): liquid 31.2 °C, pump 2100 rpm at 60 %, fan 900 rpm at 40 %\n",
				"  screen (30 01): brightness 80 %, orientation 90 degrees\n",
				"  serial number: not read\n",
			} {
				if !strings.Contains(out+text, want) {
					t.Errorf("report lacks %q", want)
				}
			}
			if strings.Contains(out+text, "did not answer") {
				t.Error("said the Kraken did not answer")
			}
			checkKrakenPrivate(t, out)
			checkKrakenPrivate(t, text)
			if t.Failed() {
				t.Log(text)
			}
		})
	}
}

// TestKrakenOtherReportsInBetween: reports that are not the answer are
// passed over, shown by their first two bytes only, and after 12 input
// reports the request counts as not answered.
func TestKrakenOtherReportsInBetween(t *testing.T) {
	lighting := krakenInput(map[int]byte{0: 0x21, 1: 0x03})
	f := &fakeKraken{answer: func(req []byte) [][]byte {
		switch (krakenCmd{req[0], req[1]}) {
		case krakenFirmware: // a status report first, then the answer
			return [][]byte{krakenStatusAnswer, lighting, krakenFirmwareAnswer}
		case krakenStatus: // the answer is the thirteenth report
			return append(slices.Repeat([][]byte{krakenFirmwareAnswer}, 12), krakenStatusAnswer)
		}
		return [][]byte{{0x31}} // a report of one byte
	}}
	out, text, _ := runKraken(t, krakenCollections(0x3012, krakenOutIDs, krakenInIDs), f)
	checkKrakenWrites(t, f, krakenRequest(0x10, 0x01), krakenRequest(0x74, 0x01), krakenRequest(0x30, 0x01))
	reads := 0
	for _, step := range f.log {
		if step == "read" {
			reads++
		}
	}
	if want := 3 + 12 + 2; reads != want {
		t.Errorf("%d input reports read, want %d", reads, want)
	}
	for _, want := range []string{
		"output report 10 01: passed over an input report that starts 75 01\n",
		"output report 10 01: passed over an input report that starts 21 03\n",
		krakenFirmwareLine,
		"output report 74 01: passed over an input report that starts 11 01\n",
		"output report 74 01 no answer (0.0 ms)\n",
		"output report 30 01: passed over an input report that starts 31\n",
		"output report 30 01 no answer (0.0 ms)\n",
		"  firmware (10 01): bytes 17-19 read as 2.1.0, bytes 3-5 read as 0.0.0\n",
		"  status (74 01): no answer\n",
		"  screen (30 01): no answer\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if !strings.Contains(out, ": read.\n") {
		t.Errorf("output:\n%s", out)
	}
	checkKrakenPrivate(t, text)
	if t.Failed() {
		t.Log(text)
	}
}

func TestKrakenNoAnswer(t *testing.T) {
	f := &fakeKraken{}
	out, text, _ := runKraken(t, krakenCollections(0x3012, krakenOutIDs, krakenInIDs), f)
	// Each request once: no second try, and no start message.
	checkKrakenWrites(t, f, krakenRequest(0x10, 0x01), krakenRequest(0x74, 0x01), krakenRequest(0x30, 0x01))
	const sentence = "The Kraken did not answer the reads. It may need a start message first, which this test does not send because it changes a setting."
	if !strings.Contains(out, "NZXT Kraken (1e71:3012): "+sentence+"\n") {
		t.Errorf("output lacks the no-answer text:\n%s", out)
	}
	for _, want := range []string{
		"output report 10 01 no answer (0.0 ms)\n",
		"  firmware (10 01): no answer\n",
		"  status (74 01): no answer\n",
		"  screen (30 01): no answer\n",
		"  serial number: not read\n",
		"\n" + sentence + "\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q", want)
		}
	}
}

func TestKrakenIDsNotListedAreNotSent(t *testing.T) {
	for _, c := range []struct {
		name    string
		out, in []byte
	}{
		{"no screen reports", []byte{0x10, 0x70, 0x72, 0x74}, []byte{0x11, 0x71, 0x73, 0x75}},
		{"the screen's output report without its answer", []byte{0x10, 0x30, 0x74}, []byte{0x11, 0x75}},
		{"the screen's answer without its output report", []byte{0x10, 0x74}, []byte{0x11, 0x31, 0x75}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeKraken{answer: krakenAnswers}
			_, text, _ := runKraken(t, krakenCollections(0x3012, c.out, c.in), f)
			checkKrakenWrites(t, f, krakenRequest(0x10, 0x01), krakenRequest(0x74, 0x01))
			for _, want := range []string{
				"output report 30 01 not offered by the device, not sent\n",
				"  status (74 01): liquid 31.2 °C, pump 2100 rpm at 60 %, fan 900 rpm at 40 %\n",
				"  screen (30 01): not offered by the device, not sent\n",
			} {
				if !strings.Contains(text, want) {
					t.Errorf("report lacks %q", want)
				}
			}
		})
	}
}

func TestKrakenNothingToSend(t *testing.T) {
	for _, c := range []struct {
		name string
		cs   []device.HIDCollection
	}{
		{"none of the requests listed", krakenCollections(0x3012, []byte{0x70, 0x72, 0x20}, []byte{0x71, 0x73, 0x21})},
		{"shorter output reports", func() []device.HIDCollection {
			cs := krakenCollections(0x3012, krakenOutIDs, krakenInIDs)
			cs[0].OutputLen = 63
			return cs
		}()},
		{"shorter input reports", func() []device.HIDCollection {
			cs := krakenCollections(0x3012, krakenOutIDs, krakenInIDs)
			cs[0].OutputLen, cs[0].InputLen = 512, 63
			return cs
		}()},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeKraken{answer: krakenAnswers}
			out, text, opened := runKraken(t, c.cs, f)
			if len(opened) != 0 || len(f.log) != 0 {
				t.Errorf("opened %d collections, steps %q", len(opened), f.log)
			}
			if !strings.Contains(text, "no collection with output and input reports of at least 64 bytes that lists one of the requests and its answer: nothing sent\n") ||
				!strings.Contains(text, "  serial number: not read\n") {
				t.Errorf("report:\n%s", text)
			}
			if !strings.Contains(out, ": read.\n") {
				t.Errorf("output:\n%s", out)
			}
		})
	}
}

func TestKrakenLengthIsWhatWindowsLists(t *testing.T) {
	for _, c := range []struct{ out, in int }{{512, 512}, {512, 64}, {65, 64}} {
		cs := krakenCollections(0x3012, krakenOutIDs, krakenInIDs)
		cs[0].OutputLen, cs[0].InputLen = c.out, c.in
		f := &fakeKraken{length: c.out, answer: func(req []byte) [][]byte {
			a := bytes.Repeat([]byte{0xab}, c.in)
			copy(a, krakenAnswers(req)[0])
			return [][]byte{a}
		}}
		_, text, opened := runKraken(t, cs, f)
		if len(opened) != 1 || len(f.writes) != 3 {
			t.Fatalf("%d and %d bytes: opened %d collections, sent %d reports", c.out, c.in, len(opened), len(f.writes))
		}
		for i, start := range [][]byte{{0x10, 0x01}, {0x74, 0x01}, {0x30, 0x01}} {
			if want := append(start, make([]byte, c.out-2)...); !bytes.Equal(f.writes[i], want) {
				t.Errorf("%d bytes: sent % x", c.out, f.writes[i])
			}
		}
		want := krakenStatusLine
		if c.in > 64 {
			want = strings.Replace(want, " (0.0 ms)", fmt.Sprintf(" + %d x .. (0.0 ms)", c.in-64), 1)
		}
		for _, l := range []string{want, "  status (74 01): liquid 31.2 \u00b0C, pump 2100 rpm at 60 %, fan 900 rpm at 40 %\n"} {
			if !strings.Contains(text, l) {
				t.Errorf("report lacks %q", l)
			}
		}
		checkKrakenPrivate(t, text)
	}
	s, f := krakenSessionFor()
	s.length = 512
	long := append(krakenRequest(0x74, 0x01), make([]byte, 448)...)
	long[511] = 1
	for _, r := range [][]byte{krakenRequest(0x74, 0x01), long, append(krakenRequest(0x72, 0x01), make([]byte, 448)...)} {
		if _, err := s.send(r); !errors.Is(err, errRefused) || len(f.writes) != 0 {
			t.Errorf("%d bytes % x: %v", len(r), r[:2], err)
		}
	}
}

func TestKrakenOtherNZXTProductSendsNothing(t *testing.T) {
	f := &fakeKraken{answer: krakenAnswers}
	_, text, opened := runKraken(t, krakenCollections(0x2012, krakenOutIDs, krakenInIDs), f)
	if len(opened) != 0 || len(f.log) != 0 {
		t.Errorf("opened %d collections, steps %q", len(opened), f.log)
	}
	if strings.Contains(text, "Kraken requests") {
		t.Error("the report has a Kraken part")
	}
}

// krakenSessionFor is a session on a fake that answers, on a collection
// that lists every report id: only check holds a report back. The fake
// does not judge what is written (it has no t): the test
// counts the writes itself.
func krakenSessionFor() (*krakenSession, *fakeKraken) {
	var every []byte
	for id := range 256 {
		every = append(every, byte(id))
	}
	f := &fakeKraken{answer: krakenAnswers}
	return &krakenSession{t: f, length: 64, out: every, in: every, w: &bytes.Buffer{}, clock: fixedClock}, f
}

// TestKrakenRefusesEverythingElse: the start messages, the duty writes,
// the lighting read with serial bytes, and every lighting or screen write
// are refused before they reach the device, and so is a request of the
// list with anything after its two bytes.
func TestKrakenRefusesEverythingElse(t *testing.T) {
	pad := func(b ...byte) []byte { return append(b, make([]byte, 64-len(b))...) }
	for _, c := range []struct {
		name   string
		report []byte
	}{
		{"start message that sets the interval, 70 02 01 b8 01", pad(0x70, 0x02, 0x01, 0xb8, 0x01)},
		{"start message 70 01", pad(0x70, 0x01)},
		{"start message 70 01, short", []byte{0x70, 0x01}},
		{"pump duty 72 01", pad(0x72, 0x01, 0x00, 0x00, 60, 60, 60)},
		{"fan duty 72 02", pad(0x72, 0x02, 0x00, 0x00, 40, 40, 40)},
		{"a 72 report of zeros", pad(0x72)},
		{"lighting read 20 03, serial bytes in its answer", pad(0x20, 0x03)},
		{"lighting 22", pad(0x22, 0x10, 0x01)},
		{"lighting 26", pad(0x26, 0x14, 0x01)},
		{"lighting 28", pad(0x28, 0x03, 0x01)},
		{"lighting 2a", pad(0x2a, 0x04, 0x01)},
		{"screen brightness write 30 02", pad(0x30, 0x02, 0x01, 50)},
		{"screen write 36", pad(0x36, 0x01)},
		{"screen write 38", pad(0x38, 0x01, 0x02)},
		{"10 02", pad(0x10, 0x02)},
		{"74 02", pad(0x74, 0x02)},
		{"10 01 with a byte after it", pad(0x10, 0x01, 0x01)},
		{"74 01 with a last byte", append(pad(0x74, 0x01)[:63], 0x01)},
		{"74 01 of 63 bytes", pad(0x74, 0x01)[:63]},
		{"74 01 of 65 bytes", append(pad(0x74, 0x01), 0x00)},
		{"74 alone", []byte{0x74}},
		{"nothing", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, f := krakenSessionFor()
			if _, err := s.send(c.report); !errors.Is(err, errRefused) {
				t.Errorf("send = %v, want errRefused", err)
			}
			if len(f.writes) != 0 || len(f.log) != 0 {
				t.Errorf("wrote % x, steps %q; want nothing", f.writes, f.log)
			}
			if !strings.Contains(s.w.(*bytes.Buffer).String(), "refused, not sent") {
				t.Error("the refusal is not in the report")
			}
		})
	}

	// Every report of two bytes and zeros: only the three of the design
	// reach the device.
	s, f := krakenSessionFor()
	s.w = io.Discard
	for first := range 256 {
		for second := range 256 {
			s.send(pad(byte(first), byte(second)))
		}
	}
	checkKrakenWrites(t, f, krakenRequest(0x10, 0x01), krakenRequest(0x30, 0x01), krakenRequest(0x74, 0x01))

	// The control: a request of the list reaches the device.
	s, f = krakenSessionFor()
	if _, err := s.send(krakenRequest(0x74, 0x01)); err != nil {
		t.Errorf("the allowed request: %v", err)
	}
	checkKrakenWrites(t, f, krakenRequest(0x74, 0x01))
}

func TestKrakenMeaning(t *testing.T) {
	for _, c := range []struct {
		cmd  krakenCmd
		ans  []byte
		want string
	}{
		{krakenFirmware, krakenInput(map[int]byte{0: 0x11, 1: 0x01, 3: 1, 4: 2, 5: 0, 17: 0, 18: 0, 19: 0}),
			"firmware (10 01): bytes 17-19 read as 0.0.0, bytes 3-5 read as 1.2.0"},
		{krakenFirmware, krakenFirmwareAnswer[:19], "firmware (10 01): an answer of 19 bytes, too short to read"},
		{krakenStatus, krakenInput(map[int]byte{0: 0x75, 1: 0x01, 15: 0xff, 16: 0xff}),
			"status (74 01): no valid reading (liquid temperature bytes ff ff)"},
		{krakenStatus, krakenInput(map[int]byte{0: 0x75, 1: 0x01, 15: 28, 16: 0, 17: 0, 18: 0, 19: 0, 23: 0, 24: 0, 25: 0}),
			"status (74 01): liquid 28.0 °C, pump 0 rpm at 0 %, fan 0 rpm at 0 %"},
		{krakenStatus, krakenStatusAnswer[:25], "status (74 01): an answer of 25 bytes, too short to read"},
		{krakenScreen, krakenInput(map[int]byte{0: 0x31, 1: 0x01, 24: 100, 26: 3}), "screen (30 01): brightness 100 %, orientation 270 degrees"},
		{krakenScreen, krakenInput(map[int]byte{0: 0x31, 1: 0x01, 24: 100, 26: 9}), "screen (30 01): brightness 100 %, orientation code 09"},
	} {
		if got := krakenMeaning(c.cmd, c.ans); got != c.want {
			t.Errorf("krakenMeaning(%v) = %q, want %q", c.cmd, got, c.want)
		}
	}
}

// TestKrakenWaitIsBounded: a Kraken that keeps sending other reports is
// left after two seconds, however many reports that took.
func TestKrakenWaitIsBounded(t *testing.T) {
	now := t0
	s, f := krakenSessionFor()
	s.clock = func() time.Time { return now }
	var waits []time.Duration
	s.t = &slowKraken{fakeKraken: f, read: func(d time.Duration) {
		waits = append(waits, d)
		now = now.Add(900 * time.Millisecond)
	}}
	f.answer = func([]byte) [][]byte { return slices.Repeat([][]byte{krakenFirmwareAnswer}, 12) }
	if _, err := s.send(krakenRequest(0x74, 0x01)); !errors.Is(err, errNoValidAnswer) {
		t.Errorf("send = %v, want errNoValidAnswer", err)
	}
	if want := []time.Duration{2 * time.Second, 1100 * time.Millisecond, 200 * time.Millisecond}; !slices.Equal(waits, want) {
		t.Errorf("waited %v, want %v", waits, want)
	}
}

// slowKraken is a fakeKraken whose reads take time.
type slowKraken struct {
	*fakeKraken
	read func(time.Duration)
}

func (k *slowKraken) Read(d time.Duration) ([]byte, error) {
	k.read(d)
	return k.fakeKraken.Read(d)
}

func TestKrakenOpenErrorIsScrubbed(t *testing.T) {
	var opened []device.HIDCollection
	f := &fakeKraken{t: t}
	sys := krakenSystem(t, krakenCollections(0x3012, krakenOutIDs, krakenInIDs), f, &opened)
	sys.OpenReports = func(c device.HIDCollection) (ReportTransport, error) {
		return nil, fmt.Errorf("could not open %s: access denied", c.Path)
	}
	var out bytes.Buffer
	Run(strings.NewReader("1\nn\n\n"), &out, sys)
	saved, err := os.ReadFile(filepath.Join(sys.Dir, reportName(sys.Now)))
	if err != nil {
		t.Fatal(err)
	}
	checkKrakenPrivate(t, out.String())
	checkKrakenPrivate(t, string(saved))
	if !strings.Contains(out.String(), ": "+textNoAnswerPlain+"\n") || !strings.Contains(string(saved), "\nthe Kraken could not be opened\n") {
		t.Errorf("output:\n%s", out.String())
	}
	if strings.Contains(out.String(), "start message") {
		t.Error("blamed the start message for a collection that could not be opened")
	}
}

// TestRunAllFamiliesSendsOnlyTheLists reads a Stream Deck and a Kraken in
// one run, next to a device that gets nothing: every feature report asked
// for and every output report written is of its family's list, no feature
// report is set, and each transport is opened for its own device only.
func TestRunAllFamiliesSendsOnlyTheLists(t *testing.T) {
	deck := &fakeDeck{answers: deckAnswers()}
	kraken := &fakeKraken{t: t, answer: krakenAnswers}
	cs := append(deckCollections(allDeckIDs...), krakenCollections(0x300c, krakenOutIDs, krakenInIDs)...)
	cs = append(cs, testCollections()[0])
	var pages []string
	sys := testSystem(t, nil, &pages)
	sys.List = func() ([]device.HIDCollection, error) { return cs, nil }
	sys.OpenFeature = func(c device.HIDCollection) (FeatureTransport, error) {
		if c.Vendor != elgatoVendor {
			t.Errorf("a collection of %04x:%04x opened for feature reports", c.Vendor, c.Product)
		}
		return deck, nil
	}
	sys.OpenReports = func(c device.HIDCollection) (ReportTransport, error) {
		if c.Vendor != nzxtVendor {
			t.Errorf("a collection of %04x:%04x opened for output reports", c.Vendor, c.Product)
		}
		return kraken, nil
	}
	var out bytes.Buffer
	if code := Run(strings.NewReader("all\nn\n\n"), &out, sys); code != 0 {
		t.Errorf("exit code %d", code)
	}
	checkDeckGets(t, deck, 0x05, 0x04, 0x07, 0x08, 0x0a)
	checkKrakenWrites(t, kraken, krakenRequest(0x10, 0x01), krakenRequest(0x74, 0x01), krakenRequest(0x30, 0x01))
	saved, err := os.ReadFile(filepath.Join(sys.Dir, reportName(sys.Now)))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(saved), "  serial number: not read\n"); n != 2 {
		t.Errorf("%d serial number lines, want 2", n)
	}
	checkKrakenPrivate(t, string(saved))
	checkNoDeckSerial(t, string(saved))
}
