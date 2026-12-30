// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

type key2 struct {
	text  string
	after time.Duration
	do    func()
}

type bench struct {
	t       *testing.T
	now     time.Time
	keys    []key2
	out     bytes.Buffer
	report  *reportFile
	name    string
	running []string
	cs      []device.HIDCollection
	fakes   []*Fake
	early   []*Fake
	setup   func(*Fake)
	opened  int
	urls    []string
	sys     System

	lighting    WindowsLighting
	lightingErr error
	asked       []string
	held        time.Duration
}

func newBench(t *testing.T, devs ...Device) *bench {
	b := &bench{t: t, now: time.Date(2026, 12, 24, 15, 4, 5, 678e6, time.UTC), report: &reportFile{}, running: []string{"explorer.exe"}}
	for i, d := range devs {
		c := d.Example
		c.Path = fmt.Sprintf(`\\?\hid#vid_1234#%d&SECRETSERIAL#{guid}`, i)
		b.cs = append(b.cs, c)
	}
	b.sys = System{
		Version: "v9", Windows: "Windows 10.0.1", Board: "TEST BOARD PRO", Personal: []string{"Jane", "JANE-PC"},
		Devices:  devs,
		In:       b,
		Out:      &b.out,
		List:     func() ([]device.HIDCollection, error) { return slices.Clone(b.cs), nil },
		Programs: func() ([]string, error) { return b.running, nil },
		WindowsLighting: func(path string) (WindowsLighting, error) {
			b.asked = append(b.asked, path)
			return b.lighting, b.lightingErr
		},
		Open: func(c device.HIDCollection, _ Use) (Handle, error) {
			ahead := !strings.Contains(b.out.String(), "\nNext: the ")
			if !ahead {
				b.opened++
			}
			for _, d := range slices.Concat(devs, watched(devs)) {
				if d.takes(c) {
					f := NewFake(d, c)
					if b.setup != nil {
						b.setup(f)
					}
					if ahead {
						b.early = append(b.early, f)
					} else {
						b.fakes = append(b.fakes, f)
					}
					return f, nil
				}
			}
			return nil, errors.New("no such device")
		},
		Report:     func(name string) (ReportFile, error) { b.name = name; return b.report, nil },
		OpenURL:    func(a string) error { b.urls = append(b.urls, a); return nil },
		ShowReport: func(string) error { return nil },
		Now:        func() time.Time { return b.now },
		Sleep:      func(d time.Duration) { b.now = b.now.Add(d) },
		Hold:       func(d time.Duration) { b.held += d },
	}
	return b
}

func (b *bench) Next(ctx context.Context, wait time.Duration) (Line, error) {
	if len(b.keys) == 0 || ctx.Err() != nil {
		return Line{}, errStopped
	}
	k := b.keys[0]
	if wait > 0 && k.after > wait {
		b.now = b.now.Add(wait)
		b.keys[0].after -= wait
		return Line{}, errQuiet
	}
	b.keys = b.keys[1:]
	b.now = b.now.Add(k.after)
	if k.do != nil {
		k.do()
	}
	return Line{Text: k.text, At: b.now}, nil
}

func (b *bench) press(texts ...string) *bench {
	for _, s := range texts {
		b.keys = append(b.keys, key2{text: s, after: 3 * time.Second})
	}
	return b
}

func (b *bench) then(k key2) *bench {
	b.keys = append(b.keys, k)
	return b
}

func (b *bench) run() int {
	b.t.Helper()
	code := Run(context.Background(), b.sys)
	if !b.report.closed {
		b.t.Error("the report wasn't closed")
	}
	for i, f := range slices.Concat(b.early, b.fakes) {
		if !f.Closed {
			b.t.Errorf("device %d wasn't closed", i+1)
		}
	}
	for _, f := range b.early {
		b.onlyReads(f)
	}
	b.stepsRunOn()
	for _, secret := range []string{"SECRETSERIAL", "SERIAL", "de ad be ef", "53 45 52 49", "Jane", "JANE"} {
		if strings.Contains(b.report.String(), secret) {
			b.t.Errorf("the report has %q in it", secret)
		}
	}
	return code
}

var stepLine = regexp.MustCompile(`(?m)^Step (\d+) of (\d+): `)

func (b *bench) steps() (out [][2]int) {
	for _, m := range stepLine.FindAllStringSubmatch(b.out.String(), -1) {
		n, _ := strconv.Atoi(m[1])
		of, _ := strconv.Atoi(m[2])
		out = append(out, [2]int{n, of})
	}
	return out
}

func (b *bench) stepsRunOn() {
	b.t.Helper()
	last := 0
	for _, s := range b.steps() {
		if s[0] < 1 || s[0] > last+1 || s[0] > s[1] {
			b.t.Errorf("step %d of %d comes after step %d", s[0], s[1], last)
		}
		last = max(last, s[0])
	}
}

func (b *bench) sent() []string {
	var out []string
	for _, f := range b.fakes {
		for _, s := range f.Sent {
			out = append(out, fmt.Sprintf("%x", bytes.TrimRight(s, "\x00")))
		}
	}
	return out
}

func wants(t *testing.T, where, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("%s misses %q:\n%s", where, p, text)
		}
	}
}

var zoneKeys = []string{"", "", "", "", "1"}

func boardZone(n byte) []string {
	apply := fmt.Sprintf("cc28%02x", 1<<n)
	id := fmt.Sprintf("cc%02x", 0x20+n)
	return []string{id + "ff", apply, id + "00ff", apply, id + "0000ff", apply, id, apply}
}

func boardStart() []string { return []string{"cc60", "cc32"} }

func equal(t *testing.T, got []string, want ...[]string) {
	t.Helper()
	if w := slices.Concat(want...); !slices.Equal(got, w) {
		t.Errorf("sent\n%q\nwant\n%q", got, w)
	}
}

func TestSummaryComesBeforeTheReads(t *testing.T) {
	b := newBench(t, featureDevice(), outputDevice(2, 0xe0, 353))
	b.press("all", "", "n", "").press(zoneKeys...).press("", "", "", "", "2", "green red blue").press("stop", "n", "")
	b.run()
	s := b.report.String()
	top, _, found := strings.Cut(s, "Chosen:")
	if !found || !strings.HasPrefix(s, "Summary\n") {
		t.Fatalf("missing summary before the details: %s", s)
	}
	wants(t, "first lines", top, "Test Hub (1234:0002)", "Channel 1: nothing lit up", "Test Board (1234:0001)", "Header 1: the colors were right", "Header 2: green red blue", "Header 3: started, but not finished")
	if strings.Contains(top, "report cc") || !strings.HasSuffix(s, textEnd+"\n") {
		t.Fatal(s)
	}
}

func TestAFullRun(t *testing.T) {
	b := newBench(t, featureDevice(), outputDevice(2, 0xe0, 353))
	b.press("all", "").press("", "", "", "", "5", "\t", "only half a ring").press("")
	b.press(zoneKeys...).press("", "", "", "", "2", "Green red blue, on Jane's fans").press("", "", "", "", "1p").press("y", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	equal(t, b.sent(), []string{"e02003", "e030ff", "e01001", "e0300000ff", "e01001", "e03000ff", "e01001", "e030", "e01001", "e011"},
		boardStart(), boardZone(1), boardZone(2), boardZone(3))
	for _, f := range b.fakes {
		for _, s := range f.Sent {
			if len(s) != 64 && len(s) != 353 {
				t.Errorf("a report of %d bytes", len(s))
			}
		}
	}
	wants(t, "report", b.report.String(),
		"Commander device test v9\nDate 2026-12-24 15:04 +0000\nWindows 10.0.1\nMotherboard TEST BOARD PRO\n",
		"Chosen: Test Board (1234:0001), colors\n",
		"Steps: 16\n",
		"input 0, output 0, feature 64 bytes\n    feature report cc",
		"sent feature report cc 60 + 62 x 00\n",
		"read feature report 00 01 07 00 00 00 00 00 xx xx xx xx + 52 x 00\nVersion 7\n",
		" Step 5 of 16: Header 1 turns red.\n",
		" Step 16 of 16: Header 3 turns off.\n",
		" Step 4 of 16: Channel 1 turns off.\n",
		"Answer: The right colors: red, green, blue, off\n",
		"Answer: Other colors: Green red blue, on (name left out)'s fans\n",
		"Answer: The right colors: red, green, blue, off (photo taken)\n",
		"Answer: Something else: only half a ring\n",
		"read input report 21 03 xx xx xx xx xx xx xx xx 02 + 342 x 00\n",
		"sent output report e0 11 + 351 x 00\n",
		featureDevice().WayBack, textDone,
		"Results by step\nTest Hub (1234:0002):\n  Channel 1: Something else: only half a ring\n",
		"Test Board (1234:0001):\n  Header 1: The right colors: red, green, blue, off\n  Header 2: Other colors: ")
	wants(t, "screen", b.out.String(), "2. Test Board (1234:0001): colors", "Up to 16 steps, about 4 minutes.", textNextDevice, featureDevice().WayBack, b.name, textShown, textClose,
		"If you see a red light, or any light changed, press Enter.")
	if !strings.HasSuffix(b.report.String(), "\n"+textEnd+"\n") || !strings.Contains(b.report.String(), textEndsWith) || b.held != 0 {
		t.Errorf("held for %v, the report ends with %q", b.held, b.report.String()[len(b.report.String())-60:])
	}
	if strings.Contains(b.out.String(), "cc 60") {
		t.Error("the screen shows packets")
	}
	if b.name != "devicetest-2026-12-24-150405.txt" || len(b.urls) != 1 {
		t.Errorf("name %q, pages %q", b.name, b.urls)
	}
	wants(t, "page", b.urls[0], "https://github.com/Bananenbaas/commander/issues/new?", "devicetest-2026-12-24-150405.txt", "Test%20Hub")
	if i, j := strings.Index(b.report.String(), outputDevice(2, 0xe0, 353).WayBack), strings.Index(b.report.String(), "Step 5 of 16"); i > j {
		t.Error("the way back came after the next device's colors")
	}
}

func TestADarkZoneTakesOneKey(t *testing.T) {
	b := newBench(t, featureDevice())
	b.press("1", "", "n").press(zoneKeys...).press("N", "n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d", code)
	}
	equal(t, b.sent(), boardStart(), boardZone(1)[:2], boardZone(1)[6:], boardZone(2), boardZone(3)[:2], boardZone(3)[6:])
	wants(t, "report", b.report.String(), "  Header 1: "+textNoneTyped+"\n  Header 2: The right colors", " Step 2 of 9: Header 2 turns red.")
}

func TestTheStepNumbersHaveNoGaps(t *testing.T) {
	b := newBench(t, featureDevice())
	b.press("1", "", "n", "", "", "", "", "r").press(zoneKeys...).press("n", "n", "")
	b.run()
	want := [][2]int{{1, 12}, {2, 9}, {3, 9}, {4, 9}, {5, 9}, {2, 9}, {3, 9}, {4, 9}, {5, 9}, {6, 9}}
	if got := b.steps(); !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if n := strings.Count(b.out.String(), textDarkPart+"\n"); n != 2 {
		t.Errorf("says %d times that the rest of a part is skipped, want 2", n)
	}

	board, hub := featureDevice(), outputDevice(2, 0xe0, 353)
	board.Programs, hub.Programs = nil, board.Programs
	b = newBench(t, board, hub)
	b.press("all", "", "").then(key2{after: 3 * time.Second, do: func() { b.running = []string{"BoardStudio.exe"} }})
	b.press("s", "", "n", "n", "n").then(key2{after: 3 * time.Second, do: func() { b.running = nil }}).press("n", "n", "")
	b.run()
	want = [][2]int{{1, 16}, {2, 16}, {3, 16}, {4, 19}, {5, 16}, {6, 13}, {7, 10}}
	if got := b.steps(); !slices.Equal(got, want) {
		t.Errorf("a device put aside: %v, want %v\n%s", got, want, b.out.String())
	}
}

func TestAPageThatDoesNotOpen(t *testing.T) {
	b := newBench(t, featureDevice())
	b.sys.OpenURL = func(string) error { return errors.New("no browser") }
	b.sys.ShowReport = func(string) error { return errors.New("no folder") }
	b.press("1", "stop", "y", "")
	b.run()
	wants(t, "screen", b.out.String(), textAddress+"\nhttps://github.com/", "\n"+textDrag+"\n")
}

func TestKeysPressedTooEarlyAreDropped(t *testing.T) {
	b := newBench(t, featureDevice())
	b.press("1", "")
	b.then(key2{text: ""}).then(key2{text: "n", after: 1900 * time.Millisecond}).then(key2{text: "", after: 100 * time.Millisecond})
	b.then(key2{text: "", after: 1999 * time.Millisecond}).then(key2{text: "stop"})
	b.run()
	equal(t, b.sent(), boardStart(), boardZone(1)[:4])
	wants(t, "screen", b.out.String(), textTooSoon, textStopped)
}

func TestKeysPressedBeforeAQuestionAreDropped(t *testing.T) {
	b := newBench(t, featureDevice())
	in := &early{bench: b}
	b.sys.In = in
	b.press("1", "", "", "", "", "")
	b.run()
	wants(t, "report", b.report.String(), "Question: ", "  Header 1: "+textNotFinished)
}

type early struct {
	*bench
}

func (e *early) Next(ctx context.Context, wait time.Duration) (Line, error) {
	if strings.Contains(e.out.String(), "What did you see on") {
		if len(e.urls) > 0 {
			return Line{}, errStopped
		}
		e.urls = append(e.urls, "once")
		return Line{Text: "1", At: e.now.Add(-time.Millisecond)}, nil
	}
	return e.bench.Next(ctx, wait)
}

func TestAZoneCanBeRepeated(t *testing.T) {
	b := newBench(t, featureDevice())
	b.press("1", "", "", "", "", "", "9", "r").press(zoneKeys...).press("stop")
	b.run()
	equal(t, b.sent(), boardStart(), boardZone(1), boardZone(1), boardZone(2)[:2])
	wants(t, "report", b.report.String(), "The tester asked to see Header 1 again.", "  Header 1: The right colors", "  Header 2: "+textNotFinished)
}

func TestStoppingAnywhereGivesAReport(t *testing.T) {
	all := append([]string{"1", ""}, slices.Concat(zoneKeys, zoneKeys, zoneKeys)...)
	for n := range len(all) {
		for _, word := range []string{"stop", " STOP ", ""} {
			b := newBench(t, featureDevice()).press(all[:n]...)
			if word != "" {
				b.press(word)
			}
			if code := b.run(); code != 1 {
				t.Errorf("after %d keys: code %d", n, code)
			}
			want := []string{textStopped, textNothingShown}
			if n > 2 || n == 2 && word != "" {
				want = []string{textStopped, featureDevice().WayBack, "Summary"}
			}
			wants(t, fmt.Sprintf("report after %d keys", n), b.report.String(), want...)
		}
	}
}

func TestTheSummaryTellsWhatWasStarted(t *testing.T) {
	b := newBench(t, featureDevice())
	b.press("1", "", "", "").then(key2{after: 3 * time.Second, do: func() { b.running = []string{"BoardStudio.exe"} }})
	b.press("s", "", "s", "n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d\n%s", code, b.out.String())
	}
	wants(t, "report", b.report.String(), "  Header 1: "+textNotFinished+"\n  Header 2: "+textNotTested+"\n")
}

func TestCtrlCStopsAndSaves(t *testing.T) {
	b := newBench(t, outputDevice(2, 0xe0, 353))
	ctx, cancel := context.WithCancel(context.Background())
	b.press("1", "").then(key2{after: 3 * time.Second, do: cancel})
	b.sys.In = b
	if code := Run(ctx, b.sys); code != 1 || !b.report.closed || !b.fakes[0].Closed {
		t.Errorf("code %d, report closed %v", code, b.report.closed)
	}
	if got := b.sent(); got[len(got)-1] != "e011" {
		t.Errorf("the old lighting wasn't brought back: %q", got)
	}
	wants(t, "screen", b.out.String(), textHold)
	if strings.Contains(b.out.String(), textClose) || strings.Contains(b.out.String(), textAsk) || b.held != holdFor {
		t.Errorf("held for %v, or it still asks something", b.held)
	}
}

func TestTheWindowStaysWhenTheInputEnds(t *testing.T) {
	b := newBench(t, featureDevice())
	b.press("1", "", "")
	b.run()
	if b.held != holdFor || len(b.urls) != 0 {
		t.Errorf("held for %v, pages %q", b.held, b.urls)
	}
	b = newBench(t, featureDevice())
	b.press("1", "", "stop", "n")
	b.run()
	if b.held != 0 {
		t.Errorf("held for %v after Press Enter to close", b.held)
	}
}

func TestARefusedWriteSkipsTheZoneAndTwoTheDevice(t *testing.T) {
	refuse := func(headers ...byte) func(*Fake) {
		return func(f *Fake) {
			f.OnSend = func(r []byte) error {
				if slices.Contains(headers, r[1]) {
					return errors.New("refused")
				}
				return nil
			}
		}
	}
	b := newBench(t, featureDevice())
	b.setup = refuse(0x21)
	b.press("1", "").press(zoneKeys...).press(zoneKeys...).press("n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d", code)
	}
	if b.opened != 2 {
		t.Errorf("opened %d times, want 2", b.opened)
	}
	equal(t, b.sent(), boardStart(), boardStart(), boardZone(2), boardZone(3))
	wants(t, "report", b.report.String(), "(failed: refused)", "  Header 1: "+textWasNotTaken+"\n  Header 2: The right", featureDevice().WayBack)

	b = newBench(t, featureDevice(), outputDevice(2, 0xe0, 353))
	b.setup = refuse(0x21, 0x22)
	b.press("all", "", "n", "", "n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d", code)
	}
	wants(t, "screen", b.out.String(), "The Test Board didn't accept two colors in a row", "Step 1 of 16: Channel 1 turns red.")
	wants(t, "report", b.report.String(), "  Header 2: "+textWasNotTaken+"\n  Header 3: not tested")

	b = newBench(t, featureDevice())
	b.setup = refuse(0x21, 0x23)
	b.press("1", "").press(zoneKeys...).press("n", "")
	b.run()
	wants(t, "report", b.report.String(), "  Header 1: "+textWasNotTaken+"\n  Header 2: The right", "  Header 3: "+textWasNotTaken)
	if strings.Contains(b.out.String(), "in a row") {
		t.Error("two refusals with a color between them ended the device")
	}
}

func TestAProgramThatStartsPausesTheDevice(t *testing.T) {
	for _, program := range []string{"BoardStudio.exe", "SignalRgb.exe"} {
		b := newBench(t, featureDevice())
		b.press("1", "", "")
		b.then(key2{after: 3 * time.Second, do: func() { b.running = []string{program} }})
		b.press("").then(key2{after: time.Second, do: func() { b.running = nil }})
		b.press(zoneKeys...).press("n", "n", "n", "")
		if code := b.run(); code != 0 {
			t.Errorf("%s: code %d", program, code)
		}
		equal(t, b.sent(), boardStart(), boardZone(1)[:4], boardStart(), boardZone(1), boardZone(2)[:2], boardZone(2)[6:], boardZone(3)[:2], boardZone(3)[6:])
		wants(t, "screen", b.out.String(), "Still running:")
		wants(t, "report", b.report.String(), "Paused: running: ")
	}
}

func TestAMakersProgramBlocksOnlyItsOwnDevice(t *testing.T) {
	board, hub := featureDevice(), outputDevice(2, 0xe0, 353)
	board.Programs, hub.Programs = nil, board.Programs
	b := newBench(t, board, hub)
	b.running = []string{"BoardStudio.exe"}
	b.press("all", "", "s", "").press(zoneKeys...).press("n", "n").then(key2{do: func() { b.running = nil }}).press("n", "n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d\n%s", code, b.out.String())
	}
	if b.fakes[0].c.Product != 1 || b.fakes[1].c.Product != 2 {
		t.Error("the free device didn't go first")
	}
	wants(t, "screen", b.out.String(), "Still running: Board Studio.", "Back to the Test Hub")
	wants(t, "report", b.report.String(), "Put aside for now.", "  Channel 1: "+textNoneTyped, textDone)
}

func TestADeviceCanBeLeftOut(t *testing.T) {
	b := newBench(t, featureDevice())
	b.running = []string{"OpenRGB.exe"}
	b.press("1", "", "", "s", "", "s", "n", "")
	if code := b.run(); code != 0 || b.opened != 0 {
		t.Errorf("code %d, opened %d times", code, b.opened)
	}
	wants(t, "screen", b.out.String(), "To skip the Test Board, type s", textNothingShown)
	wants(t, "report", b.report.String(), "Left out.", "  Header 1: not tested")
}

func TestAnUnknownProgramListSendsNothing(t *testing.T) {
	b := newBench(t, featureDevice())
	b.sys.Programs = func() ([]string, error) { return nil, errors.New("no list") }
	b.press("1", "", "", "stop")
	b.run()
	if b.opened != 0 {
		t.Errorf("opened %d times", b.opened)
	}
	wants(t, "screen", b.out.String(), textUnchecked)
}

func TestADeviceThatDisappears(t *testing.T) {
	b := newBench(t, featureDevice())
	all := b.cs
	unplug := func() {
		b.cs = nil
		b.fakes[len(b.fakes)-1].OnSend = func([]byte) error { return errors.New("not connected") }
	}
	plug := func() { b.cs = all }
	b.press("1", "").press(zoneKeys...).press("").then(key2{after: 3 * time.Second, do: unplug})
	b.press("").then(key2{do: plug}).press("n", "n", "n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d", code)
	}
	equal(t, b.sent(), boardStart(), boardZone(1), boardZone(2)[:4], boardStart(), boardZone(2)[:2], boardZone(2)[6:], boardZone(3)[:2], boardZone(3)[6:])
	if n := strings.Count(b.out.String(), "The Test Board isn't connected anymore. Plug it back into the same USB port, then press Enter."); n != 2 {
		t.Errorf("asked %d times to connect it", n)
	}
	wants(t, "report", b.report.String(), "  Header 1: The right", "  Header 2: "+textNoneTyped)
}

func TestAnotherDeviceNeverTakesThePlaceOfTheChosenOne(t *testing.T) {
	for _, d := range []Device{featureDevice(), outputDevice(2, 0xe0, 353)} {
		for name, there := range map[string]bool{"from the start": true, "later": false} {
			b := newBench(t, d)
			one, other := b.cs[0], b.cs[0]
			other.Path = "the other one"
			if there {
				b.cs = append(b.cs, other)
			}
			b.press("1", "", "").then(key2{after: 3 * time.Second, do: func() {
				b.cs = []device.HIDCollection{other}
				b.fakes[0].OnSend = func([]byte) error { return errors.New("not connected") }
			}}).press("", "s", "", "").then(key2{after: time.Second, do: func() { b.cs = nil }}).press("s", "n", "")
			b.run()
			for _, f := range slices.Concat(b.early, b.fakes) {
				if f.c.Path != one.Path {
					t.Errorf("%s, %s: %q was opened and got %d reports", d.Name, name, f.c.Path, len(f.Sent))
				}
			}
			wants(t, "screen", b.out.String(), " isn't connected anymore.")
		}
	}
}

func TestADeviceThatWasAwayBetweenTwoKeys(t *testing.T) {
	b := newBench(t, featureDevice())
	away := func() {
		b.fakes[len(b.fakes)-1].OnSend = func([]byte) error { return errors.New("not connected") }
	}
	b.press("1", "").press(zoneKeys...).press("").then(key2{after: 3 * time.Second, do: away})
	b.press(zoneKeys...).press("", "", "", "").then(key2{text: "1", after: 3 * time.Second, do: away}).press("n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d", code)
	}
	if b.opened != 2 {
		t.Errorf("opened %d times, want 2", b.opened)
	}
	equal(t, b.sent(), boardStart(), boardZone(1), boardZone(2)[:4], boardStart(), boardZone(2), boardZone(3))
	wants(t, "screen", b.out.String(), "The Test Board didn't accept that color. The test will connect to it again")
	wants(t, "report", b.report.String(), "  Header 2: The right colors", "  Header 3: The right colors")
	if strings.Contains(b.report.String(), textWasNotTaken) {
		t.Error("a color counts as refused")
	}
}

func TestADeviceThatDoesNotAnswerAfterOpeningAgain(t *testing.T) {
	b := newBench(t, featureDevice())
	b.setup = func(f *Fake) {
		if len(b.fakes) > 0 {
			f.reads = nil
		}
	}
	b.press("1", "").then(key2{after: 3 * time.Second, do: func() {
		b.fakes[0].OnSend = func([]byte) error { return errors.New("not connected") }
	}}).press("n", "")
	b.run()
	if b.opened != 2 {
		t.Errorf("opened %d times, want 2", b.opened)
	}
	equal(t, b.sent(), boardStart(), boardZone(1)[:2], boardStart()[:1])
	wants(t, "screen", b.out.String(), "The Test Board didn't answer as expected", featureDevice().WayBack)
}

func TestADeviceThatCannotBeOpened(t *testing.T) {
	b := newBench(t, featureDevice())
	open, tries := b.sys.Open, 0
	b.sys.Open = func(c device.HIDCollection, u Use) (Handle, error) {
		if tries++; tries < 3 {
			return nil, errors.New("access denied")
		}
		return open(c, u)
	}
	b.press("1", "", "", "n", "n", "n", "n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d", code)
	}
	wants(t, "screen", b.out.String(), "The Test Board couldn't be opened.")
	wants(t, "report", b.report.String(), "Not everything has been read yet (the device couldn't be opened: access denied). The color test will try again.\nThe report now has the information from Windows about the Test Board.\n", "Paused: the device couldn't be opened: access denied")
}

func TestAnotherAnswerMeansNoColors(t *testing.T) {
	for name, setup := range map[string]func(*Fake){
		"another answer": func(f *Fake) { f.reads = nil },
		"no answer":      func(f *Fake) { f.OnGet = func([]byte) error { return errors.New("no answer") } },
	} {
		b := newBench(t, featureDevice(), outputDevice(2, 0xe0, 353))
		b.setup = func(f *Fake) {
			if f.c.Product == 1 {
				setup(f)
			}
		}
		b.press("all", "", "n", "", "n", "")
		if code := b.run(); code != 0 {
			t.Errorf("%s: code %d", name, code)
		}
		if len(b.fakes[0].Sent) < 5 || len(b.fakes[1].Sent) != 1 {
			t.Errorf("%s: %d and %d reports sent", name, len(b.fakes[0].Sent), len(b.fakes[1].Sent))
		}
		wants(t, name, b.out.String(), "The Test Board didn't answer as expected")
	}
}

func TestAMissingAnswerIsRecordedAndTheColorsGoOn(t *testing.T) {
	b := newBench(t, outputDevice(3, 0x22, 512))
	b.setup = func(f *Fake) { f.reads = nil }
	b.press("1", "").press(zoneKeys...).press("n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d", code)
	}
	wants(t, "report", b.report.String(), "No answer.", "  Channel 1: The right colors")
}

func TestReportsWindowsListsShorterGiveNoColors(t *testing.T) {
	b := newBench(t, featureDevice())
	b.cs[0].FeatureLen = 4
	b.cs = append(b.cs, device.HIDCollection{Path: "x", Vendor: 0x046d, Product: 0xc090, Name: "Jane's mouse", Interface: -1, Number: -1})
	b.press("all", "", "n", "")
	if code := b.run(); code != 0 || b.opened != 0 {
		t.Errorf("code %d, opened %d times", code, b.opened)
	}
	wants(t, "screen", b.out.String(), "Test Board (1234:0001): read only", "(name left out)'s mouse (046d:c090): read only", textNoSteps)
	wants(t, "report", b.report.String(), "feature 4 bytes", "No colors: ", "feature reports of 4 bytes, 5 needed")
}

func TestTwoOfTheSameDevice(t *testing.T) {
	b := newBench(t, outputDevice(2, 0xe0, 353))
	second := b.cs[0]
	second.Path = "second"
	b.cs = append(b.cs, second)
	b.press("2", "", "n", "n", "")
	if code := b.run(); code != 0 || b.opened != 1 || b.fakes[0].c.Path != "second" {
		t.Errorf("code %d, opened %d times", code, b.opened)
	}
	wants(t, "screen", b.out.String(), "2. Test Hub, number 2 (1234:0002): colors")
}

func TestAReportThatCannotBeSaved(t *testing.T) {
	b := newBench(t, featureDevice())
	b.sys.Report = func(string) (ReportFile, error) { return nil, errors.New("read only") }
	b.press("")
	if code := Run(context.Background(), b.sys); code != 1 || b.opened != 0 {
		t.Errorf("code %d, opened %d times", code, b.opened)
	}
	wants(t, "screen", b.out.String(), textNoReport)

	b = newBench(t, featureDevice())
	b.press("1", "", "").then(key2{after: 3 * time.Second, do: func() { b.report.failAt = 1 }}).press("", "", "n", "")
	if code := b.run(); code != 1 {
		t.Errorf("code %d", code)
	}
	equal(t, b.sent(), boardStart(), boardZone(1)[:4])
	wants(t, "screen", b.out.String(), textCantSave, "isn't complete. Cause: disk full", featureDevice().WayBack)
	if strings.Contains(b.report.String(), "\n"+textEnd+"\n") {
		t.Error("the report says it's complete")
	}

	b = newBench(t, featureDevice())
	b.press("1").then(key2{after: 3 * time.Second, do: func() { b.report.failAt = 1 }}).press("n", "")
	b.run()
	if b.opened != 0 {
		t.Errorf("opened %d times without a report", b.opened)
	}

	b = newBench(t, outputDevice(2, 0xe0, 353))
	b.press("1", "").then(key2{after: 3 * time.Second, do: func() { b.report.failAt = 1 }}).press("n", "")
	b.run()
	if got := b.sent(); got[len(got)-1] != "e011" {
		t.Errorf("the old lighting wasn't brought back: %q", got)
	}
}

func TestAMistakeInTheProgramStillGivesAReport(t *testing.T) {
	d := featureDevice()
	d.Reads[0].Facts = func([]byte) []string { panic("oops") }
	b := newBench(t, d)
	b.press("1", "", "n", "")
	if code := b.run(); code != 1 {
		t.Errorf("code %d", code)
	}
	wants(t, "report", b.report.String(), textFailed, "Cause: panic: oops", "Summary")
}

func TestNothingToTest(t *testing.T) {
	b := newBench(t)
	b.press("")
	if code := b.run(); code != 1 {
		t.Errorf("code %d", code)
	}
	wants(t, "screen", b.out.String(), textNoDevices, textNothingShown)
	b = newBench(t)
	b.sys.List = func() ([]device.HIDCollection, error) { return nil, errors.New("broken") }
	b.press("")
	b.run()
	wants(t, "report", b.report.String(), textNoList, "Cause: broken")
}

func TestPick(t *testing.T) {
	for in, want := range map[string][]int{
		"1": {0}, "3 1": {0, 2}, "1, 3,3": {0, 2}, " ALL ": {0, 1, 2},
		"": nil, "0": nil, "4": nil, "1 x": nil, "01": nil, "1 all": nil,
	} {
		if got := pick(in, 3); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}

func TestTheAddressStaysShort(t *testing.T) {
	r := &runner{name: "devicetest-2026-12-24-150405.txt"}
	for i := range 60 {
		r.jobs = append(r.jobs, &job{name: fmt.Sprintf("A device with a long name, number %d", i), ids: "1234:5678"})
	}
	if a := r.address(); len(a) >= addressMax || !strings.Contains(a, "...") || !strings.Contains(a, r.name) || !strings.Contains(a, "60%20devices") {
		t.Errorf("%d: %s", len(a), a)
	}
}

func TestTheTitleOfTheIssue(t *testing.T) {
	mouse := &job{name: "Logitech receiver", ids: "046d:c539"}
	deck := &job{name: "Stream Deck XL", ids: "0fd9:006c"}
	for want, jobs := range map[string][]*job{
		"Device test: Logitech receiver (046d:c539)":                 {mouse},
		"Device test: 2 devices (Logitech receiver, Stream Deck XL)": {mouse, deck},
	} {
		r := &runner{name: "devicetest-2026-12-24-150405.txt", jobs: jobs}
		u, err := url.Parse(r.address())
		if err != nil {
			t.Fatal(err)
		}
		if got := u.Query().Get("title"); got != want {
			t.Errorf("title %q, want %q", got, want)
		}
	}
}

func TestTheDryRunShowsEveryPacket(t *testing.T) {
	devs := testDevices()
	var out bytes.Buffer
	sys := DrySystem(devs, &out)
	sys.Report = func(string) (ReportFile, error) {
		t.Error("the dry run makes a report")
		return nil, errors.New("no")
	}
	if code := Run(context.Background(), sys); code != 0 {
		t.Errorf("code %d\n%s", code, out.String())
	}
	packets := 0
	for _, d := range devs {
		packets += len(d.packets()) + len(d.Reads)
	}
	packets += 2
	if n := strings.Count(out.String(), "  packet: "); n != packets {
		t.Errorf("%d packets, want %d", n, packets)
	}
	wants(t, "dry run", out.String(), textDry,
		"packet: feature report, 64 bytes: cc 60 + 62 x 00", "packet: output report, 353 bytes: e0 10 01 + 350 x 00",
		"packet: output report, 512 bytes: 22 11 + 510 x 00",
		"example answer: feature report, 64 bytes: 00 01 07 00 00 00 00 00 xx xx xx xx + 52 x 00",
		"Step 8 of 20: Channel 1 turns off.", "Step 20 of 20: Header 3 turns off.")
}

func TestInputKeepsTheTimeOfEachLine(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	in := NewInput(ctx, strings.NewReader("one\ntwo\n"), time.Now)
	for _, want := range []string{"one", "two"} {
		l, err := in.Next(ctx, 0)
		if err != nil || l.Text != want || l.At.IsZero() {
			t.Errorf("%+v, %v", l, err)
		}
	}
	if _, err := in.Next(ctx, 0); !errors.Is(err, errStopped) {
		t.Errorf("at the end: %v", err)
	}
	long := strings.Repeat("x", 70_000)
	in = NewInput(ctx, strings.NewReader(long+"\nnext\n"), time.Now)
	for _, want := range []string{long, "next"} {
		if l, err := in.Next(ctx, 0); err != nil || l.Text != want {
			t.Errorf("%d characters, %v, want %d", len(l.Text), err, len(want))
		}
	}
	r, w := io.Pipe()
	defer w.Close()
	in = NewInput(ctx, r, time.Now)
	if _, err := in.Next(ctx, time.Millisecond); !errors.Is(err, errQuiet) {
		t.Errorf("nothing typed: %v", err)
	}
	go io.WriteString(w, "late\n")
	if l, err := in.Next(ctx, time.Minute); err != nil || l.Text != "late" {
		t.Errorf("%+v, %v", l, err)
	}
	cancel()
	if _, err := in.Next(ctx, 0); !errors.Is(err, errStopped) {
		t.Errorf("after stopping: %v", err)
	}
}
