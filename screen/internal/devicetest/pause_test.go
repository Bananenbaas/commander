// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
)

func TestTheReportTellsWhatHappenedInAPause(t *testing.T) {
	b := newBench(t, featureDevice())
	b.running = []string{"BoardStudio.exe", "OpenRGB.exe"}
	b.press("1", "", "", "s", "", "s", "n", "")
	b.run()
	wants(t, "report", b.report.String(),
		" Paused: running: Board Studio, OpenRGB\n15:04:14.678 The tester pressed Enter to try again.\n15:04:14.678 Paused: running: Board Studio, OpenRGB\n15:04:17.678 The tester skipped the device.\nPut aside for now.\n",
		"  Skipped because Board Studio and OpenRGB were running: Header 1, Header 2, Header 3.\n")
}

func TestWhyADeviceWasSkipped(t *testing.T) {
	for want, err := range map[string]error{
		"NZXT CAM was running":                                &BlockedError{Programs: []string{"NZXT CAM"}},
		"one, two and three were running":                     &BlockedError{Programs: []string{"one", "two", "three"}},
		"Dynamic Lighting in Windows was on":                  &BlockedError{Windows: true},
		"Dynamic Lighting in Windows may have been on":        &BlockedError{Windows: true, Unset: true},
		"the test couldn't check Dynamic Lighting in Windows": &BlockedError{Windows: true, Err: errors.New("x")},
		"the test couldn't check which programs were running": &BlockedError{Err: errors.New("x")},
		"it wasn't connected anymore":                         errGone,
		"it couldn't be opened":                               &openError{err: errors.New("x")},
		"you chose to skip this device":                       errors.New("x"),
	} {
		if got := skipReason(err); got != want {
			t.Errorf("%v: %q, want %q", err, got, want)
		}
	}
}

func TestASkippedBoardWasNotRead(t *testing.T) {
	c := auraExample(0x19af)
	c.Name = "AURA LED Controller"
	b := boardBench(t, c)
	b.running = []string{"ArmouryCrate.exe", "LightingService.exe"}
	b.press("1", "", "s", "n", "")
	b.run()
	wants(t, "report", b.report.String(), "Summary\nAURA LED Controller (0b05:19af)\n  Skipped because Armoury Crate and ASUS Aura were running: AURA LED Controller.\n",
		"\nResults by step\nAURA LED Controller (0b05:19af): "+textNotRead+"\n", "The report now has the information from Windows about the AURA LED Controller.\n")
	if strings.Contains(b.report.String(), textOnlyRead) {
		t.Error("the summary says it was read")
	}
}

func inUseBench(t *testing.T, release func(b *bench) bool) (*bench, *[]*readDevice) {
	b := newBench(t, deviceOf(t, 0x1e71, 0x2012))
	kraken := nzxtCollection(0x3012, 512, []byte{0x10, 0x30, 0x74}, []byte{0x11, 0x31, 0x75})
	kraken.Name = "NZXT Kraken Elite V2"
	b.cs = []device.HIDCollection{kraken}
	all := b.reads(krakenReads)
	open := b.sys.Access.OpenReports
	b.sys.Access.OpenReports = func(c device.HIDCollection) (deviceread.ReportTransport, error) {
		if !release(b) {
			return nil, errors.New("it is being used by another process")
		}
		return open(c)
	}
	return b, all
}

func TestAKrakenIsNeverWorthClosingItsProgram(t *testing.T) {
	for _, product := range []uint16{0x300c, 0x300e, 0x3012} {
		for name, running := range map[string][]string{"NZXT CAM was running": {"NZXT CAM.exe"}, "it couldn't be opened": nil} {
			b, all := inUseBench(t, func(*bench) bool { return false })
			b.cs[0].Product, b.running = product, running
			b.press("1", "", "n", "")
			if code := b.run(); code != 0 || len(*all) != 0 || len(b.keys) != 0 {
				t.Errorf("%04x: code %d, read %d times, %d keys left", product, code, len(*all), len(b.keys))
			}
			for _, asks := range []string{"Close ", "Start NZXT CAM", "To skip"} {
				if strings.Contains(b.out.String(), asks) {
					t.Errorf("%04x: the screen says %q", product, asks)
				}
			}
			wants(t, "report", b.report.String(), "  Skipped because "+name+": NZXT Kraken Elite V2.\n")
		}
	}
}

func busyMouse(t *testing.T, release func(b *bench) bool) (*bench, *[]*readDevice) {
	b := plainBench(t, device.HIDCollection{Path: "a", Vendor: 0x1532, Product: 0x007d, Name: "A mouse", Interface: 0, Number: -1, FeatureLen: 91})
	all := b.reads(razerAnswers)
	open := b.sys.Access.OpenFeature
	b.sys.Access.OpenFeature = func(c device.HIDCollection) (deviceread.FeatureTransport, error) {
		if !release(b) {
			return nil, errors.New("it is being used by another process")
		}
		return open(c)
	}
	return b, all
}

func TestADeviceInUseIsReadOnceItsProgramIsClosed(t *testing.T) {
	b, all := busyMouse(t, func(b *bench) bool { return len(b.running) == 0 })
	b.running = []string{"RazerAppEngine.exe"}
	b.press("1", "", "").then(key2{after: 3 * time.Second, do: func() { b.running = nil }}).press("n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if len(*all) != 1 || len((*all)[0].sent) != 10 {
		t.Fatalf("read %d times", len(*all))
	}
	wants(t, "screen", b.out.String(),
		"Still running: Razer Synapse. Close it, and also quit it from the system tray. Then press Enter.\nTo skip the A mouse, type s and press Enter.\n",
		"\nThe report now has the information from the A mouse.\n")
	wants(t, "report", b.report.String(), "Summary\nA mouse (1532:007d)\n  "+textOnlyRead+"\n", " Paused: running: Razer Synapse\n", " The tester pressed Enter to try again.\n")
	if strings.Contains(b.report.String(), "didn't answer") {
		t.Error("a device in use counts as silent")
	}
}

func TestADeviceInUseCanBeSkipped(t *testing.T) {
	b, all := busyMouse(t, func(*bench) bool { return false })
	b.running = []string{"RazerAppEngine.exe"}
	b.press("1", "", "s", "n", "")
	if code := b.run(); code != 0 || len(*all) != 0 {
		t.Fatalf("code %d, read %d times\n%s", code, len(*all), b.out.String())
	}
	wants(t, "screen", b.out.String(), "The test skips the A mouse.\n")
	wants(t, "report", b.report.String(), "  Skipped because Razer Synapse was running: A mouse.\n", "A mouse (1532:007d): "+textNotRead+"\n")

	b, _ = busyMouse(t, func(*bench) bool { return false })
	b.press("1", "", "s", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "The A mouse couldn't be opened. Close other programs that use it and press Enter.\n")
	wants(t, "report", b.report.String(), "  Skipped because it couldn't be opened: A mouse.\n")
}
func TestTheServiceOfAMakerIsNotBlamed(t *testing.T) {
	b := plainBench(t, device.HIDCollection{Path: "a", Vendor: 0x1532, Product: 0x007d, Name: "A mouse", Interface: 0, Number: -1, FeatureLen: 91})
	b.running = []string{"RazerCentralService.exe"}
	b.sys.Access.OpenFeature = func(device.HIDCollection) (deviceread.FeatureTransport, error) { return nil, errors.New("in use") }
	b.press("1", "", "s", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "The A mouse couldn't be opened.")
	wants(t, "report", b.report.String(), "Also running: Razer Central Service\n")
}

func TestTheSummaryTellsWhatEachReadGave(t *testing.T) {
	b := plainBench(t, plainDevice(0x1038, 0x161c, "SteelSeries Apex 5", 1),
		device.HIDCollection{Path: "a", Vendor: 0x1532, Product: 0x007d, Name: "Razer mouse", Interface: 0, Number: -1, FeatureLen: 91})
	b.press("all", "", "n", "")
	b.run()
	top, _, _ := strings.Cut(b.report.String(), "Commander device test")
	if want := "Summary\nRazer mouse (1532:007d)\n  The Razer mouse didn't answer.\nSteelSeries Apex 5 (1038:161c)\n  The report now has the information from Windows about the SteelSeries Apex 5.\n\n"; top != want {
		t.Errorf("%q, want %q", top, want)
	}
}
