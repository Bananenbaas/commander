// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

const mouseTestdata = "../g703/testdata"

// hashScrollOnBack is the SHA-256 of sector 1 after the write made on
// 2026-11-30: Scroll Lock on Back.
const hashScrollOnBack = "6b868c14f3a9aaed93e07c1b533e53723995cdb437327b2a7d34678656df86e9"

// mouseService is a Service with the measured fake mouse as its G703. The
// mouse owner keeps its files in the configuration folder, as Commander's
// does.
func mouseService(t *testing.T) (*Service, *hidpp.FakeMouse, *mouse.Owner) {
	t.Helper()
	fm := mousetest.Measured(t, mouseTestdata)
	o := mousetest.Owner(t, fm)
	d := (&fake{}).deps(writeFolder(t))
	o.Dir = d.Dir
	d.Mouse = o
	return newService(t, d), fm, o
}

func testdataFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(mouseTestdata, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// sectorWith returns sector with the bytes at off set and the check value
// made right.
func sectorWith(sector []byte, off int, b ...byte) []byte {
	s := bytes.Clone(sector)
	copy(s[off:], b)
	crc := g703.CRC(s[:253])
	s[253], s[254] = byte(crc>>8), byte(crc)
	return s
}

// asJSON turns v into what JSON gives back for it, to compare answers.
func asJSON(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func mustJSON(t *testing.T, text string) any {
	t.Helper()
	var out any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return out
}

// profileOf is the profile of a mouse answer.
func profileOf(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	p, ok := m["profile"].(map[string]any)
	if !ok {
		t.Fatalf("no profile in %v", m)
	}
	return p
}

// saveMouseArgs are the arguments of saveMouse for profile p.
func saveMouseArgs(t *testing.T, p map[string]any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"device": "g703", "profile": p})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func setButton(p map[string]any, i int, b map[string]any) {
	p["buttons"].([]any)[i] = b
}

func TestMouseCall(t *testing.T) {
	s, _, _ := mouseService(t)
	got := call(t, s, "mouse", `{"device":"g703"}`)
	want := mustJSON(t, `{
		"device": "g703",
		"found": true,
		"name": "G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO",
		"inCharge": "mouse",
		"readable": true,
		"profile": {
			"sector": 1,
			"base": "`+hex.EncodeToString(testdataFile(t, "sector-0001.bin"))+`",
			"reportRate": 1000,
			"dpi": [400, 800, 1600, 3200],
			"defaultStep": 1,
			"buttons": [
				{"kind": "mouse", "button": "left", "fixed": true},
				{"kind": "mouse", "button": "right", "fixed": true},
				{"kind": "mouse", "button": "middle"},
				{"kind": "mouse", "button": "back"},
				{"kind": "mouse", "button": "forward"},
				{"kind": "dpi", "dpi": "cycle"}
			],
			"lighting": [
				{"effect": "cycle", "color": "#FFFFFF", "periodMs": 8000, "brightness": 100},
				{"effect": "cycle", "color": "#FFFFFF", "periodMs": 8000, "brightness": 100}
			],
			"still": {
				"kind": "dimmed",
				"brightness": 50,
				"zones": [
					{"effect": "cycle", "color": "#FFFFFF", "periodMs": 8000, "brightness": 50},
					{"effect": "cycle", "color": "#FFFFFF", "periodMs": 8000, "brightness": 50}
				]
			},
			"idle": {"dimAfter": 60, "offAfter": 240}
		},
		"defaults": {"exists": false, "taken": ""},
		"battery": 100,
		"batteryText": "100%",
		"dpiChoices": {"min": 100, "max": 25600, "step": 50},
		"rates": [1000, 500, 250, 125]
	}`)
	if !reflect.DeepEqual(asJSON(t, got), want) {
		g, _ := json.MarshalIndent(got, "", "  ")
		t.Errorf("mouse answered\n%s", g)
	}
}

func TestMouseCallCarriesBatteryAndChoices(t *testing.T) {
	s, fm, _ := mouseService(t)
	m := call(t, s, "mouse", `{"device":"g703"}`)
	if m["battery"] != float64(100) {
		t.Errorf("battery %v, want 100", m["battery"])
	}
	if !reflect.DeepEqual(m["dpiChoices"], mustJSON(t, `{"min":100,"max":25600,"step":50}`)) {
		t.Errorf("dpiChoices %v", m["dpiChoices"])
	}
	if !reflect.DeepEqual(m["rates"], mustJSON(t, `[1000,500,250,125]`)) {
		t.Errorf("rates %v", m["rates"])
	}

	// A list of values comes as such.
	fm.Canned[hidpp.FeatureAdjustableDPI][1] = append([]byte{0x00, 0x01, 0x90, 0x03, 0x20, 0x06, 0x40}, make([]byte, 9)...)
	m = call(t, s, "mouse", `{"device":"g703"}`)
	if !reflect.DeepEqual(m["dpiChoices"], mustJSON(t, `{"values":[400,800,1600]}`)) {
		t.Errorf("dpiChoices of a list %v", m["dpiChoices"])
	}

	// Without the three features: null, and the profile is still there.
	fm.Features = slices.DeleteFunc(fm.Features, func(f uint16) bool {
		return f == hidpp.FeatureBatteryVoltage || f == hidpp.FeatureAdjustableDPI || f == hidpp.FeatureReportRate
	})
	m = call(t, s, "mouse", `{"device":"g703"}`)
	for _, k := range []string{"battery", "dpiChoices", "rates"} {
		if v, ok := m[k]; !ok || v != nil {
			t.Errorf("%s: %v, want null", k, v)
		}
	}
	profileOf(t, m)
}

// TestMouseBatteryText: the page's line gets the level in battery.LevelText's
// words. A read of the mouse gives no level while it charges; the level the
// batteries' reader knows is used then, with "charging". A level the reader
// knows without charging, or none, adds nothing to a read without a level.
func TestMouseBatteryText(t *testing.T) {
	s, fm, _ := mouseService(t)
	level := battery.Level{Percent: 95, Charging: true}
	s.d.BatteryLevel = func(id string) battery.Level {
		if id != mouse.ID {
			t.Errorf("BatteryLevel(%q), want %q", id, mouse.ID)
		}
		return level
	}
	// A read that gives a level: its words, whatever the reader knows.
	if m := call(t, s, "mouse", `{"device":"g703"}`); m["batteryText"] != "100%" || m["battery"] != float64(100) {
		t.Errorf("battery %v, batteryText %v, want 100 and 100%%", m["battery"], m["batteryText"])
	}
	// Charging: the read gives no level, the reader's is shown.
	fm.Canned[hidpp.FeatureBatteryVoltage][0] = []byte{0x0f, 0x6e, 0x80}
	if m := call(t, s, "mouse", `{"device":"g703"}`); m["batteryText"] != "95%, charging" || m["battery"] != nil {
		t.Errorf("charging: battery %v, batteryText %v, want null and 95%%, charging", m["battery"], m["batteryText"])
	}
	for _, l := range []battery.Level{{Percent: 95}, battery.Unknown, {Percent: -1, Charging: true}} {
		level = l
		if m := call(t, s, "mouse", `{"device":"g703"}`); m["batteryText"] != "" {
			t.Errorf("reader %+v: batteryText %q, want none", l, m["batteryText"])
		}
	}
	// Not found: nothing, also while the reader knows a level.
	level = battery.Level{Percent: 95, Charging: true}
	fm.Off = true
	if m := call(t, s, "mouse", `{"device":"g703"}`); m["batteryText"] != "" {
		t.Errorf("not found: batteryText %q, want none", m["batteryText"])
	}
}

func TestMouseCallNotFound(t *testing.T) {
	s, fm, _ := mouseService(t)
	fm.Off = true
	m := call(t, s, "mouse", "")
	if m["found"] != false || m["profile"] != nil || m["inCharge"] != "" || m["readable"] != false {
		t.Errorf("mouse answered %v", m)
	}
	for _, k := range []string{"battery", "dpiChoices", "rates"} {
		if m[k] != nil {
			t.Errorf("%s: %v, want null", k, m[k])
		}
	}
}

func TestMouseCallUnderGHub(t *testing.T) {
	s, fm, _ := mouseService(t)
	fm.Mode = 2
	m := call(t, s, "mouse", `{"device":"g703"}`)
	if m["inCharge"] != "ghub" || m["found"] != true {
		t.Errorf("mouse answered %v", m)
	}
	profileOf(t, m)
}

func TestMouseCallUnreadable(t *testing.T) {
	s, fm, _ := mouseService(t)
	fm.Sectors[1] = bytes.Clone(fm.Sectors[1])
	fm.Sectors[1][40] ^= 0xff // the check value no longer matches
	m := call(t, s, "mouse", `{"device":"g703"}`)
	if m["found"] != true || m["readable"] != false || m["profile"] != nil {
		t.Errorf("mouse answered %v", m)
	}
}

func TestMouseCallShowsWhatItDoesNotKnow(t *testing.T) {
	s, fm, _ := mouseService(t)
	fm.Sectors[1] = sectorWith(fm.Sectors[1], 32+4*4, 0x00, 0x01, 0x00, 0x10)
	p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	if b := p["buttons"].([]any)[4]; !reflect.DeepEqual(b, mustJSON(t, `{"kind":"other"}`)) {
		t.Errorf("button 4: %v, want kind other", b)
	}
}

func TestSaveMouseCall(t *testing.T) {
	s, fm, _ := mouseService(t)
	p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	setButton(p, 3, map[string]any{"kind": "key", "key": "ScrollLock"})
	m := call(t, s, "saveMouse", saveMouseArgs(t, p))
	if m["ok"] != true || m["written"] != true || m["defaultsSaved"] != true {
		t.Fatalf("saveMouse answered %v", m)
	}
	after := profileOf(t, m["mouse"].(map[string]any))
	if b := after["buttons"].([]any)[3].(map[string]any); b["kind"] != "key" || b["key"] != "ScrollLock" {
		t.Errorf("button 3 after the save: %v", b)
	}
	sum := sha256.Sum256(fm.Sectors[1])
	if got := hex.EncodeToString(sum[:]); got != hashScrollOnBack {
		t.Errorf("sector 1 is %s, want %s", got, hashScrollOnBack)
	}
	if d := m["mouse"].(map[string]any)["defaults"].(map[string]any); d["exists"] != true || d["taken"] == "" {
		t.Errorf("defaults after the save: %v", d)
	}
}

func TestSaveMouseKeyWithModifiers(t *testing.T) {
	s, fm, _ := mouseService(t)
	p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	setButton(p, 4, map[string]any{"kind": "key", "key": "A", "ctrl": true, "alt": true})
	if m := call(t, s, "saveMouse", saveMouseArgs(t, p)); m["ok"] != true {
		t.Fatalf("saveMouse answered %v", m)
	}
	if got := fm.Sectors[1][32+4*4 : 32+4*5]; !bytes.Equal(got, []byte{0x80, 0x02, 0x05, 0x04}) {
		t.Errorf("button 4 holds % x, want 80 02 05 04", got)
	}
}

func TestSaveMouseDPIAndRate(t *testing.T) {
	s, fm, _ := mouseService(t)
	p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	p["dpi"] = []any{450, 800, 1600, 3200, 6400}
	p["defaultStep"] = 4
	p["reportRate"] = 500
	m := call(t, s, "saveMouse", saveMouseArgs(t, p))
	if m["ok"] != true || m["written"] != true {
		t.Fatalf("saveMouse answered %v", m)
	}
	sec := fm.Sectors[1]
	if sec[0] != 2 || sec[1] != 4 || !bytes.Equal(sec[3:13], []byte{0xc2, 0x01, 0x20, 0x03, 0x40, 0x06, 0x80, 0x0c, 0x00, 0x19}) {
		t.Errorf("sector 1 starts % x", sec[:13])
	}
	after := profileOf(t, m["mouse"].(map[string]any))
	if after["reportRate"] != float64(500) || after["defaultStep"] != float64(4) ||
		!reflect.DeepEqual(after["dpi"], mustJSON(t, `[450,800,1600,3200,6400]`)) {
		t.Errorf("profile after the save: %v", after)
	}

	// A step removed, down to one.
	p = after
	p["dpi"] = []any{800}
	p["defaultStep"] = 0
	if m := call(t, s, "saveMouse", saveMouseArgs(t, p)); m["ok"] != true {
		t.Fatalf("saveMouse answered %v", m)
	}
	if !bytes.Equal(fm.Sectors[1][1:13], []byte{0x00, 0x00, 0x20, 0x03, 0, 0, 0, 0, 0, 0, 0, 0}) {
		t.Errorf("sector 1 after removing the steps: % x", fm.Sectors[1][:13])
	}
}

func TestSaveMouseRefusals(t *testing.T) {
	for _, c := range []struct {
		name string
		want string
		edit func(fm *hidpp.FakeMouse, p map[string]any)
	}{
		{"G HUB in charge", "ghub", func(fm *hidpp.FakeMouse, p map[string]any) { fm.Mode = 2 }},
		{"switched off", "notFound", func(fm *hidpp.FakeMouse, p map[string]any) { fm.Off = true }},
		{"changed meanwhile", "changed", func(fm *hidpp.FakeMouse, p map[string]any) {
			fm.Sectors[1] = sectorWith(fm.Sectors[1], 32+4*3, 0x80, 0x01, 0x00, 0x10)
		}},
		{"Left click changed", "fixed", func(fm *hidpp.FakeMouse, p map[string]any) {
			setButton(p, 0, map[string]any{"kind": "mouse", "button": "back"})
		}},
		{"a media key", "value", func(fm *hidpp.FakeMouse, p map[string]any) {
			setButton(p, 3, map[string]any{"kind": "key", "key": "VolumeUp"})
		}},
		{"a modifier key", "value", func(fm *hidpp.FakeMouse, p map[string]any) {
			setButton(p, 3, map[string]any{"kind": "key", "key": "LCtrl"})
		}},
		{"an unknown key", "value", func(fm *hidpp.FakeMouse, p map[string]any) {
			setButton(p, 3, map[string]any{"kind": "key", "key": "Bogus"})
		}},
		{"a DPI value not offered", "value", func(fm *hidpp.FakeMouse, p map[string]any) {
			p["dpi"] = []any{425, 800, 1600, 3200}
		}},
		{"a report rate not offered", "value", func(fm *hidpp.FakeMouse, p map[string]any) {
			p["reportRate"] = 333 // 3 ms
		}},
		{"other over a mouse button", "value", func(fm *hidpp.FakeMouse, p map[string]any) {
			setButton(p, 2, map[string]any{"kind": "other"})
		}},
		{"an unknown kind", "value", func(fm *hidpp.FakeMouse, p map[string]any) {
			setButton(p, 2, map[string]any{"kind": "macro"})
		}},
		{"an unknown DPI function", "value", func(fm *hidpp.FakeMouse, p map[string]any) {
			setButton(p, 5, map[string]any{"kind": "dpi", "dpi": "shift"})
		}},
		{"six DPI steps", "value", func(fm *hidpp.FakeMouse, p map[string]any) {
			p["dpi"] = []any{400, 800, 1600, 3200, 6400, 12800}
		}},
		{"five buttons", "value", func(fm *hidpp.FakeMouse, p map[string]any) {
			p["buttons"] = p["buttons"].([]any)[:5]
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, fm, _ := mouseService(t)
			p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
			c.edit(fm, p)
			m := call(t, s, "saveMouse", saveMouseArgs(t, p))
			if m["ok"] != false || m["refused"] != c.want {
				t.Errorf("saveMouse answered %v, want refused %q", m, c.want)
			}
			if e, _ := m["error"].(string); e == "" {
				t.Errorf("no error text in %v", m)
			}
			if _, ok := m["mouse"]; !ok {
				t.Errorf("no mouse in %v", m)
			}
			if w := fm.Writes(); len(w) != 0 {
				t.Errorf("%d write requests", len(w))
			}
		})
	}
}

func TestSaveMouseBadArguments(t *testing.T) {
	s, _, _ := mouseService(t)
	for _, args := range []string{`x`, `{}`, `{"device":"kb7","profile":{}}`, `{"profile":{"base":"zz"}}`} {
		_, err := s.Handle(context.Background(), "saveMouse", json.RawMessage(args))
		if err == nil || !strings.HasPrefix(err.Error(), "saveMouse: ") {
			t.Errorf("%s: %v, want an error of saveMouse", args, err)
		}
	}
}

func TestRestoreMouseDefaultsCall(t *testing.T) {
	s, fm, _ := mouseService(t)
	m := call(t, s, "restoreMouseDefaults", `{"device":"g703"}`)
	if m["ok"] != false || m["refused"] != "noDefaults" {
		t.Errorf("without defaults: %v", m)
	}

	p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	setButton(p, 3, map[string]any{"kind": "key", "key": "ScrollLock"})
	if m := call(t, s, "saveMouse", saveMouseArgs(t, p)); m["ok"] != true {
		t.Fatalf("saveMouse answered %v", m)
	}
	m = call(t, s, "restoreMouseDefaults", `{"device":"g703"}`)
	if m["ok"] != true || !reflect.DeepEqual(m["written"], []any{float64(1)}) || m["directoryDiffers"] != false {
		t.Fatalf("restoreMouseDefaults answered %v", m)
	}
	if !bytes.Equal(fm.Sectors[1], testdataFile(t, "sector-0001.bin")) {
		t.Errorf("the mouse does not hold its defaults again")
	}
	after := profileOf(t, m["mouse"].(map[string]any))
	if b := after["buttons"].([]any)[3]; !reflect.DeepEqual(b, mustJSON(t, `{"kind":"mouse","button":"back"}`)) {
		t.Errorf("button 3 after the restore: %v", b)
	}

	// Nothing differs: nothing is written, and the answer says so.
	m = call(t, s, "restoreMouseDefaults", "")
	if m["ok"] != true || !reflect.DeepEqual(m["written"], []any{}) {
		t.Errorf("a second restore answered %v", m)
	}
}

func TestMouseCallsWithoutAMouse(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	for _, c := range []struct{ name, args string }{
		{"mouse", `{"device":"g703"}`},
		{"saveMouse", `{"device":"g703","profile":{}}`},
		{"restoreMouseDefaults", `{"device":"g703"}`},
	} {
		m := call(t, s, c.name, c.args)
		if len(m) != 2 || m["ok"] != false || m["error"] != "Not available." {
			t.Errorf("%s answered %v", c.name, m)
		}
	}
}

func TestMouseCallsRefuseAnotherDevice(t *testing.T) {
	s, _, _ := mouseService(t)
	for _, name := range []string{"mouse", "saveMouse", "restoreMouseDefaults"} {
		_, err := s.Handle(context.Background(), name, json.RawMessage(`{"device":"kb7"}`))
		if err == nil || !strings.HasPrefix(err.Error(), name+": ") {
			t.Errorf("%s for the KB7: %v, want an error naming the call", name, err)
		}
	}
	for _, args := range []string{"", `{}`, `{"device":"g703"}`} {
		if m := call(t, s, "mouse", args); m["found"] != true {
			t.Errorf("mouse %s answered %v", args, m)
		}
		if m := call(t, s, "restoreMouseDefaults", args); m["refused"] != "noDefaults" {
			t.Errorf("restoreMouseDefaults %s answered %v", args, m)
		}
	}
	p := profileOf(t, call(t, s, "mouse", ""))
	b, _ := json.Marshal(map[string]any{"profile": p})
	if m := call(t, s, "saveMouse", string(b)); m["ok"] != true || m["written"] != false {
		t.Errorf("saveMouse without a device answered %v", m)
	}
}

func TestMouseCallsLogNoKey(t *testing.T) {
	s, _, o := mouseService(t)
	var mu sync.Mutex
	var lines []string
	logf := func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(format, args...))
	}
	s.d.Logf, o.Logf = logf, logf
	p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	setButton(p, 3, map[string]any{"kind": "key", "key": "ScrollLock"})
	if m := call(t, s, "saveMouse", saveMouseArgs(t, p)); m["ok"] != true {
		t.Fatalf("saveMouse answered %v", m)
	}
	setButton(p, 3, map[string]any{"kind": "key", "key": "VolumeUp"})
	call(t, s, "saveMouse", saveMouseArgs(t, p))
	mu.Lock()
	defer mu.Unlock()
	if len(lines) == 0 {
		t.Fatal("nothing was logged")
	}
	for _, l := range lines {
		for _, bad := range []string{"ScrollLock", "Scroll", "VolumeUp"} {
			if strings.Contains(l, bad) {
				t.Errorf("log line %q holds %s", l, bad)
			}
		}
	}
}
