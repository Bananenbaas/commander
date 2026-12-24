// SPDX-License-Identifier: GPL-2.0-or-later

package winsvc

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode"
)

// fakeBackend records what it is asked. No test of this package reaches a
// real service.
type fakeBackend struct {
	calls []string
	state State
}

func (f *fakeBackend) State(name string) (State, error) {
	f.calls = append(f.calls, "state "+name)
	return f.state, nil
}

func (f *fakeBackend) Off(name string) error {
	f.calls = append(f.calls, "off "+name)
	return nil
}

func (f *fakeBackend) On(name string) error {
	f.calls = append(f.calls, "on "+name)
	return nil
}

// TestTheTable keeps the table at its entries: adding a service is a
// decision, and this test is where it shows.
func TestTheTable(t *testing.T) {
	want := []Service{
		{Name: "logi_lamparray_service", Display: "Logitech LampArray Service", Device: "g703", Help: "logitech-lamparray-service"},
		{Name: "BaseCampService", Display: "BaseCampService", Device: "displaypad", Help: "base-camp-service"},
		{Name: "RGBFusion.exe", Display: "RGBFusion.exe", Device: "motherboard", Help: "gigabyte-rgb-fusion", Program: true},
	}
	if got := Known(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the table is %+v, want %+v", got, want)
	}
	// What Known gives is a copy.
	Known()[0].Name = "other"
	Known()[1].Name = "other"
	Known()[2].Name = "other"
	for _, name := range []string{"logi_lamparray_service", "BaseCampService", "RGBFusion.exe"} {
		if _, ok := Lookup(name); !ok {
			t.Fatalf("the table was changed through Known: %s is gone", name)
		}
	}
	for device, name := range map[string]string{"g703": "logi_lamparray_service", "displaypad": "BaseCampService", "motherboard": "RGBFusion.exe"} {
		if s, ok := ForDevice(device); !ok || s.Name != name {
			t.Fatalf("ForDevice(%s) = %+v, %v", device, s, ok)
		}
	}
	for _, device := range []string{"kb7", "", "G703", "DisplayPad", "BaseCampService"} {
		if _, ok := ForDevice(device); ok {
			t.Fatalf("the device %q has a service", device)
		}
	}
	// One service per device at most: ForDevice finds the first only.
	seen := map[string]bool{}
	for _, s := range Known() {
		if seen[s.Device] {
			t.Fatalf("the device %s has two services", s.Device)
		}
		seen[s.Device] = true
	}
}

// headingAnchor is the anchor GitHub gives a heading of a Markdown file:
// lower case, spaces as hyphens, and every character but letters, digits,
// hyphens and underscores left out.
func headingAnchor(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(heading)) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// TestHelpPages keeps the help of every service of the table: its address
// is HelpPage with the service's anchor, and that anchor is a heading of
// docs/vendor-services.md, the file HelpPage shows.
func TestHelpPages(t *testing.T) {
	if HelpPage != "https://github.com/Bananenbaas/commander/blob/main/docs/vendor-services.md" {
		t.Fatalf("HelpPage is %q", HelpPage)
	}
	doc, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "vendor-services.md"))
	if err != nil {
		t.Fatal(err)
	}
	anchors := map[string]int{}
	for _, line := range strings.Split(strings.ReplaceAll(string(doc), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			anchors[headingAnchor(strings.TrimLeft(line, "#"))]++
		}
	}
	for _, s := range Known() {
		if s.Help == "" {
			t.Errorf("%s has no anchor", s.Name)
			continue
		}
		if want := HelpPage + "#" + s.Help; s.HelpURL() != want {
			t.Errorf("%s: HelpURL %q, want %q", s.Name, s.HelpURL(), want)
		}
		if n := anchors[s.Help]; n != 1 {
			t.Errorf("%s: docs/vendor-services.md has %d headings with the anchor %q, want 1", s.Name, n, s.Help)
		}
	}
}

// TestUnknownNamesNeverReachTheBackend keeps the table the allow-list: a
// name outside it is refused before anything is asked of Windows.
func TestUnknownNamesNeverReachTheBackend(t *testing.T) {
	for _, name := range []string{
		"", "Spooler", "wuauserv", "WinDefend",
		"LOGI_LAMPARRAY_SERVICE", "logi_lamparray_service ", " logi_lamparray_service",
		"logi_lamparray_service\x00", "Logitech LampArray Service", "lghub_updater",
		"basecampservice", "BASECAMPSERVICE", "BaseCampService ", " BaseCampService",
		"BaseCampService\x00", "BaseCamp.Service.exe", "BaseCamp.Service", "Base Camp service",
		"BaseCampServic", "displaypad",
		"RGBFusion", "rgbfusion.exe", "RGBFusion.exe ", `C:\RGBFusion.exe`, "SelLed.exe", "SelLedV2.exe", "RunLed.exe",
		"GvLedServices.exe", "motherboard",
	} {
		f := &fakeBackend{}
		c := Control{Backend: f}
		if _, err := c.State(name); !errors.Is(err, ErrUnknown) {
			t.Errorf("State(%q): %v, want ErrUnknown", name, err)
		}
		if err := c.Off(name); !errors.Is(err, ErrUnknown) {
			t.Errorf("Off(%q): %v, want ErrUnknown", name, err)
		}
		if err := c.On(name); !errors.Is(err, ErrUnknown) {
			t.Errorf("On(%q): %v, want ErrUnknown", name, err)
		}
		if len(f.calls) != 0 {
			t.Errorf("%q reached the backend: %v", name, f.calls)
		}
	}
}

func TestKnownNamesReachTheBackend(t *testing.T) {
	for _, name := range []string{"logi_lamparray_service", "BaseCampService"} {
		f := &fakeBackend{state: State{Installed: true, Running: true, Start: StartAuto}}
		c := Control{Backend: f}
		st, err := c.State(name)
		if err != nil || st != f.state {
			t.Fatalf("State(%s): %+v, %v", name, st, err)
		}
		if err := c.Off(name); err != nil {
			t.Fatal(err)
		}
		if err := c.On(name); err != nil {
			t.Fatal(err)
		}
		want := []string{"state " + name, "off " + name, "on " + name}
		if !reflect.DeepEqual(f.calls, want) {
			t.Fatalf("the backend got %v, want %v", f.calls, want)
		}
	}
}

func TestSwitchedOff(t *testing.T) {
	for _, c := range []struct {
		st   State
		want bool
	}{
		{State{}, false},
		{State{Installed: true, Start: StartManual}, true},
		{State{Installed: true, Running: true, Start: StartManual}, false},
		{State{Installed: true, Start: StartAuto}, false},
		{State{Installed: true, Start: StartDisabled}, false},
		{State{Installed: true, Start: StartOther}, false},
	} {
		if got := c.st.SwitchedOff(); got != c.want {
			t.Errorf("%+v: SwitchedOff %v, want %v", c.st, got, c.want)
		}
	}
}
