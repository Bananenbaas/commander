// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

var (
	cannedBattery = []byte{0x0f, 0x6e, 0x00}
	cannedSensors = []byte{0x01}
	cannedDPI     = []byte{0x00, 0x00, 0x64, 0xe0, 0x32, 0x64, 0x00}
	cannedRates   = []byte{0x8b}
)

// fakeMouse is the measured mouse with answers for the features that were
// not read on 2026-11-30. The values are made up.
func fakeMouse() *hidpp.FakeMouse {
	m := hidpp.NewFakeMouse()
	m.Canned[hidpp.FeatureBatteryVoltage] = map[byte][]byte{0: cannedBattery}
	m.Canned[hidpp.FeatureAdjustableDPI] = map[byte][]byte{0: cannedSensors, 1: cannedDPI}
	m.Canned[hidpp.FeatureReportRate] = map[byte][]byte{0: cannedRates}
	return m
}

func req(feature uint16, function byte, params ...byte) hidpp.Request {
	r := hidpp.Request{Feature: feature, Function: function}
	copy(r.Params[:], params)
	return r
}

// measureRequests is what measure must send, in order, and nothing else.
func measureRequests() []hidpp.Request {
	rs := []hidpp.Request{
		req(0x0000, 1, 0x00, 0x00, 0xaa),
		req(0x0000, 0, 0x00, 0x01),
		req(hidpp.FeatureSet, 0),
	}
	for i := byte(1); i <= 28; i++ {
		rs = append(rs, req(hidpp.FeatureSet, 1, i))
	}
	return append(rs,
		req(0x0000, 0, 0x00, 0x05),
		req(0x0000, 0, 0x81, 0x00),
		req(0x0000, 0, 0x10, 0x01),
		req(0x0000, 0, 0x22, 0x01),
		req(0x0000, 0, 0x80, 0x60),
		req(hidpp.FeatureName, 0),
		req(hidpp.FeatureName, 1, 0),
		req(hidpp.FeatureName, 1, 16),
		req(hidpp.FeatureName, 1, 32),
		req(hidpp.FeatureOnboardProfiles, 0),
		req(hidpp.FeatureOnboardProfiles, 2),
		req(hidpp.FeatureOnboardProfiles, 4),
		req(hidpp.FeatureBatteryVoltage, 0),
		req(hidpp.FeatureAdjustableDPI, 0),
		req(hidpp.FeatureAdjustableDPI, 1, 0x00),
		req(hidpp.FeatureReportRate, 0),
	)
}

func names() ([]string, error) {
	return []string{"explorer.exe", "lghub_updater.exe", "Logi_LampArray_Service.exe"}, nil
}

// run runs the tool on m and returns the exit code and what it printed.
func run(t *testing.T, m *hidpp.FakeMouse, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	open := func() (*hidpp.Device, error) { return m.Device(), nil }
	code := realMain(args, &out, &errOut, open, names)
	return code, out.String(), errOut.String()
}

func TestMeasureOnlyReads(t *testing.T) {
	m := fakeMouse()
	code, _, errOut := run(t, m, "measure")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if w := m.Writes(); len(w) != 0 {
		t.Fatalf("measure sent %d writes", len(w))
	}
	got, want := m.Requests(), measureRequests()
	if len(got) != len(want) {
		t.Fatalf("%d requests, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("request %d = %04x/%d % x, want %04x/%d % x", i,
				got[i].Feature, got[i].Function, got[i].Params, want[i].Feature, want[i].Function, want[i].Params)
		}
	}
	for _, tr := range m.Transports() {
		if !tr.Closed() {
			t.Fatal("the mouse was left open")
		}
	}
}

func TestMeasurePrintsEveryAnswer(t *testing.T) {
	m := fakeMouse()
	_, out, _ := run(t, m, "measure")
	lines := strings.Split(out, "\n")
	var requests int
	for _, l := range lines {
		if strings.HasPrefix(l, "feature ") {
			requests++
			if !strings.Contains(l, " ms") {
				t.Errorf("line without a time: %q", l)
			}
		}
	}
	if requests != len(measureRequests()) {
		t.Fatalf("%d request lines, want %d:\n%s", requests, len(measureRequests()), out)
	}
	for _, want := range []struct {
		feature string
		answer  []byte
	}{
		{"1001", cannedBattery},
		{"2201", cannedDPI},
		{"8060", cannedRates},
		{"8100", []byte{0x01, 0x04, 0x01, 0x05, 0x01, 0x06, 0x10, 0x00, 0xff, 0x0a, 0x04}},
	} {
		hex := fmt.Sprintf("% x", append(want.answer, make([]byte, 16-len(want.answer))...))
		if !containsLine(lines, "feature "+want.feature, hex) {
			t.Errorf("no line for %s with % x:\n%s", want.feature, want.answer, out)
		}
	}
	for _, s := range []string{"HID++ 4.2", "G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO", "lghub_updater.exe", "Logi_LampArray_Service.exe", "date "} {
		if !strings.Contains(out, s) {
			t.Errorf("output lacks %q", s)
		}
	}
	if strings.Contains(out, "explorer.exe") {
		t.Error("a process that is not Logitech's was printed")
	}
}

func containsLine(lines []string, prefix, part string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, prefix) && strings.Contains(l, part) {
			return true
		}
	}
	return false
}

func TestMeasureGoesOnAfterAnError(t *testing.T) {
	m := fakeMouse()
	battery := -1
	for i, r := range measureRequests() {
		if r.Feature == hidpp.FeatureBatteryVoltage {
			battery = i
		}
	}
	m.Fail = map[int]byte{battery: 5}
	code, out, _ := run(t, m, "measure")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	lines := strings.Split(out, "\n")
	if !containsLine(lines, "feature 1001", "error code 5") {
		t.Fatalf("no error line for the battery:\n%s", out)
	}
	if !containsLine(lines, "feature 2201", fmt.Sprintf("% x", append(cannedDPI, make([]byte, 16-len(cannedDPI))...))) ||
		!containsLine(lines, "feature 8060", "8b") {
		t.Fatalf("the DPI and rate lines are missing:\n%s", out)
	}
	if got := len(m.Requests()); got != len(measureRequests()) {
		t.Fatalf("%d requests, want %d", got, len(measureRequests()))
	}
}

func TestMeasureWithTheMouseOff(t *testing.T) {
	m := fakeMouse()
	m.Off = true
	code, out, _ := run(t, m, "measure")
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	lines := strings.Split(out, "\n")
	if !containsLine(lines, "feature 0000", "HID++ 1.0 error code 9") || !containsLine(lines, "feature 0000", " ms") {
		t.Fatalf("the ping line lacks the error or the time:\n%s", out)
	}
	if len(m.Requests()) != 1 {
		t.Fatalf("%d requests after a failed ping, want 1", len(m.Requests()))
	}
	if !strings.Contains(out, "date ") {
		t.Fatal("no date")
	}
}

func TestMeasureWritesTheOutFile(t *testing.T) {
	m := fakeMouse()
	path := filepath.Join(t.TempDir(), "g703-measure.txt")
	code, out, errOut := run(t, m, "measure", "--out", path)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != out {
		t.Fatal("the file differs from what was printed")
	}
}

func TestMeasureRefusesAnExistingOutFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "g703-measure.txt")
	if err := os.WriteFile(path, []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	opened := false
	open := func() (*hidpp.Device, error) { opened = true; return nil, errors.New("not here") }
	code := realMain([]string{"measure", "--out", path}, &out, &errOut, open, names)
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if opened {
		t.Fatal("the mouse was opened")
	}
	if b, _ := os.ReadFile(path); string(b) != "kept" {
		t.Fatal("the file was changed")
	}
	if errOut.Len() == 0 {
		t.Fatal("no reason given")
	}
}

func TestMeasureWithoutTheReceiver(t *testing.T) {
	var out, errOut bytes.Buffer
	open := func() (*hidpp.Device, error) { return nil, hidpp.ErrNotFound }
	if code := realMain([]string{"measure"}, &out, &errOut, open, names); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "receiver not found") {
		t.Fatalf("stderr %q", errOut.String())
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"measure", "extra"}} {
		var out, errOut bytes.Buffer
		open := func() (*hidpp.Device, error) { t.Fatal("opened"); return nil, nil }
		if code := realMain(args, &out, &errOut, open, names); code != 2 {
			t.Fatalf("%v: exit %d, want 2", args, code)
		}
		usage := errOut.String()
		for _, s := range []string{"measure", "import-defaults", "only reads"} {
			if !strings.Contains(usage, s) {
				t.Fatalf("%v: usage lacks %q:\n%s", args, s, usage)
			}
		}
	}
}

const testdata = "../../internal/g703/testdata"

// todaysMouse is the measured mouse holding Scroll Lock on Back, as the
// owner's mouse does since 2026-11-30.
func todaysMouse(t *testing.T) *hidpp.FakeMouse {
	t.Helper()
	m := mousetest.Measured(t, testdata)
	p, err := g703.Parse(m.Sectors[1])
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetButton(g703.ButtonBack, g703.Binding{Kind: g703.KindKey, Usage: 0x47}); err != nil {
		t.Fatal(err)
	}
	m.Sectors[1] = p.Bytes()
	return m
}

func TestImportDefaultsCommand(t *testing.T) {
	m := todaysMouse(t)
	config := t.TempDir()
	backup := filepath.Join(testdata, "sector-0001.bin")
	code, out, errOut := run(t, m, "import-defaults", config, backup, "--taken", "2026-11-30")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if want := "Default settings saved from " + backup + " for sector 0001.\n"; out != want {
		t.Fatalf("printed %q, want %q", out, want)
	}
	s, info, err := mouse.LoadDefaults(config)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile(backup)
	if !bytes.Equal(s.Sectors[1], want) || info.Source != mouse.SourceFile {
		t.Fatalf("defaults %+v", info)
	}
	if y, mo, d := info.Taken.Date(); y != 2026 || mo != 11 || d != 30 {
		t.Errorf("taken %v", info.Taken)
	}
	if len(m.Writes()) != 0 {
		t.Fatal("the import wrote to the mouse")
	}
	for _, tr := range m.Transports() {
		if !tr.Closed() {
			t.Fatal("the mouse was left open")
		}
	}
}

func TestImportDefaultsWithASector(t *testing.T) {
	m := todaysMouse(t)
	config := t.TempDir()
	code, out, errOut := run(t, m, "import-defaults", config, filepath.Join(testdata, "sector-0001.bin"), "--sector", "1")
	if code != 0 || !strings.HasSuffix(out, " for sector 0001.\n") {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	if _, info, err := mouse.LoadDefaults(config); err != nil || time.Since(info.Taken) > time.Hour {
		t.Fatalf("taken %v, %v; want today", info.Taken, err)
	}
}

func TestImportDefaultsNeedsItsArguments(t *testing.T) {
	config := t.TempDir()
	for _, args := range [][]string{
		{"import-defaults"},
		{"import-defaults", config},
		{"import-defaults", config, "a", "b"},
		{"import-defaults", config, "a", "--taken", "30-11-2026"},
		{"import-defaults", config, "a", "--sector", "x"},
		{"import-defaults", config, "a", "--sector", "70000"},
	} {
		var out, errOut bytes.Buffer
		open := func() (*hidpp.Device, error) { t.Fatal("opened"); return nil, nil }
		if code := realMain(args, &out, &errOut, open, names); code != 2 {
			t.Fatalf("%v: exit %d, want 2", args, code)
		}
		if !strings.Contains(errOut.String(), "import-defaults <config-folder>") {
			t.Fatalf("%v: no usage: %q", args, errOut.String())
		}
	}
}

func TestImportDefaultsRefusal(t *testing.T) {
	m := todaysMouse(t)
	config := t.TempDir()
	backup := filepath.Join(testdata, "sector-0001.bin")
	if code, _, errOut := run(t, m, "import-defaults", config, backup); code != 0 {
		t.Fatalf("first import: exit %d: %s", code, errOut)
	}
	code, out, errOut := run(t, m, "import-defaults", config, backup)
	if code != 1 || out != "" || !strings.Contains(errOut, "defaults") {
		t.Fatalf("second import: exit %d, out %q, err %q", code, out, errOut)
	}

	var o, e bytes.Buffer
	open := func() (*hidpp.Device, error) { t.Fatal("opened"); return nil, nil }
	missing := filepath.Join(t.TempDir(), "missing")
	if code := realMain([]string{"import-defaults", missing, backup}, &o, &e, open, names); code != 1 || e.Len() == 0 {
		t.Fatalf("a missing folder: exit %d, %q", code, e.String())
	}
	o.Reset()
	e.Reset()
	if code := realMain([]string{"import-defaults", config, filepath.Join(config, "nope.bin")}, &o, &e, open, names); code != 1 || e.Len() == 0 {
		t.Fatalf("a missing file: exit %d, %q", code, e.String())
	}
}
