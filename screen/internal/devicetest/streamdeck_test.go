// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/streamdeck"
)

var deckSets = map[string]string{
	"dim":  "03081e" + strings.Repeat("00", 29),
	"full": "030864" + strings.Repeat("00", 29),
	"logo": "0302" + strings.Repeat("00", 30),
}

func deckCollections(ids ...byte) []device.HIDCollection {
	c := device.HIDCollection{
		Path: `\\?\hid#vid_0fd9&pid_006c#7&SECRETSERIAL&0&0000#{guid}`, Vendor: 0x0fd9, Product: 0x006c, Release: 0x0100, Name: "Stream Deck XL",
		Interface: -1, Number: -1, UsagePage: 0x0c, Usage: 1, InputLen: 512, OutputLen: 1024, FeatureLen: 32,
		Caps: []device.HIDCap{
			{Kind: device.InputReport, ReportID: 1, Button: true, UsagePage: 9, UsageMin: 1, UsageMax: 32},
			{Kind: device.OutputReport, ReportID: 2, UsagePage: 0xff, UsageMin: 2, UsageMax: 2, BitSize: 8, Count: 1023},
		},
	}
	for _, id := range ids {
		c.Caps = append(c.Caps, device.HIDCap{Kind: device.FeatureReport, ReportID: id, UsagePage: 0xff, UsageMin: uint16(id), UsageMax: uint16(id), BitSize: 8, Count: 31})
	}
	return []device.HIDCollection{c}
}

func deckKeys(pressed ...int) []byte {
	r := make([]byte, 512)
	r[0], r[2] = 1, 32
	for _, k := range pressed {
		r[4+k] = 1
	}
	return r
}

func deckAnswer(f *Fake, id byte, answer []byte) {
	for i := range f.reads {
		if f.reads[i].Answer.Bytes[0] == id {
			f.reads[i].Example = answer
		}
	}
}

func deckBench(t *testing.T) *bench {
	b := newBench(t, deviceOf(t, 0x0fd9, 0x006c))
	b.cs = deckCollections(3, 4, 5, 6, 7, 8, 0x0a)
	b.setup = func(f *Fake) {
		f.Queue = [][]byte{deckKeys(), deckKeys(0), deckKeys(0)}
		deckAnswer(f, 5, append([]byte{5, 12, 0xd1, 0xd2, 0xd3, 0xd4}, "1.01.000"...))
		deckAnswer(f, 8, []byte{8, 4, 8, 96, 0, 96, 0, 0, 4, 0x58, 2, 0x18, 1})
		deckAnswer(f, 0x0a, []byte{0x0a, 4, 0x58, 2})
	}
	return b
}

func uploadOf(t *testing.T, key byte) (reports [][]byte) {
	t.Helper()
	one, thirtyTwo, err := streamdeck.KeyPictures()
	if err != nil {
		t.Fatal(err)
	}
	left := one
	if key == 31 {
		left = thirtyTwo
	}
	for n := 0; len(left) > 0; n++ {
		size, last := min(len(left), 1016), byte(0)
		if size == len(left) {
			last = 1
		}
		r := append([]byte{2, 7, key, last, byte(size), byte(size >> 8), byte(n), 0}, left[:size]...)
		reports = append(reports, append(r, make([]byte, 1024-len(r))...))
		left = left[size:]
	}
	return reports
}

func deckSent(t *testing.T, f *Fake) string {
	t.Helper()
	var out []string
	pictures := map[string][][]byte{"one": uploadOf(t, 0), "thirty-two": uploadOf(t, 31)}
	for i := 0; i < len(f.Sent); i++ {
		found := ""
		for name, s := range deckSets {
			if hex.EncodeToString(f.Sent[i]) == s {
				found = name
			}
		}
		for name, p := range pictures {
			if i+len(p) <= len(f.Sent) && slices.EqualFunc(f.Sent[i:i+len(p)], p, bytes.Equal) {
				found = name
				i += len(p) - 1
			}
		}
		if found == "" {
			t.Fatalf("report %d isn't on the list: % x", i+1, f.Sent[i])
		}
		out = append(out, found)
	}
	return strings.Join(out, " ")
}

var deckHappy = []string{"", "", "y", "", "y", "", "1 1", "y", "", "4 8", "y", "", "y"}

func TestTheStreamDeck(t *testing.T) {
	b := deckBench(t)
	b.press("1", "").press(deckHappy...).press("n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if got := deckSent(t, b.fakes[0]); got != "dim full one thirty-two logo" {
		t.Errorf("sent %q", got)
	}
	if n := b.fakes[0].Reads; n != 5+3 {
		t.Errorf("%d reports read, want 5 answers and 3 key reports", n)
	}
	wants(t, "screen", b.out.String(),
		"1. Elgato Stream Deck XL (0fd9:006c): "+textDeckDoes,
		"Up to 6 steps, about 2 minutes.", textDeckIntro,
		"Step 1 of 6: the test waits for a key press and sends nothing. Press Enter to continue, or type stop and press Enter.\n",
		"Press the top-left key of the Stream Deck. Hold it for 2 seconds, then let go.\n", "Seen: key 1.\n",
		"Step 2 of 6: the brightness goes to 30%. Press Enter to continue, or type stop and press Enter.\n",
		"Did the keys get darker?\nType y for yes, n for no, or o for something else, and press Enter.\n",
		"Step 3 of 6: the brightness goes to 100%.", "Are the keys bright again?\n",
		"Step 4 of 6: the top-left key shows a red picture with the number 1.",
		"Which key shows the picture? Type its row and column, counted from the top left (for example 1 1), or type none, and press Enter.\n",
		"Is the picture upright?\nType y for yes, n for no, or o for something else, and press Enter.\n",
		"Step 5 of 6: the bottom-right key shows a green picture with the number 32.",
		"Step 6 of 6: the Stream Deck shows its logo again.", "Is the logo back?\n", textDeckBack)
	if strings.Contains(b.out.String(), textDeckLogo) {
		t.Error("the logo was brought back twice")
	}
	wants(t, "report", b.report.String(),
		"read feature report 05 0c + 4 bytes left out + 31 2e 30 31 2e 30 30 30 + 18 x 00\nfirmware (05): 1.01.000\n",
		"layout (08): 4 rows, 8 columns, keys 96 x 96 pixels\n", "sleep after (0a): 600 s\n",
		"read input report 01 00 20 00 01 + 507 x 00\n", "Seen: key 1 (row 1, column 1)\n",
		"sent feature report 03 08 1e + 29 x 00\n", "sent feature report 03 02 + 30 x 00\n",
		"sent output report 02 07 00 00 f8 03 00 00 + 1016 more bytes\n", "96 x 96 pixels", "turned 180 degrees before sending, for key index 31.\n",
		" Question: Did the keys get darker?\n", " Answer: y\n", " Answer: row 4, column 8\n",
		"Results by step\nElgato Stream Deck XL (0fd9:006c):\n"+
			"  the test waits for a key press and sends nothing: key 1\n"+
			"  the brightness goes to 30%: y\n  the brightness goes to 100%: y\n"+
			"  the top-left key shows a red picture with the number 1: row 1, column 1; upright: y; key 1\n"+
			"  the bottom-right key shows a green picture with the number 32: row 4, column 8; upright: y\n"+
			"  the Stream Deck shows its logo again: y\n")
	if strings.Contains(b.report.String(), "ff d8") {
		t.Error("the report has the bytes of a picture")
	}
}

func TestStoppingTheStreamDeckAnywhere(t *testing.T) {
	sent := []string{"", "", "dim full logo", "dim full logo", "dim full logo", "dim full logo", "dim full one logo", "dim full one logo",
		"dim full one logo", "dim full one thirty-two logo", "dim full one thirty-two logo", "dim full one thirty-two logo"}
	for n, want := range sent {
		b := deckBench(t)
		b.press("1", "").press(deckHappy[:n]...).press("stop", "n", "")
		if code := b.run(); code != 1 {
			t.Errorf("after %d keys: code %d", n, code)
		}
		if got := deckSent(t, b.fakes[0]); got != want {
			t.Errorf("after %d keys: sent %q, want %q", n, got, want)
		}
		if want == "" {
			wants(t, "screen", b.out.String(), textStopped, textNothingShown)
			continue
		}
		wants(t, "screen", b.out.String(), textStopped, "The Stream Deck shows its logo again.\n", textDeckBack)
	}
}

func TestAnswersAboutTheStreamDeck(t *testing.T) {
	b := deckBench(t)
	b.setup = func(f *Fake) { f.Queue = nil }
	b.press("1", "", "", "", "x", "o", "only the top row", "", "N", "", "9 9", "None", "", "1,8", "o", "it is mirrored", "", "n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	wants(t, "screen", b.out.String(), "No key report came in within 20 seconds.\n")
	wants(t, "report", b.report.String(),
		" No key report came in within 20 seconds.\n", "sends nothing: no key report\n",
		"  the brightness goes to 30%: something else: only the top row\n  the brightness goes to 100%: n\n",
		"  the top-left key shows a red picture with the number 1: none; no key report\n",
		"  the bottom-right key shows a green picture with the number 32: row 1, column 8; upright: something else: it is mirrored\n",
		"  the Stream Deck shows its logo again: n\n")
}

func TestListeningEnds(t *testing.T) {
	d := deviceOf(t, 0x0fd9, 0x006c)
	o := openGate(t, d, nil)
	l := *d.Zones[0].Guide.Listen
	if l.Wait != 20*time.Second {
		t.Errorf("listens for %v", l.Wait)
	}
	o.f.Queue = slices.Repeat([][]byte{deckKeys()}, 1000)
	if b, err := o.g.hear(l); b != nil || err != nil || o.f.Reads != hearMax {
		t.Errorf("% x, %v after %d reports", b, err, o.f.Reads)
	}
	if len(o.f.Sent) != 0 {
		t.Errorf("sent % x", o.f.Sent)
	}
	o.f.Queue = [][]byte{{1, 3, 32, 0, 1}, deckKeys(31)}
	if b, err := o.g.hear(l); err != nil || !bytes.Equal(b, deckKeys(31)) {
		t.Errorf("% x, %v", b, err)
	}
	blocked := errors.New("blocked")
	o.g.hooks.guard = func() error { return blocked }
	if _, err := o.g.hear(l); !errors.Is(err, blocked) {
		t.Errorf("while blocked: %v", err)
	}
	o.g.close()
	if _, err := o.g.hear(l); !errors.Is(err, errClosed) {
		t.Errorf("after closing: %v", err)
	}
}

func TestTheStreamDeckSoftwareBlocks(t *testing.T) {
	d := deviceOf(t, 0x0fd9, 0x006c)
	if got := programsIn(procs.StreamDeck, d.Programs); len(got) != 1 || len(procs.StreamDeck) != 1 {
		t.Errorf("%q", got)
	}
	b := deckBench(t)
	b.running = []string{"OpenRGB.exe"}
	b.press("1", "", "s", "", "s", "n", "")
	if b.run(); b.opened != 0 {
		t.Error("opened next to another lighting program")
	}
	wants(t, "screen", b.out.String(), "Back to the Elgato Stream Deck XL. Its test isn't finished yet.\n")
	b = deckBench(t)
	b.press("1", "").press(deckHappy[:3]...)
	b.then(key2{after: 3 * time.Second, do: func() { b.running = []string{"StreamDeck.exe"} }})
	b.press("").then(key2{after: time.Second, do: func() { b.running = nil }})
	b.press("", "y").press(deckHappy[5:]...).press("n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if a, c := deckSent(t, b.fakes[0]), deckSent(t, b.fakes[1]); a != "dim" || c != "full one thirty-two logo" {
		t.Errorf("sent %q, then %q", a, c)
	}
	wants(t, "screen", b.out.String(), "Still running: Stream Deck software. Close it, and also quit it from the system tray. Then press Enter.\n")
}

func TestAStreamDeckThatIsNotAsDocumented(t *testing.T) {
	for name, setup := range map[string]func(*Fake){
		"no answers":     func(f *Fake) { f.OnGet = func([]byte) error { return errors.New("no answer") } },
		"another layout": func(f *Fake) { deckAnswer(f, 8, []byte{8, 3, 5, 72, 0, 72, 0}) },
	} {
		b := deckBench(t)
		b.setup = setup
		b.press("1", "", "n", "")
		if code := b.run(); code != 0 {
			t.Errorf("%s: code %d", name, code)
		}
		if len(b.fakes[0].Sent) != 0 {
			t.Errorf("%s: sent % x", name, b.fakes[0].Sent)
		}
		wants(t, name, b.out.String(), "The Elgato Stream Deck XL didn't answer as expected", textNothingShown)
	}
	b := deckBench(t)
	b.cs = deckCollections(3, 5)
	b.press("1", "").press(deckHappy...).press("n", "")
	if code := b.run(); code != 0 || b.fakes[0].Reads != 1+3 {
		t.Errorf("code %d, %d reports read", code, b.fakes[0].Reads)
	}
	wants(t, "report", b.report.String(), "Read: layout (08)\n"+textNotOfferedRead+"\n")
	for name, change := range map[string]func(*device.HIDCollection){
		"short pictures": func(c *device.HIDCollection) { c.OutputLen = 512 },
		"short keys":     func(c *device.HIDCollection) { c.InputLen = 35 },
		"other features": func(c *device.HIDCollection) { c.FeatureLen = 33 },
		"no setter":      func(c *device.HIDCollection) { *c = deckCollections(5)[0] },
		"no reads":       func(c *device.HIDCollection) { *c = deckCollections(3, 6)[0] },
	} {
		b := deckBench(t)
		change(&b.cs[0])
		if j := b.sys.jobsFrom(b.cs); len(j) != 1 || j[0].color {
			t.Errorf("%s: %+v", name, j[0])
		}
	}
}

func TestAPictureTheStreamDeckDoesNotTake(t *testing.T) {
	b := deckBench(t)
	setup := b.setup
	b.setup = func(f *Fake) {
		setup(f)
		f.OnSend = func(r []byte) error {
			if r[0] == 2 && r[2] == 0 && r[6] == 1 {
				return errors.New("refused")
			}
			return nil
		}
	}
	b.press("1", "").press(deckHappy[:6]...).press("").press(deckHappy[8:]...).press("n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	wants(t, "screen", b.out.String(), "The Elgato Stream Deck XL didn't accept that command. The test will connect to it again", "The Elgato Stream Deck XL didn't accept that command, so the test skips this part.")
	wants(t, "report", b.report.String(), "  the top-left key shows a red picture with the number 1: "+textCommandNotTaken+"\n", "  the Stream Deck shows its logo again: y\n")
}

func TestStreamDeckReportsThatAreNeverSent(t *testing.T) {
	d := deviceOf(t, 0x0fd9, 0x006c)
	o := openGate(t, d, nil)
	refused := func(kind device.ReportKind, b []byte) {
		t.Helper()
		if err := o.g.send(Packet{Kind: kind, Bytes: b}); !errors.Is(err, ErrRefused) {
			t.Fatalf("%s report % x: %v", kind, b[:min(len(b), 9)], err)
		}
	}
	feature := func(b ...byte) { refused(device.FeatureReport, b) }
	chunk, last := uploadOf(t, 0)[0], uploadOf(t, 31)
	for id := range 256 {
		for command := range 256 {
			if id != 3 || command != 2 {
				feature(byte(id), byte(command))
			}
			refused(device.OutputReport, []byte{byte(id), byte(command)})
			if id != 2 || command != 7 {
				r := bytes.Clone(chunk)
				r[0], r[1] = byte(id), byte(command)
				refused(device.OutputReport, r)
			}
		}
	}
	for v := range 256 {
		if v != 30 && v != 100 {
			feature(3, 8, byte(v))
		}
		for key, r := range map[int][]byte{0: chunk, 31: last[len(last)-1]} {
			if other := bytes.Clone(r); v != key {
				other[2] = byte(v)
				refused(device.OutputReport, other)
			}
		}
	}
	feature(3, 0x0d, 0x58, 2)
	feature(3, 5, 0xff)
	feature(3, 6, 0, 0xff)
	feature(3, 0x13, 0)
	feature(3, 2, 1)
	feature(3, 8, 30, 1)
	feature(append(make([]byte, 32), 1)...)
	other := bytes.Clone(chunk)
	other[28] ^= 0xff
	refused(device.OutputReport, other)
	if len(o.f.Sent) != 0 {
		t.Errorf("%d reports sent", len(o.f.Sent))
	}
	for id := range 256 {
		before := o.f.Reads
		_, err := o.g.read(Read{Answer: Packet{Kind: device.FeatureReport, Bytes: []byte{byte(id)}}})
		if want := slices.Contains([]byte{5, 4, 7, 8, 10}, byte(id)); want != (err == nil) || want != (o.f.Reads == before+1) {
			t.Errorf("feature report %02x: %v", id, err)
		}
	}
	for _, named := range [][]byte{{3, 0x0d}, {3, 5}, {3, 6}, {3, 0x13}, {6}} {
		if !slices.ContainsFunc(d.Never, func(f Forbidden) bool {
			return f.Kind == device.FeatureReport && slices.Equal(f.Prefix, named)
		}) {
			t.Errorf("% x isn't named as never sent", named)
		}
	}
	for _, named := range [][]byte{{2, 8}, {2, 0x0d}} {
		if !slices.ContainsFunc(d.Never, func(f Forbidden) bool {
			return f.Kind == device.OutputReport && slices.Equal(f.Prefix, named)
		}) {
			t.Errorf("% x isn't named as never sent", named)
		}
	}
}

func TestAnswersFromBeforeAReopenDoNotCount(t *testing.T) {
	b := deckBench(t)
	setup := b.setup
	b.setup = func(f *Fake) {
		setup(f)
		if len(b.fakes) > 0 {
			f.OnGet = func([]byte) error { return errors.New("no answer") }
			return
		}
		f.OnSend = func([]byte) error { return errors.New("refused") }
	}
	b.press("1", "").press(deckHappy[:2]...).press("", "n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d\n%s", code, b.out.String())
	}
	if len(b.fakes) != 2 {
		t.Fatalf("opened %d times", len(b.fakes))
	}
	if got := deckSent(t, b.fakes[1]); got != "logo" {
		t.Errorf("sent %q after the reads failed, want only the way back", got)
	}
	wants(t, "screen", b.out.String(), "The Elgato Stream Deck XL didn't answer as expected")
}

func TestTwoDeckPresses(t *testing.T) {
	b := deckBench(t)
	getTime := b.sys.Now
	var count int
	b.sys.Now = func() time.Time {
		if len(b.fakes) > 0 && count != b.fakes[0].Reads {
			count = b.fakes[0].Reads
			b.now = b.now.Add(150 * time.Millisecond)
		}
		return getTime()
	}
	tail := deckKeys()
	tail[511] = 0xab
	b.setup = func(f *Fake) {
		f.Queue = [][]byte{deckKeys(), tail, deckKeys(), tail, {1, 3, 32, 0, 1}}
	}
	b.press("1", "").press(deckHappy[:7]...).then(key2{text: "y", after: 3 * time.Second, do: func() {
		b.fakes[0].Queue = [][]byte{deckKeys(0)}
	}}).press(deckHappy[8:]...).press("n", "")
	if b.run() != 0 {
		t.Fatal(b.out.String())
	}
	s := b.report.String()
	wants(t, "report", s, "01 00 20 + 509 x 00", "2 times at", "00 00 00 + 476 bytes left out", "One or more bytes after the keys were nonzero.", "Only a release came in.", "Seen: key 1", "Input report 2 came in 2 times", "Press the top-left key again.")
	top, _, _ := strings.Cut(s, "Chosen:")
	wants(t, "summary", top, "First try: only a release.", "After the first picture: key 1.")
	var first, second string
	for line := range strings.SplitSeq(s, "\n") {
		if strings.HasPrefix(line, "Input report 1 came in 2 times at ") {
			first, second, _ = strings.Cut(strings.TrimPrefix(line, "Input report 1 came in 2 times at "), ", ")
		}
	}
	a, errA := time.Parse(clockForm, first)
	c, errC := time.Parse(clockForm, strings.TrimSuffix(second, "."))
	if errA != nil || errC != nil || c.Sub(a) != 300*time.Millisecond {
		t.Errorf("times %q %q", first, second)
	}
	if strings.Count(s, "read input report") != 3 || strings.Count(s, "Input report 1 came in 2 times") != 1 || strings.Contains(s, "01 03 20") || strings.Count(b.out.String(), "Hold it for 2 seconds, then let go.") != 2 {
		t.Error(s)
	}
}
