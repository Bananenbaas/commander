// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

func TestShowDisconnectedSetting(t *testing.T) {
	d := (&fake{theme: "dark"}).deps(writeFolder(t))
	s := newService(t, d)
	if m := call(t, s, "settings", ""); m["showDisconnected"] != true {
		t.Fatalf("without a settings file: %v", m["showDisconnected"])
	}
	if _, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"showDisconnected":false}`)); err == nil {
		t.Error("saved without a place to save")
	}
	on := true
	var full error
	d.ShowDisconnected = func() (bool, error) { return on, nil }
	d.SetShowDisconnected = func(value bool) error {
		if full != nil {
			return full
		}
		on = value
		return nil
	}
	s = newService(t, d)
	for _, want := range []bool{false, true, false} {
		got := call(t, s, "saveSettings", fmt.Sprintf(`{"showDisconnected":%t}`, want))
		if on != want || got["showDisconnected"] != want || got["theme"] != "dark" {
			t.Fatal(got)
		}
	}
	if got := call(t, s, "saveSettings", `{"theme":"light"}`); got["showDisconnected"] != false {
		t.Errorf("another setting changed it: %v", got)
	}
	full = errors.New("the drive is full")
	if _, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"showDisconnected":true}`)); err == nil || on {
		t.Errorf("a save that failed: %v, %t", err, on)
	}
}

func TestOrderKeepsTheDevicesThatAreNotShown(t *testing.T) {
	var saved []string
	s := orderService(t, orderFolder(t), &kept{}, func(set module.Settings) error { saved = set.Order; return nil })
	s.SetPad(displaypad.Status{Connected: true})
	s.SetPad(displaypad.Status{})
	for i, c := range []struct{ ids, want string }{
		{`"kb7"`, "kb7 displaypad"}, {`"displaypad","kb7"`, "displaypad kb7"}, {`"kb7"`, "displaypad kb7"}, {`"displaypad"`, "displaypad kb7"},
	} {
		if m := call(t, s, "saveOrder", `{"list":"devices","ids":[`+c.ids+`]}`); m["ok"] != true {
			t.Fatalf("answer %v", m)
		}
		if got := idsOf(call(t, s, "state", ""), "devices"); got != c.want || strings.Join(saved, " ") != c.want {
			t.Errorf("move %d: listed %q, saved %v; want %q", i, got, saved, c.want)
		}
	}
}
