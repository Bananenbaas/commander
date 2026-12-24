// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"os"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

var (
	newer      = device.Refusal{Kind: device.Firmware}
	newerKB7   = supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: run.WaitFirmware, Refusal: device.Refusal{Kind: device.Firmware, Version: "1.42"}}}
	hiddenKB7  = supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: run.WaitIncomplete, Refusal: device.Refusal{Kind: device.Incomplete}}}
	lookingKB7 = supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}}
)

func theFirmwareOf(name string) []string {
	return []string{"The " + name + " is connected, but Commander doesn't support its firmware yet.", "Check for a Commander update.", "If there's no update, select Help to report the problem."}
}

func entryOf(t *testing.T, st stateInfo, id string) deviceInfo {
	t.Helper()
	i := slices.IndexFunc(st.Devices, func(d deviceInfo) bool { return d.ID == id })
	if i < 0 {
		t.Fatalf("no %s in %+v", id, st.Devices)
	}
	return st.Devices[i]
}

func TestARefusedKB7InTheState(t *testing.T) {
	s := newService(t, (&fake{}).deps(t.TempDir()))
	if got := s.state(lookingKB7); len(got.Devices) != 0 {
		t.Fatalf("a KB7 that was never there: %+v", got.Devices)
	}
	for _, tt := range []struct {
		st     supervisor.State
		status string
		want   deviceInfo
	}{
		{newerKB7, "KB7 not in use by Commander", deviceInfo{ID: "kb7", Name: "KB7", Known: true, Refused: []string{
			"The KB7 is connected, but Commander doesn't support its firmware (version 1.42) yet.",
			"Check for a Commander update.",
			"If there's no update, select Help to report the problem.",
		}}},
		{hiddenKB7, "KB7 not responding", deviceInfo{ID: "kb7", Name: "KB7", Known: true, Unanswered: true, Refused: []string{
			"The KB7 isn't responding.",
			"Unplug the KB7 and plug it back in.",
		}}},
		{lookingKB7, "KB7 not connected", deviceInfo{ID: "kb7", Name: "KB7", Known: true}},
	} {
		got := s.state(tt.st)
		if got.Status != tt.status || got.Failed || got.Keyboard.Connected || got.Keyboard.Waiting != tt.st.Run.Waiting {
			t.Errorf("status %q, failed %v, keyboard %+v; want %q", got.Status, got.Failed, got.Keyboard, tt.status)
		}
		if e := entryOf(t, got, "kb7"); !reflect.DeepEqual(e, tt.want) {
			t.Errorf("entry\n got %+v\nwant %+v", e, tt.want)
		}
	}
}

func TestARefusedDisplayPadInTheState(t *testing.T) {
	d := (&fake{}).deps(t.TempDir())
	d.PadReload = func() {}
	s := newService(t, d)
	if e := entryOf(t, s.state(running), "displaypad"); e.Known || e.Refused != nil {
		t.Fatalf("a DisplayPad that was never there: %+v", e)
	}
	s.SetPad(displaypad.Status{Refusal: newer})
	want := deviceInfo{ID: "displaypad", Name: "DisplayPad", Known: true, Status: "not in use", Tone: "warm", Refused: theFirmwareOf("DisplayPad")}
	if e := entryOf(t, s.state(running), "displaypad"); !reflect.DeepEqual(e, want) {
		t.Errorf("entry\n got %+v\nwant %+v", e, want)
	}
	s.SetPad(displaypad.Status{})
	if e := entryOf(t, s.state(running), "displaypad"); !e.Known || e.Refused != nil || e.Status != "not connected" {
		t.Errorf("unplugged: %+v", e)
	}
}

func TestARefusedMotherboardInTheState(t *testing.T) {
	s := newService(t, (&fake{}).deps(t.TempDir()))
	m, _ := gigabyte.ModelOf("X570 AORUS MASTER")
	s.SetBoard(gigabyte.Status{Refusal: newer})
	s.mu.Lock()
	e := s.boardEntry(m)
	s.mu.Unlock()
	want := deviceInfo{ID: "motherboard", Name: m.Product, Known: true, Status: "not in use", Tone: "warm", Refused: theFirmwareOf(m.Product)}
	if !reflect.DeepEqual(e, want) {
		t.Errorf("entry\n got %+v\nwant %+v", e, want)
	}
}

func TestARefusedG703IsToldWithoutBeingAsked(t *testing.T) {
	every := mouseAgainEvery
	mouseAgainEvery = 5 * time.Millisecond
	s, fm, o := mouseService(t)
	t.Cleanup(func() { s.Close(); <-s.stopped; mouseAgainEvery = every })
	profile := call(t, s, "mouse", "")["profile"].(map[string]any)
	var gone atomic.Bool
	o.Open = func() (*hidpp.Device, error) {
		if gone.Load() {
			return nil, hidpp.ErrNotFound
		}
		return fm.Device(), nil
	}
	if err := os.RemoveAll(o.Dir + "/devices/g703"); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	now, step := time.Unix(1000, 0), time.Duration(0)
	o.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); now = now.Add(step); return now }
	fm.Description[1] = 5
	save := saveMouseArgs(t, profile)
	if out := call(t, s, "saveMouse", save); out["refused"] != "notFound" {
		t.Errorf("a save in the first ten seconds: %v", out)
	}
	mu.Lock()
	step = 2 * time.Second
	mu.Unlock()
	waitState(t, s, `"refused":["The G703 is connected, but Commander doesn't support its firmware yet."`)
	for _, c := range [][3]string{
		{"saveMouse", save, "Could not save. Commander doesn't support the G703's firmware yet."},
		{"restoreMouseDefaults", `{"device":"g703"}`, "Could not restore the default settings. Commander doesn't support the G703's firmware yet."},
	} {
		if out := call(t, s, c[0], c[1]); out["refused"] != "firmware" || out["error"] != c[2] {
			t.Errorf("%s: %v", c[0], out)
		}
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Errorf("%d writes", len(w))
	}
	gone.Store(true)
	s.DevicesChanged()
	waitState(t, s, `{"id":"g703","name":"G703","known":true,"connected":false}`)
}

func mouseSeenElsewhere(t *testing.T) (*Service, *hidpp.FakeMouse, *mouse.Owner) {
	every := mouseAgainEvery
	mouseAgainEvery = 5 * time.Millisecond
	s, fm, o := mouseService(t)
	t.Cleanup(func() { s.Close(); <-s.stopped; mouseAgainEvery = every })
	o.OnVerdict = func(v mouse.Verdict) { s.SetModuleState(mouse.ID, v) }
	var mu sync.Mutex
	now := time.Unix(1000, 0)
	o.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); now = now.Add(2 * time.Second); return now }
	return s, fm, o
}

const (
	refusedG703 = `"refused":["The G703 is connected, but Commander doesn't support its firmware yet."`
	awayG703    = `{"id":"g703","name":"G703","known":true,"connected":false}`
	foundG703   = `{"id":"g703","name":"G703","known":true,"connected":true}`
)

func TestABatteryReadFindsARefusedG703(t *testing.T) {
	s, fm, o := mouseSeenElsewhere(t)
	fm.Description[1] = 5
	o.Battery()
	waitState(t, s, refusedG703)
}

func TestABatteryReadEndsTheNoticeOfTheG703(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(fm *hidpp.FakeMouse, o *mouse.Owner)
		want   string
	}{
		{"updated", func(fm *hidpp.FakeMouse, _ *mouse.Owner) { fm.Description[1] = 4 }, foundG703},
		{"switched off", func(fm *hidpp.FakeMouse, _ *mouse.Owner) { fm.Off = true }, awayG703},
		{"G HUB started", func(_ *hidpp.FakeMouse, o *mouse.Owner) {
			o.Running = func([]string) (map[string]bool, error) { return map[string]bool{procs.GHub[0]: true}, nil }
		}, foundG703},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, fm, o := mouseSeenElsewhere(t)
			fm.Description[1] = 5
			o.Battery()
			waitState(t, s, refusedG703)
			waitIdle(t, s)
			tt.change(fm, o)
			o.Battery()
			waitState(t, s, tt.want)
		})
	}
}

func waitIdle(t *testing.T, s *Service) {
	t.Helper()
	for range 400 {
		s.mu.Lock()
		idle := !s.mouseChecking && s.mouseAgain == nil
		s.mu.Unlock()
		if idle {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the G703 is checked all the time")
}

func TestARefusedG703IsGHubsWhileGHubRuns(t *testing.T) {
	s, fm, o := mouseSeenElsewhere(t)
	fm.Description[1] = 5
	o.Running = func([]string) (map[string]bool, error) { return map[string]bool{procs.GHub[0]: true}, nil }
	if m := call(t, s, "mouse", ""); m["found"] != true || m["inCharge"] != "ghub" || m["readable"] != false || m["profile"] != nil {
		t.Errorf("mouse: %v", m)
	}
	if e := entryOf(t, s.state(running), "g703"); !e.Connected || e.Refused != nil {
		t.Errorf("entry %+v", e)
	}
}

func TestDevicesChangedLeavesTheMouseAlone(t *testing.T) {
	s, fm, _ := mouseService(t)
	s.DevicesChanged()
	time.Sleep(20 * time.Millisecond)
	if n := len(fm.Requests()); n != 0 {
		t.Errorf("%d requests to a mouse that isn't refused", n)
	}
}

func TestTheRefusalTakesTheGivenName(t *testing.T) {
	e := deviceInfo{Status: "not connected"}
	e.refuse(module.DeviceName{Name: "my pad", Given: true}, device.Refusal{Kind: device.Incomplete})
	if e.Status != "not responding" || !e.Unanswered || e.Refused[0] != "My pad isn't responding." {
		t.Errorf("%+v", e)
	}
}
