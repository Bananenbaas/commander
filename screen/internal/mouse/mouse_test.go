// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

const testdata = "../g703/testdata"

// measured is the fake mouse holding the measured sectors.
func measured(t *testing.T) *hidpp.FakeMouse {
	t.Helper()
	return mousetest.Measured(t, testdata)
}

// file reads a file of the testdata.
func file(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(testdata, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// logs makes o keep its log lines and returns them.
func logs(o *mouse.Owner) func() []string {
	var mu sync.Mutex
	var lines []string
	o.Logf = func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(format, args...))
	}
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(lines)
	}
}

// onboardIndex is the feature index of the onboard profiles on fm.
func onboardIndex(fm *hidpp.FakeMouse) byte {
	return byte(slices.Index(fm.Features, hidpp.FeatureOnboardProfiles) + 1)
}

// openWith makes o open fm on connections whose every request goes through
// hook first.
func openWith(o *mouse.Owner, fm *hidpp.FakeMouse, hook func(req []byte)) {
	o.Open = func() (*hidpp.Device, error) {
		tr := fm.Transport()
		answer := tr.Answer
		tr.Answer = func(req []byte) [][]byte {
			hook(req)
			return answer(req)
		}
		return hidpp.New(tr, hidpp.MouseIndex), nil
	}
}

// allClosed fails when a connection to fm was left open.
func allClosed(t *testing.T, fm *hidpp.FakeMouse) {
	t.Helper()
	for i, tr := range fm.Transports() {
		if !tr.Closed() {
			t.Errorf("connection %d was left open", i)
		}
	}
}

// withSector returns sector with the bytes at off set and the check value
// made right.
func withSector(sector []byte, off int, b ...byte) []byte {
	s := bytes.Clone(sector)
	copy(s[off:], b)
	crc := g703.CRC(s[:253])
	s[253], s[254] = byte(crc>>8), byte(crc)
	return s
}

func TestReadTheMeasuredMouse(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	r, err := o.Read()
	if err != nil {
		t.Fatal(err)
	}
	if !r.Found || r.Name != "G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO" || r.Protocol != "4.2" {
		t.Fatalf("reading %+v", r)
	}
	if r.Mode != hidpp.ModeOnboard || r.GHub {
		t.Errorf("mode %02x, G HUB %v", r.Mode, r.GHub)
	}
	if r.Sector != 1 || !bytes.Equal(r.Base, file(t, "sector-0001.bin")) {
		t.Errorf("sector %04x, base % x", r.Sector, r.Base)
	}
	if !r.Readable || r.Profile == nil {
		t.Fatal("not readable")
	}
	if b := r.Profile.Button(g703.ButtonBack); b.Kind != g703.KindMouse || b.Button != g703.MouseBack {
		t.Errorf("the fourth button is %+v", b)
	}
	if r.Defaults {
		t.Error("defaults without a save")
	}
	allClosed(t, fm)
}

func TestReadSendsNoWrite(t *testing.T) {
	fm := measured(t)
	if _, err := mousetest.Owner(t, fm).Read(); err != nil {
		t.Fatal(err)
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Fatalf("Read sent %d writes", len(w))
	}
	onlyAllowed(t, fm)
}

func TestReadNotFound(t *testing.T) {
	cases := map[string]func(fm *hidpp.FakeMouse, o *mouse.Owner){
		"no receiver": func(fm *hidpp.FakeMouse, o *mouse.Owner) {
			o.Open = func() (*hidpp.Device, error) { return nil, hidpp.ErrNotFound }
		},
		"not this system": func(fm *hidpp.FakeMouse, o *mouse.Owner) {
			o.Open = func() (*hidpp.Device, error) { return nil, hidpp.ErrUnsupported }
		},
		"switched off": func(fm *hidpp.FakeMouse, o *mouse.Owner) { fm.Off = true },
		"silent":       func(fm *hidpp.FakeMouse, o *mouse.Owner) { fm.Silent = true },
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			fm := measured(t)
			o := mousetest.Owner(t, fm)
			set(fm, o)
			r, err := o.Read()
			if err != nil || r.Found {
				t.Fatalf("found %v, %v", r.Found, err)
			}
			if r.Battery != -1 || r.DPI.Known() || r.Rates != nil {
				t.Errorf("battery %d, DPI %+v, rates %v; want not known", r.Battery, r.DPI, r.Rates)
			}
			allClosed(t, fm)
		})
	}
}

func TestReadCarriesBatteryAndChoices(t *testing.T) {
	fm := measured(t)
	r, err := mousetest.Owner(t, fm).Read()
	if err != nil {
		t.Fatal(err)
	}
	// 4187 mV, not charging; 100 to 25600 DPI in steps of 50; 1, 2, 4
	// and 8 ms: the answers of 2026-12-01.
	if r.Battery != 100 {
		t.Errorf("battery %d, want 100", r.Battery)
	}
	if r.DPI.Min != 100 || r.DPI.Max != 25600 || r.DPI.Step != 50 || r.DPI.Values != nil {
		t.Errorf("DPI %+v", r.DPI)
	}
	if !bytes.Equal(r.Rates, []byte{1, 2, 4, 8}) {
		t.Errorf("rates %v", r.Rates)
	}
	if !r.Readable {
		t.Error("the profile is not read")
	}
	// The three come after the profile sector.
	rs := fm.Requests()
	lastSector := -1
	for i, q := range rs {
		if q.Feature == hidpp.FeatureOnboardProfiles && q.Function == fnRead && q.Params[1] == 0x01 {
			lastSector = i
		}
	}
	for i, q := range rs {
		switch q.Feature {
		case hidpp.FeatureBatteryVoltage, hidpp.FeatureAdjustableDPI, hidpp.FeatureReportRate:
			if i < lastSector {
				t.Errorf("request %d (%04x) comes before the profile sector is read", i, q.Feature)
			}
		}
	}
	allClosed(t, fm)
}

func TestReadWithoutTheFeatures(t *testing.T) {
	fm := measured(t)
	fm.Features = slices.DeleteFunc(fm.Features, func(id uint16) bool {
		return id == hidpp.FeatureBatteryVoltage || id == hidpp.FeatureAdjustableDPI || id == hidpp.FeatureReportRate
	})
	r, err := mousetest.Owner(t, fm).Read()
	if err != nil {
		t.Fatal(err)
	}
	if r.Battery != -1 || r.DPI.Known() || r.Rates != nil {
		t.Errorf("battery %d, DPI %+v, rates %v; want not known", r.Battery, r.DPI, r.Rates)
	}
	if !r.Found || !r.Readable || r.Sector != 1 {
		t.Errorf("found %v, readable %v, sector %04x", r.Found, r.Readable, r.Sector)
	}
}

func TestReadWhenTheAnswersDoNotFit(t *testing.T) {
	cases := map[string]func(fm *hidpp.FakeMouse){
		"charging": func(fm *hidpp.FakeMouse) {
			fm.Canned[hidpp.FeatureBatteryVoltage][0] = []byte{0x0f, 0x6e, 0x80}
		},
		"a voltage too high": func(fm *hidpp.FakeMouse) {
			fm.Canned[hidpp.FeatureBatteryVoltage][0] = []byte{0x13, 0x88}
		},
		"no sensor": func(fm *hidpp.FakeMouse) {
			fm.Canned[hidpp.FeatureAdjustableDPI][0] = []byte{0x00}
		},
		"a DPI list that fails": func(fm *hidpp.FakeMouse) {
			delete(fm.Canned[hidpp.FeatureAdjustableDPI], 1)
		},
		"an empty DPI list": func(fm *hidpp.FakeMouse) {
			fm.Canned[hidpp.FeatureAdjustableDPI][1] = []byte{0x00}
		},
		"no rate": func(fm *hidpp.FakeMouse) {
			fm.Canned[hidpp.FeatureReportRate][0] = []byte{0x00}
		},
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			fm := measured(t)
			set(fm)
			r, err := mousetest.Owner(t, fm).Read()
			if err != nil || !r.Readable {
				t.Fatalf("readable %v, %v", r.Readable, err)
			}
			known := 0
			if r.Battery != -1 {
				known++
			}
			if r.DPI.Known() {
				known++
			}
			if r.Rates != nil {
				known++
			}
			if known != 2 {
				t.Errorf("battery %d, DPI %+v, rates %v: want exactly one not known", r.Battery, r.DPI, r.Rates)
			}
		})
	}
}

func TestReadAnotherDevice(t *testing.T) {
	fm := measured(t)
	fm.Name = "G502"
	o := mousetest.Owner(t, fm)
	lines := logs(o)
	for range 2 {
		r, err := o.Read()
		if err != nil || r.Found {
			t.Fatalf("found %v, %v", r.Found, err)
		}
	}
	if l := lines(); len(l) != 1 || !strings.Contains(l[0], "G502") {
		t.Fatalf("log %q, want one line naming the device", l)
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Fatal("a write to another device")
	}
}

func TestReadAnotherDescription(t *testing.T) {
	fm := measured(t)
	fm.Description[1] = 0x05 // another profile format
	r, err := mousetest.Owner(t, fm).Read()
	if err != nil || r.Found {
		t.Fatalf("found %v, %v", r.Found, err)
	}
}

func TestReadUnderGHub(t *testing.T) {
	fm := measured(t)
	fm.Mode = hidpp.ModeHost
	r, err := mousetest.Owner(t, fm).Read()
	if err != nil || !r.Found || !r.GHub || r.Mode != hidpp.ModeHost {
		t.Fatalf("mode 2: %+v, %v", r, err)
	}
	if !r.Readable {
		t.Error("the profile is not shown under G HUB")
	}

	fm = measured(t)
	o := mousetest.Owner(t, fm)
	o.Running = func(names []string) (map[string]bool, error) {
		return map[string]bool{"lghub.exe": false, "lghub_agent.exe": true}, nil
	}
	if r, err := o.Read(); err != nil || !r.Found || !r.GHub {
		t.Fatalf("lghub_agent running: %+v, %v", r, err)
	}

	fm = measured(t)
	o = mousetest.Owner(t, fm)
	o.Running = func([]string) (map[string]bool, error) { return nil, errors.New("no list") }
	if r, err := o.Read(); err != nil || !r.Found || !r.GHub {
		t.Fatalf("no process list: %+v, %v", r, err)
	}
}

func TestReadFallsBackToTheFirstEnabledProfile(t *testing.T) {
	fm := measured(t)
	fm.Current = 0
	r, err := mousetest.Owner(t, fm).Read()
	if err != nil || r.Sector != 1 || !r.Readable {
		t.Fatalf("sector %04x, readable %v, %v", r.Sector, r.Readable, err)
	}
}

func TestReadWithoutAProfile(t *testing.T) {
	fm := measured(t)
	fm.Sectors[0] = withSector(fm.Sectors[0], 2, 0x00) // sector 1 disabled
	r, err := mousetest.Owner(t, fm).Read()
	if err != nil || !r.Found || r.Readable || r.Sector != 0 || r.Profile != nil {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestReadUnreadable(t *testing.T) {
	fm := measured(t)
	fm.Sectors[1][100] ^= 0x01
	r, err := mousetest.Owner(t, fm).Read()
	if err != nil {
		t.Fatal(err)
	}
	if !r.Found || r.Readable || r.Profile != nil || r.Sector != 1 || !bytes.Equal(r.Base, fm.Sectors[1]) {
		t.Fatalf("found %v, readable %v, profile %v, sector %04x", r.Found, r.Readable, r.Profile, r.Sector)
	}
}

func TestReadShowsTheDefaults(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	taken := time.Date(2026, 11, 30, 12, 0, 0, 0, time.Local)
	s := mouse.Snapshot{Directory: file(t, "sector-0000.bin"), Sectors: map[uint16][]byte{1: file(t, "sector-0001.bin")}}
	if err := mouse.SaveDefaults(o.Dir, s, mouse.Info{Taken: taken, Version: "v1", Source: mouse.SourceFile}); err != nil {
		t.Fatal(err)
	}
	r, err := o.Read()
	if err != nil || !r.Defaults || !r.Info.Taken.Equal(taken) || r.Info.Source != mouse.SourceFile {
		t.Fatalf("defaults %v, info %+v, %v", r.Defaults, r.Info, err)
	}
}

func TestCheck(t *testing.T) {
	fm := measured(t)
	if !mousetest.Owner(t, fm).Check() {
		t.Fatal("the measured mouse does not answer")
	}
	if n := len(fm.Writes()); n != 0 {
		t.Fatalf("%d writes", n)
	}
	onlyAllowed(t, fm)
	allClosed(t, fm)

	fm = measured(t)
	fm.Off = true
	if mousetest.Owner(t, fm).Check() {
		t.Fatal("a mouse that is off answers")
	}
	fm = measured(t)
	fm.Name = "G502 LIGHTSPEED Wireless Gaming Mouse"
	if mousetest.Owner(t, fm).Check() {
		t.Fatal("another mouse counts as the G703")
	}
	o := mousetest.Owner(t, fm)
	o.Open = func() (*hidpp.Device, error) { return nil, hidpp.ErrNotFound }
	if o.Check() {
		t.Fatal("a missing receiver answers")
	}
}

func TestOneThingAtATime(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	var running, overlaps atomic.Int32
	o.Open = func() (*hidpp.Device, error) {
		tr := fm.Transport()
		answer := tr.Answer
		tr.Answer = func(req []byte) [][]byte {
			if running.Add(1) > 1 {
				overlaps.Add(1)
			}
			defer running.Add(-1)
			time.Sleep(50 * time.Microsecond)
			return answer(req)
		}
		return hidpp.New(tr, hidpp.MouseIndex), nil
	}
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if _, err := o.Read(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := overlaps.Load(); n != 0 {
		t.Fatalf("%d requests overlapped", n)
	}
	if len(fm.Transports()) != 2 {
		t.Fatalf("%d connections, want 2", len(fm.Transports()))
	}
}
