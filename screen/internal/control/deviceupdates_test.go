// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"fmt"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/deviceupdate"
)

func TestDeviceUpdateCalls(t *testing.T) {
	f := &fake{theme: "dark"}
	d := f.deps(writeFolder(t))
	var requests int
	var automatic bool
	var history deviceupdate.History
	checker := deviceupdate.New(deviceupdate.Source{
		Name: "Keyboard", Installed: map[uint16]string{0x0139: "0.0.0.22", 0x0141: "0.0.0.25"},
		Fetch: func(context.Context, string) ([]byte, error) {
			requests++
			return []byte(`{"Software":[{"Driver":[[{"name":"Keyboard","version":"0.0.0.25","release":"2026-11-26","releasetextnotes":[{"Text":["- Example"]}]}]]}]}`), nil
		},
	}, history)
	checker.Save = func(h deviceupdate.History) error { history = h; return nil }
	checker.Logf = t.Logf
	checker.Enabled = func() (bool, error) { return automatic, nil }
	checker.SetEnabled = func(b bool) error { automatic = b; return nil }
	checker.Notify = func() { t.Error("manual check sent a notification") }
	d.DeviceUpdates = checker
	s := newService(t, d)
	checker.Changed = s.DeviceUpdateChanged
	st := running
	st.Run.USBRelease = 0x0139
	s.SetState(st)
	m := call(t, s, "checkDeviceUpdate", "")
	if m["firmware"] != "1.39" || m["date"] != "November 26, 2026" || requests != 1 {
		t.Fatal(m)
	}
	s.SetState(waiting)
	n := call(t, s, "state", "")["kb7"].(map[string]any)["update"].(map[string]any)
	if n["date"] != m["date"] {
		t.Fatal(n)
	}
	st.Run.USBRelease = 0x0141
	s.SetState(st)
	if checker.Status().Date != "" {
		t.Fatal("notice after installing")
	}
	st.Run.USBRelease = 0x0139
	s.SetState(st)
	if _, err := s.Handle(t.Context(), "hideDeviceUpdate", []byte(`{"date":"November 20, 2026"}`)); err == nil || history.Hidden != "" {
		t.Fatal("hid an update that wasn't shown", err)
	}
	if m := call(t, s, "hideDeviceUpdate", `{"date":"November 26, 2026"}`); m["date"] != nil || history.Hidden != "0.0.0.25" {
		t.Fatal(m, history)
	}
	m = call(t, s, "saveSettings", `{"checkDeviceUpdates":true}`)
	if !automatic || m["checkDeviceUpdates"] != true || m["checkUpdates"] != false || m["theme"] != "dark" {
		t.Fatal(m)
	}
	if _, err := s.Handle(t.Context(), "checkDeviceUpdate", []byte(`{"address":"other"}`)); err == nil || requests != 1 {
		t.Fatal(err, requests)
	}
}

func TestNoDeviceCheckWithoutAKeyboard(t *testing.T) {
	d := (&fake{}).deps(gamesOnly(t))
	d.DeviceUpdates = deviceupdate.New(deviceupdate.Source{}, deviceupdate.History{Release: 0x0141})
	s := newService(t, d)
	s.SetState(waiting)
	if _, err := s.Handle(t.Context(), "checkDeviceUpdate", nil); err == nil {
		t.Fatal("check was allowed")
	}
	if m := call(t, s, "state", "")["kb7"].(map[string]any); m["update"] != nil {
		t.Fatal(m)
	}
}

func TestAutomaticPluginSetting(t *testing.T) {
	d := (&fake{theme: "dark"}).deps(writeFolder(t))
	var on bool
	d.AutoPlugins = func() (bool, error) { return on, nil }
	d.SetAutoPlugins = func(value bool) error { on = value; return nil }
	s := newService(t, d)
	for _, want := range []bool{true, false} {
		got := call(t, s, "saveSettings", fmt.Sprintf(`{"autoPlugins":%t}`, want))
		if on != want || got["autoPlugins"] != want || got["theme"] != "dark" {
			t.Fatal(got)
		}
	}
}
