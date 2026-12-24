// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/streamdeck"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
)

var t0 = time.Date(2026, 12, 3, 21, 50, 0, 0, time.UTC)

func fixedClock() time.Time { return t0 }

// fakeDeck is a Stream Deck's collection: it records every call in order,
// answers the reads from answers and hands out the input reports of
// inputs.
type fakeDeck struct {
	calls   []string // "get 05", "set <hex>", "out <hex of the header>", "flush", "read"
	gets    [][]byte
	sets    [][]byte
	outs    [][]byte
	answers map[byte][]byte // by report id; none: the read fails
	inputs  [][]byte        // the input reports, in order; then timeouts
	failSet []byte          // a set feature report starting with these bytes fails
	failOut int             // the output report with this number, from 1, fails
	readErr error           // what Read returns when inputs is empty; nil: a timeout
	waits   []time.Duration
	closed  bool
}

func (f *fakeDeck) GetFeature(buf []byte) error {
	f.calls = append(f.calls, fmt.Sprintf("get %02x", buf[0]))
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
	f.calls = append(f.calls, "set "+hex.EncodeToString(buf))
	f.sets = append(f.sets, bytes.Clone(buf))
	if f.failSet != nil && bytes.HasPrefix(buf, f.failSet) {
		return errors.New("the device took no feature report")
	}
	return nil
}

func (f *fakeDeck) Write(report []byte) error {
	f.calls = append(f.calls, "out "+hex.EncodeToString(report[:8]))
	f.outs = append(f.outs, bytes.Clone(report))
	if f.failOut == len(f.outs) {
		return errors.New("the device took no output report")
	}
	return nil
}

func (f *fakeDeck) Flush() error {
	f.calls = append(f.calls, "flush")
	return nil
}

func (f *fakeDeck) Read(timeout time.Duration) ([]byte, error) {
	f.calls = append(f.calls, "read")
	f.waits = append(f.waits, timeout)
	if len(f.inputs) == 0 {
		if f.readErr != nil {
			return nil, f.readErr
		}
		return nil, device.ErrTimeout
	}
	r := f.inputs[0]
	f.inputs = f.inputs[1:]
	return r, nil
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

// deckCollections is a Stream Deck XL with one collection that lists every
// feature report the documentation names, the serial number and the setter
// included, next to a device that is not one.
func deckCollections() []device.HIDCollection {
	c := device.HIDCollection{
		Path: deckPath, Vendor: 0x0fd9, Product: 0x006c, Release: 0x0100, Name: "Stream Deck XL",
		Interface: -1, Number: -1, UsagePage: 0x000c, Usage: 0x0001, InputLen: 512, OutputLen: 1024, FeatureLen: 32,
		Caps: []device.HIDCap{
			{Kind: device.InputReport, ReportID: 0x01, Button: true, UsagePage: 0x0009, UsageMin: 1, UsageMax: 32},
			{Kind: device.OutputReport, ReportID: 0x02, UsagePage: 0x00ff, UsageMin: 2, UsageMax: 2, BitSize: 8, Count: 1023},
		},
	}
	for _, id := range []byte{0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x0a} {
		c.Caps = append(c.Caps, device.HIDCap{Kind: device.FeatureReport, ReportID: id, UsagePage: 0x00ff, UsageMin: uint16(id), UsageMax: uint16(id), BitSize: 8, Count: 31})
	}
	other := device.HIDCollection{Path: `\\?\hid#vid_1234&pid_5678#SERIAL4242`, Vendor: 0x1234, Product: 0x5678, Name: "Test device", FeatureLen: 32}
	return []device.HIDCollection{other, c}
}

// keyReport is a key press report with these keys pressed, as long as
// Windows hands it over.
func keyReport(pressed ...int) []byte {
	r := make([]byte, 512)
	r[0], r[1], r[2] = 0x01, 0x00, 0x20
	for _, k := range pressed {
		r[4+k] = 0x01
	}
	return r
}

// rig is a test run's computer: the fake Stream Deck and what the program
// opened.
type rig struct {
	sys    system
	deck   *fakeDeck
	opened []device.HIDCollection
	pages  []string
	// running is what makerRuns answers, call after call; past its end:
	// not running.
	running []bool
	checks  int
}

func newRig(t *testing.T) *rig {
	r := &rig{deck: &fakeDeck{answers: deckAnswers(), inputs: [][]byte{keyReport(0)}}}
	r.sys = system{
		list: func() ([]device.HIDCollection, error) { return deckCollections(), nil },
		open: func(c device.HIDCollection) (deck, error) {
			r.opened = append(r.opened, c)
			return r.deck, nil
		},
		makerRuns: func() (bool, error) {
			r.checks++
			if r.checks <= len(r.running) {
				return r.running[r.checks-1], nil
			}
			return false, nil
		},
		openURL: func(u string) error {
			r.pages = append(r.pages, u)
			return nil
		},
		showFile: func(path string) error {
			r.pages = append(r.pages, "file "+path)
			return nil
		},
		windows: "Windows 10.0.26200",
		dir:     t.TempDir(),
		now:     t0,
		clock:   fixedClock,
	}
	return r
}

// run runs the test with these lines typed and returns the window's text,
// the saved report ("" when none was saved) and the exit code.
func (r *rig) run(lines ...string) (out, report string, code int) {
	var o bytes.Buffer
	code = run(strings.NewReader(strings.Join(lines, "\n")+"\n"), &o, r.sys)
	saved, _ := os.ReadFile(filepath.Join(r.sys.dir, "writetest-2026-12-03-2150.txt"))
	return o.String(), string(saved), code
}

// happy is what a tester types who goes through every step and sees what
// is expected, then opens the issue page.
var happy = []string{
	"y",     // begin
	"",      // step 1
	"", "y", // step 2
	"", "y", // step 3
	"", "1 1", "y", // step 4
	"", "4 8", "y", // step 5
	"", "y", // step 6
	"y", "", // the issue page, close
}

// The three feature reports the test may set, byte for byte, as the
// General Reference of Elgato's HID documentation gives them.
var (
	setBrightness30  = "03081e" + strings.Repeat("00", 29)
	setBrightness100 = "030864" + strings.Repeat("00", 29)
	setLogo          = "0302" + strings.Repeat("00", 30)
)

// wantHeaders is the header of each output report of a key picture of n
// bytes, as the Stream Deck XL page lays it out: 02 07, the key, 01 on the
// last chunk, the size of the chunk and its number, little endian; 1016
// bytes of the picture fit in a report of 1024.
func wantHeaders(key byte, n int) []string {
	var out []string
	for i := 0; n > 0; i++ {
		size := min(n, 1016)
		n -= size
		done := byte(0)
		if n == 0 {
			done = 1
		}
		out = append(out, hex.EncodeToString([]byte{0x02, 0x07, key, done, byte(size), byte(size >> 8), byte(i), byte(i >> 8)}))
	}
	return out
}

// checkUpload checks the output reports of one key picture: 1024 bytes
// each, the headers of wantHeaders, the bytes of the picture in order and
// zeros after them.
func checkUpload(t *testing.T, outs [][]byte, key byte, picture []byte) {
	t.Helper()
	want := wantHeaders(key, len(picture))
	if len(outs) != len(want) {
		t.Fatalf("key %d: %d output reports, want %d", key, len(outs), len(want))
	}
	var got []byte
	for i, r := range outs {
		if len(r) != 1024 {
			t.Errorf("key %d chunk %d: %d bytes, want 1024", key, i, len(r))
		}
		if h := hex.EncodeToString(r[:8]); h != want[i] {
			t.Errorf("key %d chunk %d: header %s, want %s", key, i, h, want[i])
		}
		size := int(r[4]) | int(r[5])<<8
		got = append(got, r[8:8+size]...)
		if rest := r[8+size:]; !bytes.Equal(rest, make([]byte, len(rest))) {
			t.Errorf("key %d chunk %d: not padded with zeros", key, i)
		}
	}
	if !bytes.Equal(got, picture) {
		t.Errorf("key %d: the chunks do not hold the picture", key)
	}
}

func TestHappyPath(t *testing.T) {
	r := newRig(t)
	out, report, code := r.run(happy...)
	if code != 0 {
		t.Errorf("exit code %d", code)
	}
	one, thirtyTwo, err := streamdeck.KeyPictures()
	if err != nil {
		t.Fatal(err)
	}

	// Everything that reached the device, in order.
	var calls []string
	for _, id := range []byte{0x05, 0x04, 0x07, 0x08, 0x0a} {
		calls = append(calls, fmt.Sprintf("get %02x", id))
	}
	calls = append(calls, "flush", "read", "set "+setBrightness30, "set "+setBrightness100)
	for _, h := range wantHeaders(0, len(one)) {
		calls = append(calls, "out "+h)
	}
	for _, h := range wantHeaders(31, len(thirtyTwo)) {
		calls = append(calls, "out "+h)
	}
	calls = append(calls, "set "+setLogo)
	if !slices.Equal(r.deck.calls, calls) {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(r.deck.calls, "\n"), strings.Join(calls, "\n"))
	}
	for _, g := range r.deck.gets {
		want := make([]byte, 32)
		want[0] = g[0]
		if !bytes.Equal(g, want) {
			t.Errorf("asked with % x: not 32 bytes of the report id and zeros", g)
		}
	}
	n := len(wantHeaders(0, len(one)))
	checkUpload(t, r.deck.outs[:n], 0, one)
	checkUpload(t, r.deck.outs[n:], 31, thirtyTwo)
	if !slices.Equal(r.deck.waits, []time.Duration{20 * time.Second}) {
		t.Errorf("listened for %v, want once for 20 s", r.deck.waits)
	}
	if !r.deck.closed {
		t.Error("the Stream Deck was not closed")
	}
	if len(r.opened) != 1 || r.opened[0].Product != 0x006c {
		t.Errorf("opened %v", r.opened)
	}

	path := filepath.Join(r.sys.dir, "writetest-2026-12-03-2150.txt")
	wantOut := strings.Join([]string{
		"Commander write test",
		"",
		"This test changes what your Stream Deck shows: its brightness and two key pictures. It changes nothing that stays: when you start the Stream Deck software again, everything is as before. Close the Stream Deck software first. Type y and press Enter to begin, or n to stop.",
		"",
		"Step 1 of 6: the program waits for a key press and sends nothing. Press Enter to go on, or type stop and press Enter.",
		"Press the top-left key of the Stream Deck.",
		"Seen: key 1.",
		"",
		"Step 2 of 6: the brightness goes to 30 %. Press Enter to go on, or type stop and press Enter.",
		"Did the keys get darker?",
		"Type y, n or o (something else) and press Enter.",
		"",
		"Step 3 of 6: the brightness goes to 100 %. Press Enter to go on, or type stop and press Enter.",
		"Are the keys bright again?",
		"Type y, n or o (something else) and press Enter.",
		"",
		"Step 4 of 6: a red picture with 1 goes to the top-left key. Press Enter to go on, or type stop and press Enter.",
		"Which key shows the picture? Type its row and column, counted from the top left (for example 1 1), or none.",
		"Is the picture upright? Type y, n or o and press Enter.",
		"",
		"Step 5 of 6: a green picture with 32 goes to the bottom-right key. Press Enter to go on, or type stop and press Enter.",
		"Which key shows the picture? Type its row and column, counted from the top left (for example 1 1), or none.",
		"Is the picture upright? Type y, n or o and press Enter.",
		"",
		"Step 6 of 6: the Stream Deck shows its logo again. Press Enter to go on, or type stop and press Enter.",
		"Is the logo back?",
		"Type y, n or o (something else) and press Enter.",
		"",
		"The report is saved as writetest-2026-12-03-2150.txt next to this program.",
		"",
		"Open the page to report it on GitHub? Type y or n and press Enter.",
		"The folder with the report is open. Drag the file into the box on the GitHub page, then press Submit.",
		"",
		"Press Enter to close.",
		"",
	}, "\n")
	if out != wantOut {
		t.Errorf("the window:\n%s\nwant:\n%s", out, wantOut)
	}

	wantPage := "https://github.com/Bananenbaas/commander/issues/new?body=Drag%20the%20report%20file%20here%3A%20writetest-2026-12-03-2150.txt&title=Write%20test%3A%20Elgato%20Stream%20Deck%20XL%20%280fd9%3A006c%29"
	if !slices.Equal(r.pages, []string{wantPage, "file " + path}) {
		t.Errorf("opened %q", r.pages)
	}
	q, _ := url.ParseQuery(strings.TrimPrefix(wantPage, testtool.IssuePage+"?"))
	if q.Get("title") != "Write test: Elgato Stream Deck XL (0fd9:006c)" || q.Get("body") != "Drag the report file here: writetest-2026-12-03-2150.txt" {
		t.Errorf("title %q, body %q", q.Get("title"), q.Get("body"))
	}

	wantReport := strings.Join([]string{
		"Commander write test dev",
		"Windows 10.0.26200",
		"Date 2026-12-03 21:50 +0000",
		"Device Elgato Stream Deck XL (0fd9:006c), release 0100",
		"",
		"The commands are as Elgato's HID documentation describes them (docs.elgato.com/streamdeck/hid: the General Reference and the Stream Deck XL page).",
		"Only the commands of a fixed list are sent. No serial number is read. Of a key picture only the header of each output report is shown.",
		"Nothing is sent while the Stream Deck software (StreamDeck.exe) runs: the program looks before every step.",
		"",
		"Collection: usage page 000c usage 0001, input 512, output 1024, feature 32 bytes; feature reports 03 04 05 06 07 08 0a, output reports 02, input reports 01",
		"",
		"Step 0: the reads of the device test (get feature reports), with the raw answer and the time each took",
		"feature report 05 answer 05 0c d1 d2 d3 d4 31 2e 30 31 2e 30 30 30 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 (0.0 ms)",
		"feature report 04 answer 04 0c d1 d2 d3 d4 30 2e 30 31 2e 30 30 37 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 (0.0 ms)",
		"feature report 07 answer 07 0c d1 d2 d3 d4 31 2e 30 30 2e 30 30 34 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 (0.0 ms)",
		"feature report 08 answer 08 04 08 60 00 60 00 00 04 58 02 18 01 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 (0.0 ms)",
		"feature report 0a answer 0a 04 58 02 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 (0.0 ms)",
		"feature report 06 refused, not sent: not on the write test's list",
		"  firmware (05): 1.01.000",
		"  firmware LD (04): 0.01.007",
		"  firmware AP1 (07): 1.00.004",
		"  layout (08): 4 rows, 8 columns, keys 96 x 96 pixels",
		"  sleep after (0a): 600 s",
		"  serial number: not read",
		"",
		"Step 1 of 6: the program waits for a key press and sends nothing",
		"Nothing is sent. Input reports are read for at most 20 seconds; of each the header and the 32 key bytes are shown.",
		"input report 01 00 20 00 01 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00",
		"Seen: key 1 (key index 0: row 1, column 1).",
		"",
		"Step 2 of 6: the brightness goes to 30 %",
		"Set Backlight Brightness, 30 %",
		"set feature report, 32 bytes: 03 08 1e 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00",
		"  taken by the device; a set feature report has no answer",
		"Question: Did the keys get darker?",
		"Answer: y",
		"",
		"Step 3 of 6: the brightness goes to 100 %",
		"Set Backlight Brightness, 100 %",
		"set feature report, 32 bytes: 03 08 64 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00",
		"  taken by the device; a set feature report has no answer",
		"Question: Are the keys bright again?",
		"Answer: y",
		"",
		"Step 4 of 6: a red picture with 1 goes to the top-left key",
		"Update Key Image, key index 0 (by the documentation row 1, column 1, counted from the top left)",
		fmt.Sprintf("The picture: red with a white 1, 96 x 96 pixels, a JPEG of %d bytes, turned 180 degrees before sending as the Stream Deck XL page asks, in %d output reports (chunks).", len(one), len(wantHeaders(0, len(one)))),
		outputLines(wantHeaders(0, len(one))),
		"An output report has no answer.",
		"Question: Which key shows the picture? (row and column, counted from the top left)",
		"Answer: row 1, column 1",
		"Question: Is the picture upright?",
		"Answer: y",
		"",
		"Step 5 of 6: a green picture with 32 goes to the bottom-right key",
		"Update Key Image, key index 31 (by the documentation row 4, column 8, counted from the top left)",
		fmt.Sprintf("The picture: green with a white 32, 96 x 96 pixels, a JPEG of %d bytes, turned 180 degrees before sending as the Stream Deck XL page asks, in %d output reports (chunks).", len(thirtyTwo), len(wantHeaders(31, len(thirtyTwo)))),
		outputLines(wantHeaders(31, len(thirtyTwo))),
		"An output report has no answer.",
		"Question: Which key shows the picture? (row and column, counted from the top left)",
		"Answer: row 4, column 8",
		"Question: Is the picture upright?",
		"Answer: y",
		"",
		"Step 6 of 6: the Stream Deck shows its logo again",
		"Show Logo",
		"set feature report, 32 bytes: 03 02 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00",
		"  taken by the device; a set feature report has no answer",
		"Question: Is the logo back?",
		"Answer: y",
		"",
	}, "\n")
	if report != wantReport {
		t.Errorf("the report:\n%s\nwant:\n%s", report, wantReport)
	}
	checkPrivate(t, report, one, thirtyTwo)
	checkPrivate(t, out, one, thirtyTwo)
}

// outputLines is the report's lines for output reports with these headers.
func outputLines(headers []string) string {
	var lines []string
	for _, h := range headers {
		b, _ := hex.DecodeString(h)
		lines = append(lines, fmt.Sprintf("output report, 1024 bytes, header % x: taken by the device", b))
	}
	return strings.Join(lines, "\n")
}

// checkPrivate checks that a text holds no serial number, no device path
// and none of a picture's bytes.
func checkPrivate(t *testing.T, s string, pictures ...[]byte) {
	t.Helper()
	low := strings.ToLower(s)
	for _, bad := range []string{"DECKSER1AL77", "44 45 43 4b", "deckserial55", "SERIAL4242", `\\?\`, "hid#", "4d1e55b2"} {
		if strings.Contains(low, strings.ToLower(bad)) {
			t.Errorf("%q appears", bad)
		}
	}
	for _, p := range pictures {
		// The start of a JPEG, as the report would write it.
		if strings.Contains(low, fmt.Sprintf("% x", p[:4])) {
			t.Error("bytes of a picture appear")
		}
	}
}

// wroteOnlyTheList checks every write a run made against the list of the
// design, written out here: the three feature reports, and output reports
// 02 07 to key 0 or key 31.
func wroteOnlyTheList(t *testing.T, f *fakeDeck) {
	t.Helper()
	for _, s := range f.sets {
		if h := hex.EncodeToString(s); h != setBrightness30 && h != setBrightness100 && h != setLogo {
			t.Errorf("set feature report %s: not on the list", h)
		}
	}
	for _, o := range f.outs {
		if len(o) != 1024 || o[0] != 0x02 || o[1] != 0x07 || (o[2] != 0 && o[2] != 31) {
			t.Errorf("output report % x: not on the list", o[:8])
		}
	}
	for _, g := range f.gets {
		if !slices.Contains([]byte{0x05, 0x04, 0x07, 0x08, 0x0a}, g[0]) {
			t.Errorf("get feature report %02x: not on the list", g[0])
		}
	}
}

// lastSet is the last feature report set, as hex; "" when none was.
func lastSet(f *fakeDeck) string {
	if len(f.sets) == 0 {
		return ""
	}
	return hex.EncodeToString(f.sets[len(f.sets)-1])
}

// logos counts the logo commands sent.
func logos(f *fakeDeck) int {
	n := 0
	for _, s := range f.sets {
		if hex.EncodeToString(s) == setLogo {
			n++
		}
	}
	return n
}

// TestStopAtEachPrompt types stop at every prompt of the test in turn:
// each time the logo command is the last thing sent, once, nothing follows
// it, and the window ends the test with the Stopped text.
func TestStopAtEachPrompt(t *testing.T) {
	// Every line of happy from the first step on is a prompt of a step.
	steps := happy[1 : len(happy)-2]
	for i := range steps {
		lines := append(slices.Clone(happy[:1+i]), "stop", "n", "")
		r := newRig(t)
		out, report, code := r.run(lines...)
		name := fmt.Sprintf("stop at prompt %d", i+1)
		if code != 0 {
			t.Errorf("%s: exit code %d", name, code)
		}
		if lastSet(r.deck) != setLogo || logos(r.deck) != 1 {
			t.Errorf("%s: %d logo commands, the last set %s", name, logos(r.deck), lastSet(r.deck))
		}
		if last := r.deck.calls[len(r.deck.calls)-1]; last != "set "+setLogo {
			t.Errorf("%s: the last call is %s", name, last)
		}
		wroteOnlyTheList(t, r.deck)
		want := "\n" + textStopped + "\n\n" + fmt.Sprintf(textDone, "writetest-2026-12-03-2150.txt") + "\n\n" + textAsk + "\n" + textEnd + "\n"
		if !strings.HasSuffix(out, want) {
			t.Errorf("%s: the window ends with:\n%s", name, out[max(0, len(out)-len(want)-80):])
		}
		if !strings.Contains(report, "The tester stopped the test here.\n") {
			t.Errorf("%s: the report does not say it:\n%s", name, report)
		}
		if !r.deck.closed {
			t.Errorf("%s: the Stream Deck was not closed", name)
		}
		// Between the two brightness steps the brightness goes back to
		// full just before the logo command, and nothing is left dim.
		if strings.Contains(report, "The brightness was left at 30 %") {
			t.Errorf("%s: the report says the brightness was left at 30 %%", name)
		}
		low, full := -1, -1
		for n, s := range r.deck.sets {
			switch hex.EncodeToString(s) {
			case hex.EncodeToString(streamdeck.BrightnessReport(streamdeck.BrightnessLow)):
				low = n
			case hex.EncodeToString(streamdeck.BrightnessReport(streamdeck.BrightnessFull)):
				full = n
			}
		}
		if low >= 0 && full < low {
			t.Errorf("%s: the brightness went to 30 %% and not back to 100 %%", name)
		}
		if low < 0 && full >= 0 {
			t.Errorf("%s: full brightness was sent without the 30 %% step", name)
		}
	}
}

// A stop at the last question comes after the logo command: it is not
// sent again.
func TestStopAfterTheLogo(t *testing.T) {
	r := newRig(t)
	out, _, _ := r.run(append(slices.Clone(happy[:len(happy)-3]), "stop", "n", "")...)
	if logos(r.deck) != 1 {
		t.Errorf("%d logo commands", logos(r.deck))
	}
	if !strings.Contains(out, textStopped) {
		t.Errorf("the window:\n%s", out)
	}
}

// Before the first step nothing is sent: n, stop and the end of the input
// open no device and save no report.
func TestStopAtTheStart(t *testing.T) {
	for _, lines := range [][]string{{"n", ""}, {"stop", ""}, {"x", "N", ""}, {}} {
		r := newRig(t)
		out, report, _ := r.run(lines...)
		if len(r.opened) != 0 || len(r.deck.calls) != 0 {
			t.Errorf("%q: opened %d, calls %v", lines, len(r.opened), r.deck.calls)
		}
		if report != "" {
			t.Errorf("%q: a report was saved", lines)
		}
		if !strings.HasSuffix(out, textNotStarted+"\n"+textEnd+"\n") || strings.Contains(out, textStopped) {
			t.Errorf("%q: the window:\n%s", lines, out)
		}
	}
}

// While Elgato's software runs nothing is opened and nothing is sent; the
// tester is asked to close it until it is gone.
func TestMakerSoftwareRunning(t *testing.T) {
	if !slices.Equal(procs.StreamDeck, []string{"StreamDeck.exe"}) {
		t.Errorf("the Stream Deck software is %q", procs.StreamDeck)
	}

	// At the start: running for two looks, then closed.
	r := newRig(t)
	r.running = []bool{true, true, false}
	lines := append([]string{"y", "", ""}, happy[1:]...)
	out, report, code := r.run(lines...)
	if code != 0 || strings.Count(out, textMakerRuns+"\n") != 2 {
		t.Errorf("exit code %d, the window:\n%s", code, out)
	}
	if !strings.Contains(report, "The Stream Deck software was running at the start") {
		t.Errorf("the report:\n%s", report)
	}
	if lastSet(r.deck) != setLogo {
		t.Error("the test did not go on after the software was closed")
	}

	// It never closes: nothing is opened, nothing is sent.
	r = newRig(t)
	r.running = slices.Repeat([]bool{true}, 50)
	out, report, _ = r.run("y", "", "", "")
	if len(r.opened) != 0 || len(r.deck.calls) != 0 || report != "" {
		t.Errorf("opened %d, calls %v, report %q", len(r.opened), r.deck.calls, report)
	}
	if strings.Count(out, textMakerRuns+"\n") != 4 {
		t.Errorf("the window:\n%s", out)
	}

	// It starts before step 2: the brightness is not sent until it is
	// closed. Looks: the start, step 1, then step 2 twice running.
	r = newRig(t)
	r.running = []bool{false, false, true, true, false}
	sets := -1
	check := r.sys.makerRuns
	r.sys.makerRuns = func() (bool, error) {
		runs, err := check()
		if runs && sets < 0 {
			sets = len(r.deck.sets) + len(r.deck.outs)
		}
		return runs, err
	}
	lines = append([]string{"y", "", "", "", ""}, happy[3:]...)
	out, report, _ = r.run(lines...)
	if sets != 0 || strings.Count(out, textMakerRuns+"\n") != 2 {
		t.Errorf("%d writes before the software was seen, the window:\n%s", sets, out)
	}
	if !strings.Contains(report, "Step 2 of 6: the brightness goes to 30 %\nThe Stream Deck software was running: nothing sent, the tester was asked to close it.\n") {
		t.Errorf("the report:\n%s", report)
	}
	if lastSet(r.deck) != setLogo || len(r.deck.sets) != 3 {
		t.Errorf("sets % x", r.deck.sets)
	}

	// It runs while the tester stops: the reset waits for it too, and stop
	// does not skip that.
	r = newRig(t)
	r.running = []bool{false, false, false, true, true, false}
	out, _, _ = r.run("y", "", "", "y", "stop", "stop", "", "n", "")
	if logos(r.deck) != 1 || strings.Count(out, textMakerRuns+"\n") != 2 || !strings.Contains(out, textStopped) {
		t.Errorf("%d logo commands, the window:\n%s", logos(r.deck), out)
	}

	// The running programs cannot be listed: nothing is sent.
	r = newRig(t)
	r.sys.makerRuns = func() (bool, error) { return false, errors.New("no list") }
	out, report, code = r.run("y", "")
	if code == 0 || len(r.opened) != 0 || report != "" || !strings.Contains(out, textNoProcs) {
		t.Errorf("exit code %d, opened %d, the window:\n%s", code, len(r.opened), out)
	}
}

// Without a key press step 1 says so after its 20 seconds, and the test
// goes on: step 1 is a control.
func TestNoKeyPress(t *testing.T) {
	r := newRig(t)
	// A release and a report that is no key report are not a press.
	r.deck.inputs = [][]byte{keyReport(), {0x01, 0x05, 0x00, 0x00}}
	out, report, code := r.run(happy...)
	if code != 0 || !strings.Contains(out, textPressKey+"\n"+textNoPress+"\n\nStep 2 of 6") || strings.Contains(out, "Seen") {
		t.Errorf("exit code %d, the window:\n%s", code, out)
	}
	for _, want := range []string{
		": no key pressed\n",
		"input report 01 05 00 00: not a key press report\n",
		textNoPress + "\n\nStep 2 of 6",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("the report lacks %q:\n%s", want, report)
		}
	}
	if lastSet(r.deck) != setLogo || len(r.deck.sets) != 3 {
		t.Errorf("sets % x", r.deck.sets)
	}
	// Step 1 sent nothing: the reads, then only flush and reads.
	if got := r.deck.calls[5:9]; !slices.Equal(got, []string{"flush", "read", "read", "read"}) {
		t.Errorf("step 1 did %v", got)
	}
}

// Another key than the first is named by its number from 1.
func TestOtherKeySeen(t *testing.T) {
	r := newRig(t)
	r.deck.inputs = [][]byte{keyReport(31, 7)}
	out, report, _ := r.run(happy...)
	if !strings.Contains(out, "Seen: key 8.\n") {
		t.Errorf("the window:\n%s", out)
	}
	if !strings.Contains(report, "Seen: key 8 (key index 7: row 1, column 8).\nSeen: key 32 (key index 31: row 4, column 8).\n") {
		t.Errorf("the report:\n%s", report)
	}
}

// A write the device does not take ends the test: the report says so, the
// logo command is tried once, and nothing else follows.
func TestFailedWrite(t *testing.T) {
	// The brightness of step 2 fails.
	r := newRig(t)
	r.deck.failSet = []byte{0x03, 0x08}
	out, report, code := r.run("y", "", "", "n", "")
	if code != 0 || !strings.Contains(out, "\n"+textFailed+"\n\n"+fmt.Sprintf(textDone, "writetest-2026-12-03-2150.txt")) || strings.Contains(out, textStopped) {
		t.Errorf("exit code %d, the window:\n%s", code, out)
	}
	if got := r.deck.calls[7:]; !slices.Equal(got, []string{"set " + setBrightness30, "set " + setLogo}) {
		t.Errorf("after step 1: %v", got)
	}
	for _, want := range []string{
		"\n  error: the device took no feature report\n",
		"The test ends here: the Stream Deck did not take the command or stopped answering.\n\nReset: Show Logo\nset feature report, 32 bytes: 03 02 00",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("the report lacks %q:\n%s", want, report)
		}
	}
	if strings.Contains(out, askDarker) || strings.Contains(report, "Question") {
		t.Error("a question was asked after the failed write")
	}

	// The second output report of step 4 fails: the upload stops there.
	r = newRig(t)
	one, _, _ := streamdeck.KeyPictures()
	if len(wantHeaders(0, len(one))) < 2 {
		t.Fatal("the picture fits one chunk: this case needs two")
	}
	r.deck.failOut = 2
	out, report, _ = r.run(happy[:7]...)
	if len(r.deck.outs) != 2 || lastSet(r.deck) != setLogo || logos(r.deck) != 1 {
		t.Errorf("%d output reports, sets % x", len(r.deck.outs), r.deck.sets)
	}
	if !strings.Contains(out, textFailed) || !strings.Contains(report, ": error: the device took no output report\n") {
		t.Errorf("the window:\n%s\nthe report:\n%s", out, report)
	}

	// The logo command of step 6 fails: it is not tried again.
	r = newRig(t)
	r.deck.failSet = []byte{0x03, 0x02}
	out, _, _ = r.run(happy...)
	if logos(r.deck) != 1 || !strings.Contains(out, textFailed) {
		t.Errorf("%d logo commands, the window:\n%s", logos(r.deck), out)
	}

	// The tester stops and the logo command fails: no Stopped text.
	r = newRig(t)
	r.deck.failSet = []byte{0x03, 0x02}
	out, _, _ = r.run("y", "stop", "n", "")
	if logos(r.deck) != 1 || !strings.Contains(out, textFailed) || strings.Contains(out, textStopped) {
		t.Errorf("%d logo commands, the window:\n%s", logos(r.deck), out)
	}

	// The device stops answering while step 1 listens.
	r = newRig(t)
	r.deck.inputs = nil
	r.deck.readErr = errors.New("the device is gone")
	out, report, _ = r.run("y", "", "n", "")
	if !strings.Contains(out, textFailed) || !strings.Contains(report, "input report: error: the device is gone\n") || logos(r.deck) != 1 {
		t.Errorf("the window:\n%s\nthe report:\n%s", out, report)
	}
}

// A Stream Deck that answers none of the reads gets nothing else.
func TestNoAnswer(t *testing.T) {
	r := newRig(t)
	r.deck.answers = nil
	out, report, code := r.run("y", "n", "")
	if code != 0 || !strings.Contains(out, "\n"+textNoAnswer+"\n") || strings.Contains(out, "Step 1") {
		t.Errorf("exit code %d, the window:\n%s", code, out)
	}
	if len(r.deck.sets)+len(r.deck.outs) != 0 || len(r.deck.gets) != 5 || !r.deck.closed {
		t.Errorf("calls %v", r.deck.calls)
	}
	if !strings.Contains(report, "The Stream Deck answered none of the reads: the test stops, nothing was changed.\n") {
		t.Errorf("the report:\n%s", report)
	}

	// It cannot be opened: the error goes into the report without the path.
	r = newRig(t)
	r.sys.open = func(c device.HIDCollection) (deck, error) {
		return nil, fmt.Errorf("open %s: access denied", c.Path)
	}
	out, report, _ = r.run("y", "n", "")
	if !strings.Contains(out, textNoAnswer) || !strings.Contains(report, "The collection could not be opened: open (device path left out) access denied\n") {
		t.Errorf("the window:\n%s\nthe report:\n%s", out, report)
	}
	checkPrivate(t, report)
}

// A Stream Deck that is not as the documentation describes it gets nothing
// written: another layout, other report lengths, no reads listed.
func TestNotAsDocumented(t *testing.T) {
	r := newRig(t)
	r.deck.answers[0x08] = []byte{0x08, 0x03, 0x05, 0x48, 0x00, 0x48, 0x00}
	out, report, _ := r.run("y", "n", "")
	if !strings.Contains(out, textUnexpected) || len(r.deck.sets)+len(r.deck.outs) != 0 {
		t.Errorf("calls %v, the window:\n%s", r.deck.calls, out)
	}
	if !strings.Contains(report, "layout (08): 3 rows, 5 columns, keys 72 x 72 pixels") || !strings.Contains(report, "The documentation gives 4 rows, 8 columns and keys of 96 x 96 pixels") {
		t.Errorf("the report:\n%s", report)
	}

	for _, change := range []func(c *device.HIDCollection){
		func(c *device.HIDCollection) { c.OutputLen = 64 },
		func(c *device.HIDCollection) { c.InputLen = 17 },
		func(c *device.HIDCollection) { c.FeatureLen = 64 },
		func(c *device.HIDCollection) { c.Caps = c.Caps[:2] },
	} {
		r = newRig(t)
		cs := deckCollections()
		change(&cs[1])
		r.sys.list = func() ([]device.HIDCollection, error) { return cs, nil }
		out, report, _ = r.run("y", "n", "")
		if !strings.Contains(out, textUnexpected) || len(r.opened) != 0 || len(r.deck.calls) != 0 {
			t.Errorf("opened %d, calls %v, the window:\n%s", len(r.opened), r.deck.calls, out)
		}
		if !strings.Contains(report, "nothing sent.\n") {
			t.Errorf("the report:\n%s", report)
		}
	}
}

// Only the Stream Deck XL is tested: without one nothing is opened.
func TestNoStreamDeck(t *testing.T) {
	r := newRig(t)
	cs := deckCollections()
	cs[1].Product = 0x0080 // another Elgato product
	r.sys.list = func() ([]device.HIDCollection, error) { return cs, nil }
	out, report, code := r.run("y", "")
	if code != 1 || len(r.opened) != 0 || report != "" || !strings.HasSuffix(out, textNoDeck+"\n"+textEnd+"\n") {
		t.Errorf("exit code %d, opened %d, the window:\n%s", code, len(r.opened), out)
	}
}

// The answers go into the report with their questions: none for a key, a
// few words after o, and a wrong answer asks again.
func TestAnswers(t *testing.T) {
	r := newRig(t)
	long := strings.Repeat("a", 250)
	out, report, _ := r.run(
		"Y",
		"go", "", // not Enter: asked again
		"", "maybe", "N",
		"", "o", "they \x1b[31mflicker\x07 a bit",
		"", "0 1", "5 1", "1 9", "one", "none",
		"", "2, 3", "o", long,
		"", "o", "",
		"n", "",
	)
	for _, want := range []string{
		"Question: Did the keys get darker?\nAnswer: n\n",
		"Question: Are the keys bright again?\nAnswer: o (something else), in the tester's words: they [31mflicker a bit\n",
		"Question: Which key shows the picture? (row and column, counted from the top left)\nAnswer: none\n\nStep 5",
		"Answer: row 2, column 3\nQuestion: Is the picture upright?\nAnswer: o (something else), in the tester's words: " + strings.Repeat("a", 200) + "\n",
		"Question: Is the logo back?\nAnswer: o (something else), in the tester's words: (nothing typed)\n",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("the report lacks %q:\n%s", want, report)
		}
	}
	if strings.Contains(report, strings.Repeat("a", 201)) || strings.ContainsAny(report, "\x1b\x07") {
		t.Error("the tester's words are not cut or cleaned")
	}
	for text, n := range map[string]int{
		"Step 1 of 6": 2,
		textAnswers:   4, // step 2 twice, steps 3 and 6
		textDescribe:  3,
		textWhichKey:  6, // step 4 five times, step 5
		textUpright:   1,
	} {
		if got := strings.Count(out, text); got != n {
			t.Errorf("%q shown %d times, want %d", text, got, n)
		}
	}
}

func TestFreeText(t *testing.T) {
	for in, want := range map[string]string{
		"  darker, yes  ":             "darker, yes",
		"line\tone\x00\x7f":           "lineone",
		"caf\u00e9 \xff ok":           "caf\u00e9  ok",
		"":                            "(nothing typed)",
		strings.Repeat("\u00e9", 300): strings.Repeat("\u00e9", 200),
	} {
		if got := freeText(in); got != want {
			t.Errorf("freeText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseKey(t *testing.T) {
	for in, want := range map[string][2]int{
		"1 1": {1, 1}, "4 8": {4, 8}, " 2,5 ": {2, 5}, "3  7": {3, 7},
	} {
		if row, column, ok := streamdeck.ParseKey(in); !ok || row != want[0] || column != want[1] {
			t.Errorf("streamdeck.ParseKey(%q) = %d, %d, %v", in, row, column, ok)
		}
	}
	for _, in := range []string{"", "1", "1 2 3", "0 1", "5 1", "1 0", "1 9", "a b", "01 1", "+1 1", "1.0 1", "-1 2"} {
		if _, _, ok := streamdeck.ParseKey(in); ok {
			t.Errorf("streamdeck.ParseKey(%q) is taken", in)
		}
	}
}

// A report that cannot be saved is shown in the window.
func TestCouldNotSave(t *testing.T) {
	r := newRig(t)
	r.sys.dir = filepath.Join(r.sys.dir, "missing")
	out, _, code := r.run(happy...)
	if code != 1 || !strings.Contains(out, "Commander write test dev\n") || !strings.Contains(out, textNotSaved) || len(r.pages) != 0 {
		t.Errorf("exit code %d, the window:\n%s", code, out)
	}
}

// Nothing opens: the address and the path are shown instead.
func TestNothingOpens(t *testing.T) {
	r := newRig(t)
	r.sys.openURL = func(string) error { return errors.New("no browser") }
	r.sys.showFile = func(string) error { return errors.New("no explorer") }
	out, _, _ := r.run(happy...)
	path := filepath.Join(r.sys.dir, "writetest-2026-12-03-2150.txt")
	want := textAsk + "\n" + issueURL("writetest-2026-12-03-2150.txt") + "\n" + path + "\n\n" + textEnd + "\n"
	if !strings.HasSuffix(out, want) || strings.Contains(out, textShown) {
		t.Errorf("the window:\n%s", out)
	}
}
