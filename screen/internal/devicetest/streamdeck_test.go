// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// designStreamDeck is the list of reads in docs/design/device-test.md
// (Stream Deck and Kraken reads), in the order they are sent.
var designStreamDeck = []byte{0x05, 0x04, 0x07, 0x08, 0x0a}

func TestStreamDeckAllowlistIsTheDesignList(t *testing.T) {
	if !slices.Equal(streamDeckAllowlist, designStreamDeck) {
		t.Errorf("allowlist % x, the design % x", streamDeckAllowlist, designStreamDeck)
	}
	for _, never := range []byte{0x06, 0x03, 0x02} {
		if slices.Contains(streamDeckAllowlist, never) {
			t.Errorf("allowlist has %02x", never)
		}
	}
	if streamDeckSerial != 0x06 || streamDeckSetter != 0x03 {
		t.Error("the serial number is report 06 and the setter report 03")
	}
}

// fakeDeck is a Stream Deck's collection: it records every feature report
// asked for and every one set, and answers from answers.
type fakeDeck struct {
	gets    [][]byte
	sets    [][]byte
	answers map[byte][]byte // by report id; none: the read fails
	closed  bool
}

func (f *fakeDeck) GetFeature(buf []byte) error {
	f.gets = append(f.gets, bytes.Clone(buf))
	a, ok := f.answers[buf[0]]
	if !ok {
		return errors.New("the read was not answered")
	}
	clear(buf[1:])
	copy(buf, a)
	return nil
}

func (f *fakeDeck) SetFeature(buf []byte) error {
	f.sets = append(f.sets, bytes.Clone(buf))
	return nil
}

func (f *fakeDeck) Close() error { f.closed = true; return nil }

// deckAnswers is a Stream Deck XL as Elgato's documentation lays out its
// answers. The answer to 06 is there to show that it is never asked for.
func deckAnswers() map[byte][]byte {
	firmware := func(id byte, text string) []byte {
		return append([]byte{id, 0x0c, 0xd1, 0xd2, 0xd3, 0xd4}, text...)
	}
	return map[byte][]byte{
		0x05: firmware(0x05, "1.01.000"),
		0x04: firmware(0x04, "0.01.007"),
		0x07: firmware(0x07, "1.00.004"),
		0x08: {0x08, 0x04, 0x08, 0x60, 0x00, 0x60, 0x00, 0x00, 0x04, 0x58, 0x02, 0x18, 0x01, 0x00, 0x00, 0x00},
		0x0a: {0x0a, 0x04, 0x58, 0x02, 0x00, 0x00},
		0x06: append([]byte{0x06, 0x0c}, "DECKSER1AL77"...),
		0x03: {0x03, 0xee},
	}
}

const deckPath = `\\?\hid#vid_0fd9&pid_006c#7&DECKSERIAL55&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`

// deckCollections is a Stream Deck XL with one collection whose feature
// reports are these ids.
func deckCollections(featureIDs ...byte) []device.HIDCollection {
	c := device.HIDCollection{
		Path: deckPath, Vendor: elgatoVendor, Product: 0x006c, Release: 0x0100, Name: "Stream Deck XL",
		Interface: -1, Number: -1, UsagePage: 0x000c, Usage: 0x0001, InputLen: 512, OutputLen: 1024, FeatureLen: 32,
		Caps: []device.HIDCap{
			{Kind: device.InputReport, ReportID: 0x01, Button: true, UsagePage: 0x0009, UsageMin: 1, UsageMax: 32},
			{Kind: device.OutputReport, ReportID: 0x02, UsagePage: 0x00ff, UsageMin: 2, UsageMax: 2, BitSize: 8, Count: 1023},
		},
	}
	for _, id := range featureIDs {
		c.Caps = append(c.Caps, device.HIDCap{Kind: device.FeatureReport, ReportID: id, UsagePage: 0x00ff, UsageMin: uint16(id), UsageMax: uint16(id), BitSize: 8, Count: 31})
	}
	return []device.HIDCollection{c}
}

// allDeckIDs is every feature report the documentation names, the serial
// number and the setter included: Windows lists them all.
var allDeckIDs = []byte{0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x0a}

// runDeck runs the whole test on the first device of cs and returns the
// output, the saved report and the collections opened.
func runDeck(t *testing.T, cs []device.HIDCollection, f *fakeDeck) (out, report string, opened []device.HIDCollection) {
	t.Helper()
	var pages []string
	sys := testSystem(t, func(v, p uint16) (hidpp.Transport, error) {
		t.Errorf("HID++ opened for %04x:%04x", v, p)
		return nil, errors.New("not here")
	}, &pages)
	sys.List = func() ([]device.HIDCollection, error) { return cs, nil }
	sys.OpenFeature = func(c device.HIDCollection) (FeatureTransport, error) {
		opened = append(opened, c)
		return f, nil
	}
	sys.OpenReports = func(c device.HIDCollection) (ReportTransport, error) {
		t.Errorf("a collection of %04x:%04x opened for output reports", c.Vendor, c.Product)
		return nil, errors.New("not here")
	}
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

// checkDeckGets checks every feature report asked for: 32 bytes, the
// report id and zeros, of the design's list, in this order; and that no
// feature report was set.
func checkDeckGets(t *testing.T, f *fakeDeck, want ...byte) {
	t.Helper()
	var got []byte
	for _, b := range f.gets {
		req := make([]byte, 32)
		req[0] = b[0]
		if !bytes.Equal(b, req) {
			t.Errorf("asked with % x: not 32 bytes of the report id and zeros", b)
		}
		if !slices.Contains(designStreamDeck, b[0]) {
			t.Errorf("asked for feature report %02x: not in the design's list", b[0])
		}
		got = append(got, b[0])
	}
	if !slices.Equal(got, want) {
		t.Errorf("asked for % x, want % x", got, want)
	}
	if len(f.sets) != 0 {
		t.Errorf("set %d feature reports: % x", len(f.sets), f.sets)
	}
}

func checkNoDeckSerial(t *testing.T, s string) {
	t.Helper()
	checkNoSerial(t, s)
	for _, bad := range []string{"deckserial55", "DECKSER1AL77", "44 45 43 4b"} {
		if strings.Contains(strings.ToLower(s), strings.ToLower(bad)) {
			t.Errorf("%q appears", bad)
		}
	}
}

func TestStreamDeckFullRun(t *testing.T) {
	f := &fakeDeck{answers: deckAnswers()}
	out, text, opened := runDeck(t, deckCollections(allDeckIDs...), f)
	if len(opened) != 1 || opened[0].FeatureLen != 32 {
		t.Fatalf("opened %+v, want the collection with the 32-byte feature report", opened)
	}
	// The exact bytes: each read is its report id and 31 zeros.
	checkDeckGets(t, f, 0x05, 0x04, 0x07, 0x08, 0x0a)
	if !f.closed {
		t.Error("the collection was not closed")
	}
	for _, want := range []string{
		"Reading device 1 of 1: the Stream Deck XL. Do not unplug it.\n",
		"Stream Deck XL (0fd9:006c): read.\n",
		"\nStream Deck requests (the protocol as Elgato's HID documentation describes it), with the raw answer and the time each took\n",
		"feature report 05 answer 05 0c d1 d2 d3 d4 31 2e 30 31 2e 30 30 30 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 (0.0 ms)\n",
		"feature report 0a answer 0a 04 58 02 00 00 00 ",
		"feature report 06 refused, not sent: not on the device test's list of reads\n",
		"  firmware (05): 1.01.000\n",
		"  firmware LD (04): 0.01.007\n",
		"  firmware AP1 (07): 1.00.004\n",
		"  layout (08): 4 rows, 8 columns, keys 96 x 96 pixels\n",
		"  sleep after (0a): 600 s\n",
		"  serial number: not read\n",
	} {
		if !strings.Contains(out+text, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if strings.Contains(out+text, "did not answer") {
		t.Error("said the device did not answer")
	}
	checkNoDeckSerial(t, out)
	checkNoDeckSerial(t, text)
	if t.Failed() {
		t.Log(text)
	}
}

func TestStreamDeckIDsNotListedAreNotSent(t *testing.T) {
	f := &fakeDeck{answers: deckAnswers()}
	_, text, _ := runDeck(t, deckCollections(0x03, 0x05, 0x06, 0x08), f)
	checkDeckGets(t, f, 0x05, 0x08)
	for _, want := range []string{
		"feature report 04 not offered by the device, not sent\n",
		"feature report 07 not offered by the device, not sent\n",
		"feature report 0a not offered by the device, not sent\n",
		"  firmware (05): 1.01.000\n",
		"  firmware LD (04): not offered by the device, not sent\n",
		"  firmware AP1 (07): not offered by the device, not sent\n",
		"  layout (08): 4 rows, 8 columns, keys 96 x 96 pixels\n",
		"  sleep after (0a): not offered by the device, not sent\n",
		"  serial number: not read\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if t.Failed() {
		t.Log(text)
	}
}

// TestStreamDeckSendsOnlyTheList asks the session for every report id on a
// collection that lists them all: only the five reads reach the device,
// and the serial number, the setter and the image report are refused.
func TestStreamDeckSendsOnlyTheList(t *testing.T) {
	var every []byte
	for id := range 256 {
		every = append(every, byte(id))
	}
	for id := range 256 {
		id := byte(id)
		f := &fakeDeck{answers: deckAnswers()}
		var raw bytes.Buffer
		s := &streamDeckSession{t: f, offered: every, w: &raw, clock: fixedClock}
		_, err := s.ask(id)
		if slices.Contains(designStreamDeck, id) {
			if err != nil || len(f.gets) != 1 || f.gets[0][0] != id {
				t.Errorf("read %02x: %v, asked % x", id, err, f.gets)
			}
			continue
		}
		if !errors.Is(err, errRefused) {
			t.Errorf("feature report %02x: %v, want errRefused", id, err)
		}
		if len(f.gets) != 0 {
			t.Errorf("feature report %02x reached the device", id)
		}
		if !strings.Contains(raw.String(), "refused, not sent") {
			t.Errorf("feature report %02x: the refusal is not in the report", id)
		}
	}
	// A read of the list that the collection does not list is not sent.
	f := &fakeDeck{answers: deckAnswers()}
	s := &streamDeckSession{t: f, offered: []byte{0x06, 0x03}, w: &bytes.Buffer{}, clock: fixedClock}
	for _, id := range append(slices.Clone(designStreamDeck), 0x06, 0x03) {
		if _, err := s.ask(id); err == nil {
			t.Errorf("feature report %02x was read", id)
		}
	}
	if len(f.gets) != 0 {
		t.Errorf("asked % x of a collection that lists none of the reads", f.gets)
	}
}

func TestStreamDeckNoAnswer(t *testing.T) {
	f := &fakeDeck{}
	out, text, _ := runDeck(t, deckCollections(allDeckIDs...), f)
	checkDeckGets(t, f, 0x05, 0x04, 0x07, 0x08, 0x0a)
	if !strings.Contains(out, "Stream Deck XL (0fd9:006c): "+textNoAnswerPlain+"\n") {
		t.Errorf("output lacks the no-answer text:\n%s", out)
	}
	for _, want := range []string{
		"feature report 05 error the read was not answered (0.0 ms)\n",
		"  firmware (05): no answer\n",
		"  sleep after (0a): no answer\n",
		"  serial number: not read\n",
		"\nthe Stream Deck did not answer\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q", want)
		}
	}
}

func TestStreamDeckPartlyAnswered(t *testing.T) {
	a := deckAnswers()
	delete(a, 0x07)
	f := &fakeDeck{answers: a}
	out, text, _ := runDeck(t, deckCollections(allDeckIDs...), f)
	if !strings.Contains(out, ": read.\n") || strings.Contains(out+text, "did not answer") {
		t.Errorf("output:\n%s", out)
	}
	if !strings.Contains(text, "  firmware AP1 (07): no answer\n") {
		t.Errorf("report:\n%s", text)
	}
}

func TestStreamDeckNothingToRead(t *testing.T) {
	for _, c := range []struct {
		name string
		cs   []device.HIDCollection
	}{
		{"no feature report ids of the list", deckCollections(0x03, 0x06)},
		{"a feature report of another length", func() []device.HIDCollection {
			cs := deckCollections(allDeckIDs...)
			cs[0].FeatureLen = 33
			return cs
		}()},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeDeck{answers: deckAnswers()}
			out, text, opened := runDeck(t, c.cs, f)
			if len(opened) != 0 || len(f.gets) != 0 || len(f.sets) != 0 {
				t.Errorf("opened %d collections, asked % x", len(opened), f.gets)
			}
			if !strings.Contains(text, "no collection with a 32-byte feature report that lists one of the reads: nothing sent\n") ||
				!strings.Contains(text, "  serial number: not read\n") {
				t.Errorf("report:\n%s", text)
			}
			if !strings.Contains(out, ": read.\n") {
				t.Errorf("output:\n%s", out)
			}
		})
	}
}

func TestStreamDeckOtherElgatoProductSendsNothing(t *testing.T) {
	cs := deckCollections(allDeckIDs...)
	cs[0].Product = 0x0080
	f := &fakeDeck{answers: deckAnswers()}
	_, text, opened := runDeck(t, cs, f)
	if len(opened) != 0 || len(f.gets) != 0 {
		t.Errorf("opened %d collections, asked % x", len(opened), f.gets)
	}
	if strings.Contains(text, "Stream Deck requests") {
		t.Error("the report has a Stream Deck part")
	}
}

func TestStreamDeckOpenErrorIsScrubbed(t *testing.T) {
	var pages []string
	sys := testSystem(t, nil, &pages)
	sys.List = func() ([]device.HIDCollection, error) { return deckCollections(allDeckIDs...), nil }
	sys.OpenFeature = func(c device.HIDCollection) (FeatureTransport, error) {
		return nil, fmt.Errorf("could not open %s: access denied", c.Path)
	}
	var out bytes.Buffer
	Run(strings.NewReader("1\nn\n\n"), &out, sys)
	saved, err := os.ReadFile(filepath.Join(sys.Dir, reportName(sys.Now)))
	if err != nil {
		t.Fatal(err)
	}
	checkNoDeckSerial(t, out.String())
	checkNoDeckSerial(t, string(saved))
	if !strings.Contains(out.String(), ": "+textNoAnswerPlain+"\n") || !strings.Contains(string(saved), "\nthe Stream Deck could not be opened\n") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestStreamDeckMeaning(t *testing.T) {
	buf := func(b ...byte) []byte { return append(b, make([]byte, 32-len(b))...) }
	for _, c := range []struct {
		id   byte
		ans  []byte
		want string
	}{
		{0x05, buf(0x05, 0x0c, 1, 2, 3, 4, '1', '.', '0', '1'), "firmware (05): 1.01"},
		{0x05, buf(0x05), "firmware (05): no text in the answer"},
		{0x04, buf(0x04, 0x0c, 0, 0, 0, 0, 'A', 0x07, 0xe9, 'B', '1', '2', '3', '4', 'X'), "firmware LD (04): A??B1234"},
		{0x08, buf(0x08, 3, 5, 72, 0, 72, 0), "layout (08): 3 rows, 5 columns, keys 72 x 72 pixels"},
		{0x0a, buf(0x0a, 4, 0x10, 0x0e, 0, 0), "sleep after (0a): 3600 s"},
		{0x0a, buf(0x0a, 4, 0xff, 0xff, 0xff, 0xff), "sleep after (0a): -1 s"},
		{0x0a, buf(0x0a), "sleep after (0a): 0 s"},
	} {
		if got := streamDeckMeaning(c.id, c.ans); got != c.want {
			t.Errorf("streamDeckMeaning(%02x) = %q, want %q", c.id, got, c.want)
		}
	}
}
