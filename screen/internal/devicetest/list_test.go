// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

func plainDevice(vendor, product uint16, name string, page uint16) device.HIDCollection {
	return device.HIDCollection{Path: name, Vendor: vendor, Product: product, Name: name, Interface: -1, Number: -1, UsagePage: page, Usage: 1}
}

func plainBench(t *testing.T, cs ...device.HIDCollection) *bench {
	b := newBench(t)
	b.cs = cs
	b.reads(nil)
	b.sys.Access.OpenHIDPP = func(uint16, uint16) (hidpp.Transport, error) { return nil, device.ErrNoReports }
	return b
}

func TestTheListHasOnlyGamingDevices(t *testing.T) {
	b := plainBench(t,
		plainDevice(0x046d, 0xc232, "Logitech_LGVirHid01", 1), plainDevice(0x046d, 0x407f, "USB Receiver", 0x59),
		plainDevice(0x1b1c, 0x1bf0, "Corsair virtual input device", 1), plainDevice(0x0b05, 0x1b9b, "USB Audio", 0xffc0),
		plainDevice(0x1038, 0x161c, "SteelSeries Apex 5", 1), plainDevice(0x1038, 0x1850, "SteelSeries Aerox 5", 1), plainDevice(0x048d, 0x8297, "ITE Device(8595)", 0xff89))
	b.press("1", "", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	wants(t, "screen", b.out.String(), textDevices+"\n1. Gigabyte motherboard lighting (048d:8297): read only\n2. SteelSeries Aerox 5 (1038:1850): read only\n3. SteelSeries Apex 5 (1038:161c): read only\n\n")
	wants(t, "report", b.report.String(), "\nConnected, but not chosen: 2\nLeft off the list, because they aren't gaming devices: 4\n", "Windows calls it: ITE Device(8595)\n")
	for _, name := range []string{"LGVir", "407f", "virtual", "USB Audio", "Apex", "Aerox"} {
		if strings.Contains(b.report.String(), name) {
			t.Errorf("%q is in the report", name)
		}
	}
}

func TestAnEmptyListWithOnlyVirtualDevices(t *testing.T) {
	b := plainBench(t, plainDevice(0x046d, 0xc232, "Logitech_LGVirHid01", 1))
	b.press("")
	if code := b.run(); code != 1 {
		t.Errorf("code %d", code)
	}
	wants(t, "screen", b.out.String(), textNoDevices)
}

func TestTheTesterNamesADeviceWithoutAName(t *testing.T) {
	keyboard, mouse := plainDevice(0x9512, 0x9512, "HID-compliant vendor-defined device", 0xff00), plainDevice(0x9512, 0x9512, "HID-compliant mouse", 1)
	b := plainBench(t, keyboard, mouse, plainDevice(0xe0ff, 2, "G3", 1), plainDevice(0x1234, 7, "Controller", 1))
	b.press("all", "", "Jane's Test Keyboard 65", "?", "", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	wants(t, "screen", b.out.String(),
		"1. Controller (1234:0007): read only\n2. Device without a name (9512:9512): read only\n3. G3 (e0ff:0002): read only\n",
		"\nController (1234:0007)\nWindows calls it: Controller\n"+textBrand+"\n",
		"\nDevice without a name (9512:9512)\nWindows calls it: HID-compliant vendor-defined device, HID-compliant mouse\n"+textBrand+"\n")
	if n := strings.Count(b.out.String(), textBrand); n != 3 {
		t.Errorf("asked %d times, want twice for the first device and once for the second", n)
	}
	wants(t, "report", b.report.String(), "Chosen: (name left out)'s Test Keyboard 65 (1234:0007), read only\n", "Chosen: Device without a name (9512:9512), read only\n",
		"Device (name left out)'s Test Keyboard 65 (1234:0007), release", "Question: "+textBrand+"\n")
}

func TestALongNameStaysShort(t *testing.T) {
	b := plainBench(t, plainDevice(0x1234, 7, "HID Device", 1))
	b.press("1", strings.Repeat("\u00e9", 200), "", "y", "")
	b.run()
	if len(b.urls) != 1 || len(b.urls[0]) >= addressMax || !strings.Contains(b.report.String(), "Chosen: "+strings.Repeat("\u00e9", 60)+" (1234:0007)") {
		t.Errorf("%q\n%s", b.urls, b.report.String())
	}
}

func TestTwoDevicesWithOneName(t *testing.T) {
	b := plainBench(t, plainDevice(0x1038, 0x12c4, "SteelSeries Arctis 9", 0x0c), plainDevice(0x1038, 0x12c2, "SteelSeries Arctis 9", 0xffc0))
	b.press("all", "", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "1. SteelSeries Arctis 9, number 1 (1038:12c2): read only\n2. SteelSeries Arctis 9, number 2 (1038:12c4): read only\n")
}

func TestTwoReceiversKeepTheNamesOfTheirDevices(t *testing.T) {
	first, second := plainDevice(0x046d, 0xc539, "USB Receiver", 0xff00), plainDevice(0x046d, 0xc547, "USB Receiver", 0xff00)
	b := plainBench(t, first, second)
	b.sys.Access.OpenHIDPP = func(_, product uint16) (hidpp.Transport, error) {
		m := hidpp.NewFakeMouse()
		m.Name = map[uint16]string{0xc539: "A mouse", 0xc547: "A keyboard"}[product]
		return m.Transport(), nil
	}
	b.press("all", "", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "1. Logitech receiver, number 1 (046d:c539): read only\n")
	wants(t, "report", b.report.String(), "The A mouse is connected through the Logitech receiver (046d:c539).\n", "The A keyboard is connected through the Logitech receiver (046d:c547).\n",
		"\nResults by step\nA mouse (046d:c539): read only\nA keyboard (046d:c547): read only\n")
}

func TestTheReportNamesTheMakersProgram(t *testing.T) {
	for file, want := range map[string]struct {
		vendor uint16
		name   string
	}{
		"lghub_agent.exe":               {0x046d, "Logitech G HUB"},
		"SteelSeriesGG.exe":             {0x1038, "SteelSeries GG"},
		"iCUE.exe":                      {0x1b1c, "iCUE"},
		"RGBFusion.exe":                 {0x048d, "RGB Fusion"},
		"RazerAppEngine.exe":            {0x1532, "Razer Synapse"},
		"NZXT CAM.exe":                  {0x1e71, "NZXT CAM"},
		"ArmouryCrate.exe":              {0x0b05, "Armoury Crate"},
		"AsrPolychromeRGB.exe":          {0x26ce, "ASRock Polychrome"},
		"L-Connect 3.exe":               {0x0cf2, "L-Connect"},
		"StreamDeck.exe":                {0x0fd9, textDeckSoftware},
		"MSI Center.exe":                {0x1462, "MSI Center"},
		"Turtle Beach Swarm II.exe":     {0x10f5, "Swarm II"},
		"Base Camp.exe":                 {0x3282, "Base Camp"},
		"OpenRGB.exe":                   {0x9999, "OpenRGB"},
		"logi_lamparray_service.exe":    {0x046d, "Logitech LampArray Service"},
		"Turtle Beach Device Service.x": {0x10f5, ""},
	} {
		b := plainBench(t, plainDevice(want.vendor, 0xfff0, "A gaming thing", 1))
		b.running = []string{"explorer.exe", file}
		b.press("1", "", "n", "")
		b.run()
		line := "Also running: " + want.name + "\n"
		if got := strings.Contains(b.report.String(), "Also running:"); got != (want.name != "") || got && !strings.Contains(b.report.String(), line) {
			t.Errorf("%s: the report lacks %q:\n%s", file, line, b.report.String())
		}
	}
	b := plainBench(t, plainDevice(0x1038, 0xfff0, "A gaming thing", 1))
	b.running = []string{"lghub.exe"}
	b.press("1", "", "n", "")
	b.run()
	if strings.Contains(b.report.String(), "Also running") {
		t.Error("the program of another maker is named")
	}
}

func TestTheNameOfRazersSoftwareIsExplained(t *testing.T) {
	b := keyboardBench(t)
	b.press("1", "", "stop", "n", "")
	b.run()
	wants(t, "report", b.report.String(), "Windows calls it: RzVirt_01\n"+textRazerName+"\n")
}

func TestTheNumbersOfAnASUSBoardAreShownAsTheyAre(t *testing.T) {
	d, _ := boardReader(auraExample(0x1aa6))
	a := make([]byte, 65)
	a[1], a[6], a[0x1f], a[0x21] = 0x30, 4, 0, 2
	want := []string{"addressable headers: 4 (this count may include the board's own lights)", "LEDs including RGB headers: 0", "RGB headers: 2"}
	if got := d.Reads[1].Facts(a); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestTheNZXTCodeThatIsKnownHasItsName(t *testing.T) {
	b := nzxtBench(t, 0x2012, 64)
	b.setup = nzxtAnswers(t, 64, " 03 15 15 00 00 00 00 13 00 00 00 00 00")
	b.press("1", "", "stop", "n", "")
	b.run()
	wants(t, "report", b.report.String(), "Connected: channel 1: 15 15 (15 is an F120 RGB Duo fan); channel 2: 13; channel 3: nothing\n")
}

func TestTwoOfTheSameDeviceEachHaveTheirReports(t *testing.T) {
	b := newBench(t, outputDevice(2, 0xe0, 353))
	second := b.cs[0]
	second.Path = "second"
	b.cs = append(b.cs, second)
	b.press("all", "", "stop", "n", "")
	b.run()
	if n := strings.Count(b.report.String(), "input 353, output 353"); n != 4 {
		t.Errorf("%d reports listed, want both for each of the two:\n%s", n, b.report.String())
	}
}

func TestTheReportsOfAKrakenAreListedOnce(t *testing.T) {
	for keys, want := range map[string]int{"all": 1, "1": 1} {
		c := pumpBench(t, 0x3012, 512, bothNZXT(t)[0])
		c.reads(krakenReads)
		c.press(keys, "", "stop", "n", "")
		c.run()
		if n := strings.Count(c.report.String(), "input 512, output 512"); n != want {
			t.Errorf("%s: listed %d times, want %d:\n%s", keys, n, want, c.report.String())
		}
		wants(t, "report", c.report.String(), "Watching the NZXT Kraken Elite V2 (1e71:3012)")
	}
}
