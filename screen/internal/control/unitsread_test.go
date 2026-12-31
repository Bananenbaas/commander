// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

const (
	readerID = "acme-reader"
	secondEx = "commander-devices-0.5.0.exe"
)

func acmeReader() layout.Unit {
	u := dataDevice(readerID, "mouse")
	u.Access, u.Wireless, u.Parts = "read", true, nil
	return u
}

func TestADeviceThatOnlyReadsInTheState(t *testing.T) {
	r := unitService(t, modernFolder(t, nil))
	l := r.found(acmeReader(), unit.Status{Connected: true, Read: unit.Readings{Firmware: "1.04", ReportRate: 1000, HasBattery: true, Battery: battery.Level{Percent: 82, Charging: true}}})
	r.found(acmeComet(), unit.Status{})
	m := call(t, r.s, "state", "")
	if row := m["modules"].([]any)[1].(map[string]any); row["id"] != readerID || row["lead"] != "ACME READER · wireless mouse" {
		t.Errorf("the module %v", row)
	}
	entry := map[string]any{"id": readerID, "name": "READER", "known": true, "connected": true, "status": "connected", "tone": "ok", "battery": "82%, charging"}
	r.wants("the device", r.entry(readerID), entry)
	page := map[string]any{"kind": "mouse", "readOnly": true, "firmware": "1.04", "reportRate": float64(1000), "zones": []any{}, "effects": []any{}, "active": "", "profiles": map[string]any{}, "loadError": ""}
	r.wants("the page", r.page(readerID), page)
	if m["activeGame"] != nil {
		t.Errorf("a device without game profiles gives the active one: %v", m["activeGame"])
	}
	if text := js(t, call(t, r.s, "gameProfile", `{"id":"`+scProfile+`"}`)["lighting"]); text != `[{"id":"acme-comet","uses":"desktop-none"}]` {
		t.Errorf("a game profile's lighting: %s", text)
	}

	l.see(unit.Status{})
	r.until("it's away", func() bool { return r.entry(readerID)["connected"] == false })
	delete(entry, "battery")
	entry["connected"], entry["status"], entry["tone"] = false, "not connected", "warm"
	r.wants("the device while it's away", r.entry(readerID), entry)
	delete(page, "firmware")
	delete(page, "reportRate")
	r.wants("the page while it's away", r.page(readerID), page)
}

func TestADeviceThatTurnsOutToOnlyReadInTheState(t *testing.T) {
	r := unitService(t, modernFolder(t, nil))
	l := r.found(acmeComet(), ready)
	l.see(unit.Status{Connected: true, OnlyReads: true, Read: unit.Readings{Firmware: "1.5"}})
	r.until("it only reads", func() bool { return r.page(cometID)["readOnly"] == true })
	page := map[string]any{"kind": "mouse", "readOnly": true, "firmware": "1.5", "zones": []any{}, "effects": []any{}, "active": "", "profiles": map[string]any{}, "loadError": ""}
	r.wants("the page", r.page(cometID), page)
	before := folderFiles(t, r.s.d.Dir)
	args := argsOf(t, map[string]any{"device": cometID, "profile": "desktop", "lighting": nil})
	if out, err := r.s.Handle(context.Background(), "saveUnitLighting", []byte(args)); err == nil {
		t.Errorf("a save was answered with %v", out)
	}
	if got := folderFiles(t, r.s.d.Dir); !reflect.DeepEqual(got, before) {
		t.Error("something was written")
	}
	l.see(ready)
	r.until("it can be changed", func() bool { return r.page(cometID)["readOnly"] == nil })
}

func TestTheBatteryOfABuiltInDeviceStays(t *testing.T) {
	r := unitService(t, modernFolder(t, nil))
	r.s.d.BatteryLevel = func(string) battery.Level { return battery.Unknown }
	r.found(acmeReader(), unit.Status{Connected: true, Read: unit.Readings{HasBattery: true}})
	if got := r.entry(readerID)["battery"]; got != "0%" {
		t.Errorf("the battery is %v", got)
	}
}

func TestTheMissingFile(t *testing.T) {
	r := unitService(t, modernFolder(t, nil))
	missing := secondEx
	r.s.d.MissingFile = func() string { return missing }
	r.found(acmeComet(), unit.Status{})
	r.found(acmeReader(), unit.Status{Refusal: device.Refusal{Kind: device.Silent}})
	r.found(zenithSlab(), ready)
	want := map[string]any{"id": cometID, "name": "COMET", "known": true, "connected": false, "status": "error", "tone": "warm", "failed": true, "missing": secondEx}
	r.wants("a device that needs it", r.entry(cometID), want)
	want["id"], want["name"] = readerID, "READER"
	r.wants("one that only reads", r.entry(readerID), want)
	r.wants("one that works", r.entry(slabID), map[string]any{"id": slabID, "name": "SLAB", "known": true, "connected": true, "status": "connected", "tone": "ok"})
	missing = ""
	r.wants("once it's there", r.entry(cometID), map[string]any{"id": cometID, "name": "COMET", "known": true, "connected": false, "status": "not connected", "tone": "warm"})
}

func TestFetchFile(t *testing.T) {
	r := unitService(t, modernFolder(t, nil))
	if _, err := r.s.Handle(context.Background(), "fetchFile", nil); err == nil || err.Error() != "fetchFile: "+reasonInLogText {
		t.Errorf("without a file to fetch: %v", err)
	}
	var answer error
	asked := 0
	r.s.d.FetchFile = func(ctx context.Context) error {
		if ctx.Err() != nil {
			t.Error("the context has ended")
		}
		asked++
		return answer
	}
	r.s.DropEvents()
	if out := call(t, r.s, "fetchFile", ""); out["ok"] != true || asked != 1 {
		t.Errorf("%v, asked %d times", out, asked)
	}
	select {
	case m := <-r.s.Events():
		if m.Event != "state" {
			t.Errorf("the window is told %q", m.Event)
		}
	case <-time.After(5 * time.Second):
		t.Error("the window isn't told")
	}
	answer = errors.New("Check your internet connection and try again.")
	if _, err := r.s.Handle(context.Background(), "fetchFile", nil); !errors.Is(err, answer) || err.Error() != "fetchFile: Check your internet connection and try again." {
		t.Errorf("a failure: %v", err)
	}
}
