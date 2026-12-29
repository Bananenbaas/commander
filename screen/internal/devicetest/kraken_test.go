// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	pumpNormal  = "01 18 03 69 03 14 14 01 02"
	pumpWarmer  = "01 1d 02 69 03 14 14 01 02"
	pumpWarm    = "01 1d 03 69 03 14 14 01 02"
	pumpHot     = "01 3b 00 69 03 64"
	pumpStopped = "01 18 03 00 00 14"
	pumpNothing = "01 ff ff cc 0a 64 64"
)

type cooled struct {
	*bench
	answer string
	silent int
	order  []string
}

func pumpBench(t *testing.T, kraken uint16, length int, devs ...Device) *cooled {
	c := &cooled{answer: pumpNormal}
	c.bench = newBench(t, devs...)
	if length > 0 {
		k := nzxtCollection(kraken, length, []byte{0x10, 0x20, 0x22, 0x70, 0x72, 0x74}, []byte{0x11, 0x21, 0x75})
		k.Path, k.Name = "the cooler", "NZXT Kraken Elite"
		c.cs = append(c.cs, k)
	}
	c.setup = func(f *Fake) {
		what := fmt.Sprintf("%04x", f.c.Product)
		cooler := f.c.Product == kraken
		f.OnSend = func(r []byte) error {
			c.order = append(c.order, what)
			if !cooler {
				return nil
			}
			f.reads[0].Example = nil
			if c.silent > 0 {
				c.silent--
				return nil
			}
			f.reads[0].Example = filled(t, length, "75 01 "+chipNumber+c.answer)
			return nil
		}
	}
	return c
}

func (c *cooled) startCAM(after time.Duration) *bench {
	return c.then(key2{after: after, do: func() { c.running = []string{"NZXT CAM.exe"} }})
}

func (c *cooled) cooler() []*Fake {
	var out []*Fake
	for _, f := range c.fakes {
		if f.c.Path == "the cooler" {
			out = append(out, f)
		}
	}
	return out
}

func (c *cooled) coolerReads(t *testing.T) int {
	t.Helper()
	n := 0
	for _, f := range c.cooler() {
		for _, s := range f.Sent {
			if !slices.Equal(s, filled(t, f.c.OutputLen, "74 01")) {
				t.Errorf("the cooler got % x", s)
			}
			n++
		}
	}
	return n
}

func (c *cooled) opens(product uint16) int {
	n := 0
	for _, f := range c.fakes {
		if f.c.Product == product {
			n++
		}
	}
	return n
}

func (c *cooled) colorsNeedAReading(t *testing.T) (colors *int) {
	colors = new(int)
	read := map[string]time.Time{}
	isCooler := func(p uint16) bool { return p == 0x300c || p == 0x3012 || slices.Contains(krakensNotRead, p) }
	setup := c.setup
	c.setup = func(f *Fake) {
		setup(f)
		send := f.OnSend
		f.OnSend = func(r []byte) error {
			if isCooler(f.c.Product) {
				read[f.c.Path] = c.now
			}
			if r[0] != 0x22 {
				return send(r)
			}
			*colors++
			for _, cooler := range c.cs {
				if !isCooler(cooler.Product) {
					continue
				}
				if !slices.ContainsFunc(c.cs, func(o device.HIDCollection) bool {
					at, ok := read[o.Path]
					return ok && sameDevice(o, cooler) && c.now.Sub(at) < watchEvery
				}) {
					t.Errorf("% x went out %v after the last reading of %s (%04x)", r[:3], c.now.Sub(read[cooler.Path]), cooler.Path, cooler.Product)
				}
			}
			return send(r)
		}
	}
	return colors
}

type slowReport struct {
	*reportFile
	b    *bench
	slow func(line string) time.Duration
}

func (s *slowReport) Write(p []byte) (int, error) {
	s.b.now = s.b.now.Add(s.slow(string(p)))
	return s.reportFile.Write(p)
}

func TestACoolerThatAppearsIsReadBeforeTheNextColor(t *testing.T) {
	for product, want := range map[uint16]int{0x300c: 4 * 3, 0x3012: 4 * 3, 0x3008: 3} {
		c := pumpBench(t, product, 512, bothNZXT(t)[0])
		colors := c.colorsNeedAReading(t)
		all := c.cs
		c.cs = all[:1]
		c.press("1", "", "?").then(key2{after: 3 * time.Second, do: func() { c.cs = all }}).press("", "", "stop", "n", "")
		c.run()
		if *colors != want {
			t.Errorf("%04x: %d color packets, want %d", product, *colors, want)
		}
		if product == 0x3008 {
			wants(t, "screen", c.out.String(), textKrakenSilent, textKrakenUrgent)
		} else if c.coolerReads(t) == 0 {
			t.Errorf("%04x was never read", product)
		}
	}
}

func TestTwoCoolersOfTheSameKind(t *testing.T) {
	for name, tt := range map[string]struct {
		id     string
		listed bool
		colors bool
	}{
		"both can be read":              {"cooler 2", true, true},
		"the second can't be read":      {"cooler 2", false, false},
		"no word on which device it is": {"", false, false},
		"one cooler with two parts":     {"cooler 1", false, true},
	} {
		for _, first := range []bool{true, false} {
			c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
			colors := c.colorsNeedAReading(t)
			c.cs[1].Device = "cooler 1"
			second := c.cs[1]
			second.Path, second.Device = "the second cooler", tt.id
			if !tt.listed {
				second.Caps = second.Caps[:3]
			}
			c.cs = append(c.cs, second)
			if !first {
				slices.Reverse(c.cs)
			}
			c.press("1", "", "?").press("n", "n", "n", "n")
			c.startCAM(3*time.Second).press("n", "")
			if code := c.run(); code != 0 {
				t.Errorf("%s: code %d", name, code)
			}
			if (*colors > 0) != tt.colors || !tt.colors && c.opens(0x2012) != 0 {
				t.Errorf("%s: %d color packets, the controller was opened %d times", name, *colors, c.opens(0x2012))
			}
			if !tt.colors {
				wants(t, name, c.out.String(), textKrakenSilent, textKrakenUrgent)
			}
		}
	}
}

func TestACoolerWhoseReportsCannotBeReadStopsTheColors(t *testing.T) {
	for _, product := range []uint16{0x300c, 0x3012, 0x3008} {
		for name, late := range map[string]bool{"from the start": false, "between two colors": true} {
			c := pumpBench(t, 0, 0, bothNZXT(t)[0])
			colors := c.colorsNeedAReading(t)
			cooler := device.HIDCollection{Path: "the cooler", Vendor: nzxtVendor, Product: product, Unread: true}
			want := 0
			c.press("1", "")
			if late {
				want = 3
				c.press("?")
				c.then(key2{after: 3 * time.Second, do: func() { c.cs = append(c.cs, cooler) }})
			} else {
				c.cs = append(c.cs, cooler)
			}
			c.startCAM(3*time.Second).press("n", "")
			c.run()
			if *colors != want || c.opens(product) != 0 {
				t.Errorf("%04x, %s: %d color packets, want %d; the cooler was opened %d times", product, name, *colors, want, c.opens(product))
			}
			wants(t, name, c.out.String(), textKrakenSilent, textKrakenUrgent)
			if strings.Contains(c.out.String(), fmt.Sprintf("%04x", product)) {
				t.Errorf("%04x, %s: the cooler is in the list of devices", product, name)
			}
		}
	}
}

func TestNoColorAfterASlowReportWithoutANewReading(t *testing.T) {
	for name, tt := range map[string]struct {
		line   string
		takes  time.Duration
		times  int
		colors int
	}{
		"between two packets":  {"sent output report 22 10", 30 * time.Second, 1 << 20, 4 * 3},
		"with a reading":       {"Pump at ", 30 * time.Second, 1, 4 * 3},
		"with every reading":   {"Pump at ", watchEvery, 1 << 20, 0},
		"with a later reading": {"read input report 21 03", 30 * time.Second, 1, 4 * 3},
	} {
		c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
		colors := c.colorsNeedAReading(t)
		times := tt.times
		slow := &slowReport{reportFile: c.report, b: c.bench, slow: func(line string) time.Duration {
			if !strings.Contains(line, tt.line) || times == 0 {
				return 0
			}
			times--
			return tt.takes
		}}
		c.sys.Report = func(string) (ReportFile, error) { return slow, nil }
		c.press("1", "", "?").press("", "", "", "stop", "n", "")
		c.run()
		if *colors != tt.colors {
			t.Errorf("%s: %d color packets, want %d", name, *colors, tt.colors)
		}
		if tt.colors == 0 {
			wants(t, name, c.out.String(), textKrakenSilent, textKrakenUrgent)
		}
	}
}

func TestAPumpThatStopsBetweenTwoPacketsEndsTheColors(t *testing.T) {
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
	colors := c.colorsNeedAReading(t)
	slow := &slowReport{reportFile: c.report, b: c.bench, slow: func(line string) time.Duration {
		if !strings.Contains(line, "sent output report 22 10") {
			return 0
		}
		c.answer = pumpStopped
		return 30 * time.Second
	}}
	c.sys.Report = func(string) (ReportFile, error) { return slow, nil }
	c.press("1", "", "?")
	c.startCAM(3*time.Second).press("n", "")
	c.run()
	if *colors != 1 {
		t.Errorf("%d color packets, want only the one before the pump stopped", *colors)
	}
	wants(t, "screen", c.out.String(), textKrakenAlarm+"\n\n"+textKrakenUrgent+"\n")
}

func (c *cooled) whileReading(stall string, do func()) {
	stalled, done := false, false
	slow := &slowReport{reportFile: c.report, b: c.bench, slow: func(line string) time.Duration {
		switch {
		case !stalled && strings.Contains(line, stall):
			stalled = true
			return watchEvery + time.Second
		case stalled && !done && strings.Contains(line, "Pump at "):
			done = true
			do()
		}
		return 0
	}}
	c.sys.Report = func(string) (ReportFile, error) { return slow, nil }
}

func TestNoColorAfterAPumpReadingThatCannotBeSaved(t *testing.T) {
	for stall, want := range map[string]int{"turns green": 3, "sent output report 22 10": 1, "sent output report 22 11": 2} {
		c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
		colors := c.colorsNeedAReading(t)
		c.whileReading(stall, func() { c.report.failAt = 1 })
		c.press("1", "", "?").press("", "", "", "stop", "n", "")
		c.run()
		if *colors != want {
			t.Errorf("%s: %d color packets, want %d", stall, *colors, want)
		}
		wants(t, stall, c.out.String(), textCantSave)
	}
}

func TestWhatStartsDuringAPumpReadingStopsTheColor(t *testing.T) {
	for name, tt := range map[string]struct {
		start  func(*cooled)
		screen string
	}{
		"a lighting program": {func(c *cooled) { c.running = []string{"OpenRGB.exe"} }, "Still running: OpenRGB. Close it, "},
		"NZXT CAM":           {func(c *cooled) { c.running = []string{"NZXT CAM.exe"} }, "Still running: NZXT CAM. Close it, "},
		"Dynamic Lighting":   {func(c *cooled) { c.lighting.This = TurnedOn }, "Dynamic Lighting in Windows is on for the "},
	} {
		for stall, want := range map[string]int{"turns green": 3, "sent output report 22 10": 1, "sent output report 22 11": 2} {
			c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
			lamps := c.cs[0]
			lamps.Path, lamps.UsagePage = "the lamps", lampArrayPage
			c.cs = append(c.cs, lamps)
			c.lighting.This = TurnedOff
			colors := c.colorsNeedAReading(t)
			c.whileReading(stall, func() { tt.start(c) })
			c.press("1", "", "?").press("", "", "", "stop", "n", "")
			c.run()
			if *colors != want {
				t.Errorf("%s, %s: %d color packets, want %d", name, stall, *colors, want)
			}
			wants(t, name, c.out.String(), tt.screen)
		}
	}
}

func TestASlowLookForProgramsNeedsANewReading(t *testing.T) {
	for name, tt := range map[string]struct{ times, colors int }{
		"once":       {1, 4 * 3},
		"every time": {1 << 20, 1},
	} {
		c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
		colors := c.colorsNeedAReading(t)
		times := tt.times
		c.sys.Programs = func() ([]string, error) {
			if *colors > 0 && times > 0 {
				times--
				c.now = c.now.Add(watchEvery)
			}
			return c.running, nil
		}
		c.press("1", "", "?").press("", "", "", "stop", "n", "")
		c.run()
		if *colors != tt.colors {
			t.Errorf("%s: %d color packets, want %d", name, *colors, tt.colors)
		}
		if silent := strings.Contains(c.out.String(), textKrakenSilent+"\n\n"+textKrakenUrgent); silent != (name == "every time") {
			t.Errorf("%s: no reading %v", name, silent)
		}
	}
}

func TestAKrakenThatIsGoneEndsTheColors(t *testing.T) {
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)...)
	colors := c.colorsNeedAReading(t)
	c.press("1 2", "", "?", "").then(key2{after: 3 * time.Second, do: func() { c.cs = c.cs[:2] }})
	c.startCAM(3*time.Second).press("n", "")
	if code := c.run(); code != 0 {
		t.Errorf("code %d\n%s", code, c.out.String())
	}
	if *colors != 2*3 || c.opens(0x2012) != 0 {
		t.Errorf("%d color packets, want %d; the second device was opened %d times", *colors, 2*3, c.opens(0x2012))
	}
	wants(t, "screen", c.out.String(), textKrakenSilent+"\n\n"+textKrakenUrgent+"\n", "The test skips the NZXT RGB Controller.")
	wants(t, "report", c.report.String(), "Cause: NZXT Kraken Elite: devicetest: the device isn't connected\n")
}

func TestAKrakenThatIsGoneWhileCAMStarts(t *testing.T) {
	for _, back := range []bool{true, false} {
		c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
		colors := c.colorsNeedAReading(t)
		all := c.cs
		c.press("1", "", "?", "").then(key2{after: 3 * time.Second, do: func() { c.running, c.cs = []string{"NZXT CAM.exe"}, all[:1] }})
		c.then(key2{after: time.Minute}).then(key2{after: 3 * time.Second, do: func() {
			if strings.Contains(c.out.String(), textKrakenSilent) {
				t.Error("the pump counts as not read while CAM runs")
			}
			if c.running = nil; back {
				c.cs = all
			}
		}})
		if back {
			c.press(zoneKeys...).press("n", "n")
		}
		c.startCAM(3*time.Second).press("n", "")
		if code := c.run(); code != 0 {
			t.Errorf("code %d\n%s", code, c.out.String())
		}
		wants(t, "screen", c.out.String(), "Still running: NZXT CAM. Close it, ")
		if back {
			wants(t, "report", c.report.String(), "  channel 1: The right colors", "  channel 3: "+textNoneTyped)
		} else {
			wants(t, "screen", c.out.String(), textKrakenSilent+"\n\n"+textKrakenUrgent+"\n")
			if *colors != 2*3 {
				t.Errorf("%d color packets without the Kraken, want %d", *colors, 2*3)
			}
		}
	}

	c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
	c.press("1", "", "?").press("n", "n", "n", "n")
	c.then(key2{after: time.Minute, text: "x", do: func() { c.running, c.cs = []string{"NZXT CAM.exe"}, c.cs[:1] }})
	c.then(key2{after: time.Minute}).press("n", "")
	if code := c.run(); code != 0 {
		t.Errorf("code %d\n%s", code, c.out.String())
	}
	if out := c.out.String(); !strings.Contains(out, textKrakenAgain) || strings.Contains(out, textKrakenSilent) {
		t.Errorf("CAM that starts at the end counts as a pump that can't be read:\n%s", out)
	}
}

func TestAKrakenThatWentBeforeItWasOpenedIsNotForgotten(t *testing.T) {
	for _, product := range []uint16{0x300c, 0x3012} {
		for name, setup := range map[string]func(c *cooled, gone, closeCAM func()){
			"while the test waits for CAM": func(c *cooled, gone, closeCAM func()) {
				c.press("1", "").then(key2{after: 3 * time.Second, do: gone}).then(key2{after: 3 * time.Second, do: closeCAM})
			},
			"before the first look": func(c *cooled, gone, closeCAM func()) {
				c.press("1").then(key2{after: 3 * time.Second, do: gone}).then(key2{after: 3 * time.Second, do: closeCAM})
			},
			"while the device is put aside": func(c *cooled, gone, closeCAM func()) {
				c.press("1", "", "s").then(key2{after: 3 * time.Second, do: func() { gone(); closeCAM() }})
			},
		} {
			c := pumpBench(t, product, 512, bothNZXT(t)[0])
			colors := c.colorsNeedAReading(t)
			c.running = []string{"NZXT CAM.exe"}
			setup(c, func() { c.cs = c.cs[:1] }, func() { c.running = nil })
			c.startCAM(3*time.Second).press("n", "")
			if code := c.run(); code != 0 {
				t.Errorf("%04x, %s: code %d", product, name, code)
			}
			if *colors != 0 || c.opens(0x2012) != 0 {
				t.Errorf("%04x, %s: %d color packets, the controller was opened %d times", product, name, *colors, c.opens(0x2012))
			}
			wants(t, name, c.out.String(), textKrakenSilent+"\n\n"+textKrakenUrgent+"\n")
		}
	}
}

func TestCAMThatStaysClosedIsAskedForAgainWhenTheNZXTPartEnds(t *testing.T) {
	gone := func(c *cooled) {
		c.press("1").then(key2{after: 3 * time.Second, do: func() { c.cs = c.cs[:1] }})
	}
	for name, tt := range map[string]struct {
		kraken uint16
		length int
		setup  func(*cooled)
	}{
		"a Kraken Elite that went before it was opened":    {0x300c, 64, gone},
		"a Kraken Elite V2 that went before it was opened": {0x3012, 512, gone},
		"a list of devices that fails": {0, 0, func(c *cooled) {
			list, fails := c.sys.List, false
			c.sys.List = func() ([]device.HIDCollection, error) {
				if fails {
					return nil, errors.New("no list")
				}
				return list()
			}
			c.press("1").then(key2{after: 3 * time.Second, do: func() { fails = true }})
		}},
		"a cooler that appears while the test asks for CAM": {0, 0, func(c *cooled) {
			c.press("1", "", "?").press("n", "n", "n", "n")
			c.then(key2{text: "x", after: 3 * time.Second, do: func() {
				c.cs = append(c.cs, device.HIDCollection{Path: "the cooler", Vendor: nzxtVendor, Product: 0x3008})
			}})
		}},
	} {
		c := pumpBench(t, tt.kraken, tt.length, bothNZXT(t)[0])
		tt.setup(c)
		c.then(key2{after: time.Minute}).press("", "n", "")
		if code := c.run(); code != 0 {
			t.Errorf("%s: code %d", name, code)
		}
		wants(t, name, c.out.String(), textKrakenSilent+"\n\n"+textKrakenUrgent+"\n"+textNext+"\n\n"+textCAMNotYet+"\n"+textNext+"\n")
	}
}
func bothNZXT(t *testing.T) []Device {
	return []Device{deviceOf(t, 0x1e71, 0x2012), deviceOf(t, 0x1e71, 0x201f)}
}

func TestThePumpIsReadWhileCAMIsClosed(t *testing.T) {
	for kraken, length := range map[uint16]int{0x300c: 64, 0x3012: 512} {
		c := pumpBench(t, kraken, length, bothNZXT(t)...)
		c.running = []string{"NZXT CAM.exe"}
		c.press("1 2", "", "").then(key2{after: 12 * time.Second, do: func() { c.running = nil }})
		c.press("?")
		for range 6 {
			c.press(zoneKeys...)
		}
		c.press("", "?")
		c.then(key2{after: 21 * time.Second}).press("", "", "", "1")
		c.press(zoneKeys...).press(zoneKeys...)
		c.then(key2{after: 3 * time.Second, do: func() { c.running = []string{"NZXT CAM.exe"} }}).press("n", "")
		if code := c.run(); code != 0 {
			t.Fatalf("code %d\n%s", code, c.out.String())
		}
		if c.order[0] != fmt.Sprintf("%04x", kraken) {
			t.Errorf("%s was first", c.order[0])
		}
		if n := c.coolerReads(t); n < 20 || n > 60 {
			t.Errorf("%d pump reads", n)
		}
		if len(c.cooler()) != 1 {
			t.Errorf("the cooler was opened %d times", len(c.cooler()))
		}
		wants(t, "screen", c.out.String(), textKrakenAgain, "Still running: NZXT CAM.")
		if n := strings.Count(c.out.String(), textKrakenAgain); n != 1 {
			t.Errorf("asked %d times to start CAM", n)
		}
		wants(t, "report", c.report.String(),
			"read input report 75 01 xx xx xx xx xx xx xx xx xx xx xx xx 01 18 03 69 03 14 14 01 02",
			"Pump at 873 rpm (20 percent), liquid at 24.3 degrees Celsius\n",
			"  channel 6: The right colors", "  channel 3: The right colors")
		if n := strings.Count(c.report.String(), "sent output report 74 01"); n != 1 {
			t.Errorf("%d pump reads written out", n)
		}
	}
}

func TestThePumpIsReadWhileTheTesterLooks(t *testing.T) {
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
	c.press("1", "").then(key2{after: 62 * time.Second}).press("stop", "n", "")
	c.run()
	if n := c.coolerReads(t); n < 12 || n > 16 {
		t.Errorf("%d pump reads in 65 seconds", n)
	}
}

func TestATroubledPumpEndsTheNZXTPart(t *testing.T) {
	for name, tt := range map[string]struct {
		answer, cause string
	}{
		"warm":       {pumpWarm, "29.3"},
		"hot":        {pumpHot, "59.0"},
		"stopped":    {pumpStopped, "0 rpm"},
		"no reading": {pumpNothing, "no reading"},
	} {
		c := pumpBench(t, 0x300c, 64, append(bothNZXT(t), deviceOf(t, 0x1532, 0x0099))...)
		c.press("1 2 3", "").press("n", "n", "n", "").press("?", "").then(key2{after: 3 * time.Second, do: func() { c.answer = tt.answer }})
		c.startCAM(time.Hour).press("n", "")
		if code := c.run(); code != 0 {
			t.Fatalf("%s: code %d\n%s", name, code, c.out.String())
		}
		if c.opens(0x201f) != 1 || c.opens(0x2012) != 0 || c.opens(0x0099) != 1 {
			t.Errorf("%s: opened %d, %d and %d times", name, c.opens(0x201f), c.opens(0x2012), c.opens(0x0099))
		}
		text := textKrakenAlarm
		if name == "no reading" {
			text = textKrakenSilent
		}
		out := c.out.String()
		wants(t, name, out, text, "The test skips the NZXT RGB Controller.")
		if !strings.Contains(out, text+"\n\n"+textKrakenUrgent+"\n") {
			t.Errorf("%s: CAM isn't asked for right after", name)
		}
		if n := strings.Count(out, textKrakenUrgent); n != 1 || strings.Contains(out, textKrakenAgain) {
			t.Errorf("%s: asked %d times to start CAM", name, n)
		}
		wants(t, name, c.report.String(), tt.cause, "  channel 1: not tested", "  the logo: "+textNoneTyped)
	}
}

func TestTroubleBetweenTwoDevicesAndAtTheEnd(t *testing.T) {
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)...)
	c.press("1 2", "", "?").press("n", "n", "n", "n", "n", "n")
	c.then(key2{text: "n", after: 3 * time.Second, do: func() { c.answer = pumpStopped }})
	c.startCAM(time.Hour).press("n", "")
	if code := c.run(); code != 0 {
		t.Errorf("code %d\n%s", code, c.out.String())
	}
	if c.opens(0x2012) != 0 {
		t.Error("the second device was opened")
	}
	wants(t, "screen", c.out.String(), textKrakenAlarm+"\n\n"+textKrakenUrgent+"\n"+textNext+"\nThe test skips the NZXT RGB Controller.\n")

	c = pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
	c.press("1", "", "?").press("n", "n", "n")
	c.then(key2{text: "n", after: 3 * time.Second, do: func() { c.answer = pumpStopped }})
	c.startCAM(time.Hour).press("n", "")
	if code := c.run(); code != 0 {
		t.Errorf("code %d\n%s", code, c.out.String())
	}
	if out := c.out.String(); strings.Count(out, textKrakenAgain) != 1 || strings.Count(out, textKrakenUrgent) != 1 {
		t.Errorf("CAM isn't asked for again after the alarm:\n%s", out)
	}
}

func TestASmallRiseIsFine(t *testing.T) {
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
	c.press("1", "", "?", "").then(key2{after: 3 * time.Second, do: func() { c.answer = pumpWarmer }})
	c.then(key2{after: time.Minute}).press("", "1").press(zoneKeys...).press(zoneKeys...)
	c.startCAM(3*time.Second).press("n", "")
	if code := c.run(); code != 0 {
		t.Errorf("code %d", code)
	}
	wants(t, "report", c.report.String(), "liquid at 29.2 degrees Celsius", "  channel 3: The right colors")
}

func TestWithoutAPumpReadingNoNZXTDeviceIsOpened(t *testing.T) {
	unlisted := func(c *cooled) { c.cs[len(c.cs)-1].Caps = c.cs[len(c.cs)-1].Caps[:3] }
	for name, change := range map[string]func(*cooled){
		"ff ff":          func(c *cooled) { c.answer = pumpNothing },
		"silent":         func(c *cooled) { c.silent = 1 << 20 },
		"not listed":     unlisted,
		"already hot":    func(c *cooled) { c.answer = pumpHot },
		"standing still": func(c *cooled) { c.answer = pumpStopped },
		"not opened": func(c *cooled) {
			open := c.sys.Open
			c.sys.Open = func(col device.HIDCollection, u Use) (Handle, error) {
				if col.Path == "the cooler" {
					return nil, errors.New("access denied")
				}
				return open(col, u)
			}
		},
	} {
		c := pumpBench(t, 0x3012, 512, bothNZXT(t)...)
		change(c)
		c.press("1 2", "")
		c.startCAM(3*time.Second).press("n", "")
		if code := c.run(); code != 0 {
			t.Errorf("%s: code %d", name, code)
		}
		if c.opens(0x2012)+c.opens(0x201f) != 0 {
			t.Errorf("%s: an NZXT device was opened", name)
		}
		c.coolerReads(t)
		wants(t, name, c.out.String(), "The test skips the NZXT RGB Controller.", textKrakenUrgent, textNothingShown)
	}
}

func TestOneMissedAnswerIsAskedForAgain(t *testing.T) {
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
	c.silent = 1
	c.press("1", "", "?").press(zoneKeys...).press(zoneKeys...).press(zoneKeys...)
	c.startCAM(3*time.Second).press("n", "")
	if code := c.run(); code != 0 {
		t.Errorf("code %d", code)
	}
	wants(t, "report", c.report.String(), "  channel 3: The right colors")
}

func TestWithoutAKrakenOnlyCAMIsAskedFor(t *testing.T) {
	c := pumpBench(t, 0x3012, 0, bothNZXT(t)...)
	c.press("1 2", "", "?").press("n", "n", "n", "n", "n", "n", "n", "")
	c.press("?", "n", "n", "n", "n", "", "n", "")
	if code := c.run(); code != 0 {
		t.Errorf("code %d\n%s", code, c.out.String())
	}
	if n := strings.Count(c.out.String(), textCAMIfUsed); n != 1 || len(c.fakes) != 2 || strings.Contains(c.out.String(), textKrakenAgain) {
		t.Errorf("asked %d times, opened %d times", n, len(c.fakes))
	}
}

func TestCAMThatStartsTakesThePumpBack(t *testing.T) {
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
	reads := 0
	c.press("1", "", "?", "").then(key2{after: 3 * time.Second, do: func() { c.running = []string{"NZXT CAM.exe"} }})
	c.then(key2{after: time.Second, do: func() { reads = c.coolerReads(t) }})
	c.then(key2{after: time.Minute, do: func() {
		if n := c.coolerReads(t); n != reads {
			t.Errorf("%d pump reads while CAM ran", n-reads)
		}
		c.running = nil
	}})
	c.press(zoneKeys...).press("n", "n")
	c.startCAM(3*time.Second).press("n", "")
	if code := c.run(); code != 0 {
		t.Errorf("code %d\n%s", code, c.out.String())
	}
	if len(c.cooler()) != 2 {
		t.Errorf("the cooler was opened %d times", len(c.cooler()))
	}
	wants(t, "report", c.report.String(), "  channel 1: The right colors")

	c = pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
	c.running = []string{"NZXT CAM.exe"}
	c.press("1", "", "s", "", "s", "n", "")
	c.run()
	if strings.Contains(c.out.String(), textKrakenAgain) || len(c.fakes) != 0 {
		t.Error("asks to start CAM while it runs")
	}
}

func TestThePumpIsReadNextToOtherLightingPrograms(t *testing.T) {
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
	c.running = []string{"NZXT CAM.exe", "OpenRGB.exe"}
	c.press("1", "").then(key2{after: 3 * time.Second, do: func() { c.running = []string{"OpenRGB.exe"} }})
	c.then(key2{after: 10 * time.Minute, text: "stop"}).press("n", "")
	c.run()
	if n := c.coolerReads(t); n < 110 || n > 130 {
		t.Errorf("%d pump reads in 10 minutes next to OpenRGB", n)
	}
	if c.opens(0x2012) != 0 {
		t.Error("the NZXT device was opened next to OpenRGB")
	}
	wants(t, "screen", c.out.String(), "Still running: NZXT CAM, OpenRGB. Close them, ", "Still running: OpenRGB. Close it, ")

	unlisted := false
	for name, change := range map[string]func(*cooled){
		"OpenRGB starts and the pump stops": func(c *cooled) { c.running, c.answer = []string{"OpenRGB.exe"}, pumpStopped },
		"the programs can't be listed":      func(*cooled) { unlisted = true },
	} {
		unlisted = false
		c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
		c.sys.Programs = func() ([]string, error) {
			if unlisted {
				return nil, errors.New("no list")
			}
			return c.running, nil
		}
		c.press("1", "", "").then(key2{after: 3 * time.Second, do: func() { change(c) }})
		c.then(key2{after: 10 * time.Minute, text: "stop"}).press("n", "")
		now := c.now
		c.sys.Out = &firstTime{w: &c.out, text: textKrakenUrgent, now: func() time.Time { return c.now }, at: &now}
		c.run()
		wants(t, name, c.out.String(), textKrakenUrgent)
		if took := now.Sub(time.Date(2026, 12, 24, 15, 4, 5, 678e6, time.UTC)); took > 30*time.Second {
			t.Errorf("%s: CAM was asked for after %v", name, took)
		}
	}
}

type firstTime struct {
	w    io.Writer
	text string
	now  func() time.Time
	at   *time.Time
	done bool
}

func (f *firstTime) Write(b []byte) (int, error) {
	if !f.done && strings.Contains(string(b), f.text) {
		*f.at, f.done = f.now(), true
	}
	return f.w.Write(b)
}

func TestOneFailedProgramListIsTriedAgain(t *testing.T) {
	calls := 0
	running := func() ([]string, error) {
		if calls++; calls == 1 {
			return nil, errors.New("no list")
		}
		return []string{"OpenRGB.exe"}, nil
	}
	if err := watchGuardFor(running, nzxtPrograms)(); err != nil || calls != 2 {
		t.Errorf("%v after %d lists", err, calls)
	}
}

func TestAnotherNZXTCoolerMeansNoNZXTColors(t *testing.T) {
	for _, product := range []uint16{0x170e, 0x1715, 0x2007, 0x2014, 0x3008, 0x300e, 0x3014} {
		c := pumpBench(t, product, 64, bothNZXT(t)...)
		c.press("1 2", "")
		c.startCAM(3*time.Second).press("n", "")
		if code := c.run(); code != 0 {
			t.Errorf("%04x: code %d", product, code)
		}
		if len(c.fakes) != 0 {
			t.Errorf("%04x: %d devices were opened", product, len(c.fakes))
		}
		wants(t, "screen", c.out.String(), textKrakenSilent, textKrakenUrgent, "The test skips the NZXT RGB Controller.")
		wants(t, "report", c.report.String(), fmt.Sprintf("1e71:%04x", product))
	}
}

func TestCAMThatStaysClosedIsAskedForAgain(t *testing.T) {
	next := slices.Repeat([]string{"n"}, 12)
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0], theDevice(t, 0x5711))
	c.press("1 2", "", "?").press("n", "n", "n", "n", "", "").press(next...).press("n", "")
	if code := c.run(); code != 0 {
		t.Errorf("code %d\n%s", code, c.out.String())
	}
	out := c.out.String()
	wants(t, "screen", out, textKrakenAgain+"\n"+textNext+"\n\n"+textCAMNotYet+"\n"+textNext+"\n\nNext: the Gigabyte lighting controller.\n")
	if n := strings.Count(out, textKrakenAgain); n != 2 || strings.LastIndex(out, textKrakenAgain) < strings.Index(out, "The Gigabyte lighting controller test is done.") {
		t.Errorf("asked %d times to start CAM, want once more at the end", n)
	}

	c = pumpBench(t, 0x300c, 64, bothNZXT(t)[0], theDevice(t, 0x5711))
	c.press("1 2", "", "?").press("n", "n", "n", "n", "")
	c.startCAM(3*time.Second).press(next...).press("n", "")
	c.run()
	if n := strings.Count(c.out.String(), textKrakenAgain); n != 1 {
		t.Errorf("asked %d times to start CAM, which runs", n)
	}
}

func TestTheTestOnlyPromisesToAskForCAMWhenItWill(t *testing.T) {
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)...)
	c.press("1 2", "", "?").press("n", "n", "n", "n", "n", "n", "n", "").press("?", "n", "n", "n", "n")
	c.startCAM(3*time.Second).press("n", "")
	c.run()
	out := c.out.String()
	wants(t, "screen", out, textNZXTBack+"\n\n"+textCAMLater+"\n"+textNextDevice+"\n")
	if n := strings.Count(out, textCAMLater); n != 1 || strings.Index(out, textCAMLater) > strings.Index(out, textKrakenAgain) {
		t.Errorf("promised %d times, or after asking", n)
	}

	c = pumpBench(t, 0x300c, 64, bothNZXT(t)...)
	c.press("1 2", "", "").then(key2{after: 3 * time.Second, do: func() { c.answer = pumpStopped }})
	c.startCAM(time.Hour).press("n", "")
	c.run()
	if strings.Contains(c.out.String(), textCAMLater) {
		t.Error("promises to ask for CAM after it already did")
	}
}

func TestAKrakenIsOnlyListed(t *testing.T) {
	c := pumpBench(t, 0x3012, 512, bothNZXT(t)[0])
	c.press("2", "", "n", "")
	c.run()
	wants(t, "screen", c.out.String(), "The report now has the information from Windows about the NZXT Kraken Elite.\n")
}

func TestStoppingStillAsksForCAM(t *testing.T) {
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)[0])
	c.press("1", "", "stop", "n", "")
	if code := c.run(); code != 1 {
		t.Errorf("code %d", code)
	}
	wants(t, "screen", c.out.String(), textStopped, textKrakenAgain)
}

func TestTheCoolerTakesOnlyThePumpRead(t *testing.T) {
	for _, d := range watched(AllDevices()) {
		if len(d.packets()) != 1 {
			t.Errorf("%s has %d packets", d.Name, len(d.packets()))
		}
		for _, c := range []device.HIDCollection{d.Example, nzxtCollection(d.Product, 512, []byte{0x74}, []byte{0x75})} {
			g, err := newGate(d, c)
			if err != nil {
				t.Fatal(err)
			}
			g.h = NewFake(d, c)
			g.hooks = hooks{guard: func() error { return nil }, note: func(exchange) {}, sleep: func(time.Duration) {}, now: time.Now}
			for id := range 0x100 {
				for second := range 0x100 {
					err := g.send(outputPacket(byte(id), byte(second)))
					if want := id == 0x74 && second == 1; (err == nil) != want {
						t.Errorf("%02x %02x: %v", id, second, err)
					}
				}
			}
		}
		for _, id := range []byte{0x70, 0x72, 0x22, 0x26, 0x28, 0x2a, 0x30, 0x32, 0x36, 0x38} {
			if !slices.ContainsFunc(d.Never, func(f Forbidden) bool { return slices.Equal(f.Prefix, []byte{id}) }) {
				t.Errorf("%s doesn't name %02x as never sent", d.Name, id)
			}
		}
	}
	if n := len(watched(AllDevices())); n != 2 {
		t.Errorf("%d coolers", n)
	}
}

func TestTheDryRunReadsThePump(t *testing.T) {
	var out strings.Builder
	devs := bothNZXT(t)
	if code := Run(t.Context(), DrySystem(devs, &out)); code != 0 {
		t.Errorf("code %d", code)
	}
	wants(t, "dry run", out.String(), "packet: output report, 64 bytes: 74 01 + 62 x 00", "NZXT Kraken Elite V2 (1e71:3012): read only", textKrakenAgain, "second try")
}
