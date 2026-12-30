// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func hubCollections(name string) []device.HIDCollection {
	hub := device.HIDCollection{
		Path: "the hub's colors", Device: "the hub", Vendor: 0x0cf2, Product: 0xa100, Release: 0x0100, Name: name, Interface: 1, Number: -1, UsagePage: 0xff72, Usage: 0xa1, OutputLen: 353,
		Caps: []device.HIDCap{{Kind: device.OutputReport, ReportID: 0xe0, BitSize: 8, Count: 352}},
	}
	other := hub
	other.Path, other.Interface, other.UsagePage, other.Usage = "the other one", 0, 1, 6
	return []device.HIDCollection{other, hub}
}

func hubBench(t *testing.T, name string) *bench {
	b := newBench(t, deviceOf(t, 0x0cf2, 0xa100))
	b.cs = hubCollections(name)
	return b
}

func hubPackets() []string {
	var out []string
	for c := range 4 {
		for _, led := range []string{"ff 00 00", "00 00 ff", "00 ff 00", "00 00 00"} {
			out = append(out, fmt.Sprintf("e0 %02x ", 0x30+c)+strings.Repeat(led, 64), fmt.Sprintf("e0 %02x 01 02", 0x10+c))
		}
	}
	return out
}

func TestTheUNIFANHub(t *testing.T) {
	b := hubBench(t, "LianLi-UNI FAN-SL-v1.8")
	waited := time.Duration(0)
	b.sys.Sleep = func(d time.Duration) { waited += d }
	b.press("1", "", "?").press(slices.Concat(zoneKeys, zoneKeys, zoneKeys, zoneKeys)...).press("", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if b.opened != 1 || b.fakes[0].c.Path != "the hub's colors" || b.fakes[0].Reads != 0 {
		t.Errorf("opened %d times, %q", b.opened, b.fakes[0].c.Path)
	}
	wantSent(t, b.fakes[0].Sent, 353, hubPackets()...)
	for i, want := range []string{
		"5e7012df8a4726b1", "e5be381f60f932b1", "2fbe2521bfe017e9", "e5be381f60f932b1", "faf944a38c8862d9", "e5be381f60f932b1", "8cd9427e33365b8f", "e5be381f60f932b1",
		"a11fd2846040dab6", "f92c9316025c152e", "91abd2746aada9e4", "f92c9316025c152e", "7399e5bd3b99e0c1", "f92c9316025c152e", "44a1ca3d9d9cb8a0", "f92c9316025c152e",
		"bdf08485e90e161d", "a829a7a08c04a87b", "bcf443513df2c133", "a829a7a08c04a87b", "3590873d02a6a20a", "a829a7a08c04a87b", "eb8412e587227c1c", "a829a7a08c04a87b",
		"f5c3f739f1056857", "b05f94ae94677f1d", "92ae286320b47993", "b05f94ae94677f1d", "8b37e90f818b82c9", "b05f94ae94677f1d", "3d5efbca978b7fd8", "b05f94ae94677f1d",
	} {
		if got := fmt.Sprintf("%x", sha256.Sum256(b.fakes[0].Sent[i]))[:16]; got != want {
			t.Errorf("report %d: hash %s, want %s", i+1, got, want)
		}
	}
	if waited != 32*5*time.Millisecond {
		t.Errorf("waited %v", waited)
	}
	wants(t, "report", b.report.String(), " Step 1 of 16: channel 1 turns red.\n", " Step 16 of 16: channel 4 turns off.\n", "L-Connect")
}

func TestOnlyVersion18OfTheHubGetsColors(t *testing.T) {
	for name, want := range map[string]bool{
		"LianLi-UNI FAN-SL-v1.8": true, "LianLi-UNI FAN-SL-v1.8  ": true, "LianLi-UNI FAN-SL-v1.7": false, "LianLi-UNI FAN-SL-v1.80": false, "HID Device": false, "": false,
	} {
		d := deviceOf(t, 0x0cf2, 0xa100)
		jobs := (System{Devices: []Device{d}}).jobsFrom(hubCollections(name))
		if len(jobs) != 1 || jobs[0].color != want {
			t.Errorf("%q: %d jobs, colors %v, want %v", name, len(jobs), jobs[0].color, want)
		}
	}
	cs := hubCollections("HID Device")
	cs[0].Name = "LianLi-UNI FAN-SL-v1.8"
	if jobs := (System{Devices: []Device{deviceOf(t, 0x0cf2, 0xa100)}}).jobsFrom(cs); !jobs[0].color {
		t.Error("the name of the device's other collection doesn't count")
	}

	b := hubBench(t, "LianLi-UNI FAN-SL-v1.7")
	b.press("1", "", "n", "")
	b.run()
	if b.opened != 0 {
		t.Errorf("opened %d times", b.opened)
	}
	wants(t, "report", b.report.String(), "No colors: "+textOtherHub+"\n")
}

func TestTheVersionBelongsToOneHub(t *testing.T) {
	d := deviceOf(t, 0x0cf2, 0xa100)
	older := func(device string) []device.HIDCollection {
		cs := hubCollections("LianLi-UNI FAN-SL-v1.7")
		for i := range cs {
			cs[i].Path, cs[i].Device = "older: "+cs[i].Path, device
		}
		return cs
	}
	for _, id := range []string{"the older hub", ""} {
		b := hubBench(t, "LianLi-UNI FAN-SL-v1.8")
		b.cs = append(older(id), b.cs...)
		jobs := (System{Devices: []Device{d}}).jobsFrom(b.cs)
		if len(jobs) != 1 || !jobs[0].color || jobs[0].path != "the hub's colors" {
			t.Fatalf("%q: %d jobs, the first goes to %q", id, len(jobs), jobs[0].path)
		}
		b.press("1", "", "?", "").then(key2{after: 3 * time.Second, do: func() {
			b.cs = append(hubCollections("LianLi-UNI FAN-SL-v1.7"), older(id)...)
			b.cs[2].Name, b.cs[3].Name = "LianLi-UNI FAN-SL-v1.8", "LianLi-UNI FAN-SL-v1.8"
			b.fakes[0].OnSend = func([]byte) error { return fmt.Errorf("not connected") }
		}}).press("stop", "n", "")
		b.run()
		if b.opened != 1 {
			t.Errorf("%q: opened %d times", id, b.opened)
		}
	}
}

func TestAHubOfAnotherVersionInTheSamePlace(t *testing.T) {
	b := hubBench(t, "LianLi-UNI FAN-SL-v1.8")
	b.press("1", "", "?", "").then(key2{after: 3 * time.Second, do: func() {
		b.cs = hubCollections("LianLi-UNI FAN-SL-v1.7")
		b.fakes[0].OnSend = func([]byte) error { return fmt.Errorf("not connected") }
	}}).press("stop", "n", "")
	b.run()
	if b.opened != 1 {
		t.Errorf("opened %d times", b.opened)
	}
}

func TestLianLiPacketsThatAreNeverSent(t *testing.T) {
	d := deviceOf(t, 0x0cf2, 0xa100)
	refuses(t, d, device.OutputReport,
		"e0 20", "e0 20 32", "e0 21 32", "e0 22 32", "e0 23 32", "e0 10 30", "e0 10 31 ff", "e0 10 32 04", "e0 10 32 34", "e0 10 33 00 01 02 03 08", "e0 10 34",
		"e0 10 42", "e0 10 62", "e0 10", "e0 11", "e0 13 05 02", "e0 12 02 02", "e0 10 01", "e0 10 01 00", "e0 10 01 02 01", "e0 10 01 02 00 08", "e0 14 01 02",
		"e0 34 ff", "e0 30 ff 00 00", "e0 50")
	for _, named := range [][]byte{{0xe0, 0x20}, {0xe0, 0x21}, {0xe0, 0x22}, {0xe0, 0x23}, {0xe0, 0x10, 0x31}, {0xe0, 0x10, 0x32}, {0xe0, 0x10, 0x33}, {0xe0, 0x10, 0x34}} {
		if !slices.ContainsFunc(d.Never, func(f Forbidden) bool { return slices.Equal(f.Prefix, named) }) {
			t.Errorf("% x isn't named as never sent", named)
		}
	}
}

func TestLConnectBlocks(t *testing.T) {
	for file, want := range map[string]string{
		"L-Connect 3.exe": "L-Connect", "L-Connect.exe": "L-Connect", "L ConnectSystem.exe": "L-Connect", "L-Connect-Service.exe": "L-Connect", "connect.exe": "",
	} {
		if got := strings.Join(programsIn([]string{file}, deviceOf(t, 0x0cf2, 0xa100).Programs), ","); got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
	b := hubBench(t, "LianLi-UNI FAN-SL-v1.8")
	b.running = []string{"L-Connect 3.exe"}
	b.press("1", "", "stop", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "\n"+textLConnect+"\nTo skip ")
	if strings.Contains(b.out.String(), "Close it") {
		t.Error("two texts say what to do first")
	}
	b = hubBench(t, "LianLi-UNI FAN-SL-v1.8")
	b.running = []string{"L-Connect 3.exe", "OpenRGB.exe"}
	b.press("1", "", "stop", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "Still running: OpenRGB. Close it, and also quit it from the system tray. Then press Enter.\n"+textLConnect)
}

func TestLConnectIsAskedForRightAfterTheHub(t *testing.T) {
	start := func(b *bench) key2 {
		return key2{after: 3 * time.Second, do: func() { b.running = []string{"L-Connect 3.exe"} }}
	}
	b := hubBench(t, "LianLi-UNI FAN-SL-v1.8")
	b.running = []string{"L-Connect 3.exe"}
	b.press("1", "").then(key2{after: 3 * time.Second, do: func() { b.running = nil }}).press("stop", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), textLConnectAgain)

	b = newBench(t, deviceOf(t, 0x0cf2, 0xa100), theDevice(t, 0x5711))
	b.running = []string{"L-Connect 3.exe"}
	b.press("1 2", "").then(key2{after: 3 * time.Second, do: func() { b.running = nil }}).press("?").press(slices.Repeat([]string{"n", "?"}, 4)...).then(start(b)).press(slices.Repeat([]string{"n"}, 12)...).press("n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d\n%s", code, b.out.String())
	}
	out := b.out.String()
	wants(t, "screen", out, textLianLiBack+"\n\n"+textLConnectAgain+"\n"+textNext+"\n\nNext: the Gigabyte lighting controller.\n")
	if n := strings.Count(out, textLConnectAgain); n != 1 {
		t.Errorf("asked %d times to start L-Connect", n)
	}

	b = hubBench(t, "LianLi-UNI FAN-SL-v1.8")
	b.running = []string{"L-Connect 3.exe"}
	b.press("1", "", "s", "", "s", "n", "")
	b.run()
	if strings.Contains(b.out.String(), textLConnectAgain) {
		t.Error("asks to start L-Connect while it runs")
	}

	b = hubBench(t, "LianLi-UNI FAN-SL-v1.8")
	b.press("1", "", "?").press(slices.Repeat([]string{"n", "?"}, 4)...).press("", "n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d", code)
	}
	wants(t, "screen", b.out.String(), textLConnectIfUsed)
	if strings.Contains(b.out.String(), textLConnectAgain) {
		t.Error("says again about a program that never ran")
	}
}

func TestAChannelQuestionCanStopBeforeAnyColor(t *testing.T) {
	for _, a := range []string{"stop", "none"} {
		b := hubBench(t, "LianLi-UNI FAN-SL-v1.8")
		b.press("1", "", a, "n", "")
		b.run()
		if len(b.sent()) != 0 {
			t.Fatal(b.sent())
		}
	}
}

func TestOnlyConnectedChannelsGetColors(t *testing.T) {
	b := hubBench(t, "LianLi-UNI FAN-SL-v1.8")
	b.press("1", "", "1 5", "1 2 2").press(zoneKeys...).press("n", "", "n", "")
	if b.run() != 0 {
		t.Fatal(b.out.String())
	}
	wantSent(t, b.fakes[0].Sent, 353, slices.Concat(hubPackets()[:10], hubPackets()[14:16])...)
	wants(t, "report", b.report.String(), "channel 1: The right colors", "channel 2: "+textNoneTyped, "channel 3: nothing connected", "channel 4: nothing connected")
}
