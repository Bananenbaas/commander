// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
)

func TestSideWidthRoundTrip(t *testing.T) {
	f := &fake{theme: "light"}
	s := newService(t, f.deps(writeFolder(t)))
	m := call(t, s, "settings", "")
	if m["sideWidth"] != float64(appdata.DefaultSideWidth) || m["sideWidthMin"] != float64(appdata.MinSideWidth) || m["sideWidthMax"] != float64(appdata.MaxSideWidth) || m["sideWidthDefault"] != float64(appdata.DefaultSideWidth) {
		t.Fatalf("without the settings: %v", m)
	}
	if _, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"sideWidth":300}`)); err == nil {
		t.Error("a width was saved without a way to save it")
	}

	width := 260
	d := f.deps(writeFolder(t))
	d.SideWidth = func() (int, error) { return width, nil }
	d.SetSideWidth = func(w int) error { width = w; return nil }
	s = newService(t, d)
	if m := call(t, s, "settings", ""); m["sideWidth"] != float64(260) {
		t.Fatalf("260 reads as %v", m["sideWidth"])
	}
	for _, c := range []struct {
		args string
		want int
	}{
		{`{"sideWidth":300}`, 300},
		{`{"sideWidth":10}`, appdata.MinSideWidth},
		{`{"sideWidth":9000}`, appdata.MaxSideWidth},
	} {
		m := call(t, s, "saveSettings", c.args)
		if width != c.want || m["sideWidth"] != float64(c.want) {
			t.Errorf("%s: saved %d, answered %v; want %d", c.args, width, m["sideWidth"], c.want)
		}
	}
	width = 9999
	if m := call(t, s, "settings", ""); m["sideWidth"] != float64(appdata.MaxSideWidth) {
		t.Errorf("a width over the limit reads as %v", m["sideWidth"])
	}
	if _, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"sideWidth":"wide"}`)); err == nil {
		t.Error("a width that is no number was taken")
	}
}

func TestSideStatusTextRoundTrip(t *testing.T) {
	f := &fake{theme: "light"}
	s := newService(t, f.deps(writeFolder(t)))
	if m := call(t, s, "settings", ""); m["sideStatusText"] != false {
		t.Fatalf("without the settings: sideStatusText %v", m["sideStatusText"])
	}
	if _, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"sideStatusText":true}`)); err == nil {
		t.Error("the words were switched on without a way to save it")
	}

	on, saves := false, 0
	var fail error
	d := f.deps(writeFolder(t))
	d.SideStatusText = func() (bool, error) { return on, nil }
	d.SetSideStatusText = func(o bool) error {
		if fail != nil {
			return fail
		}
		on = o
		saves++
		return nil
	}
	s = newService(t, d)
	if m := call(t, s, "settings", ""); m["sideStatusText"] != false {
		t.Fatalf("sideStatusText %v, want off at first", m["sideStatusText"])
	}
	if m := call(t, s, "saveSettings", `{"sideStatusText":true}`); m["sideStatusText"] != true || !on {
		t.Fatalf("after switching on: %v, saved %v", m["sideStatusText"], on)
	}
	if m := call(t, s, "settings", ""); m["sideStatusText"] != true {
		t.Fatalf("read back: %v", m["sideStatusText"])
	}
	if m := call(t, s, "saveSettings", `{"sideStatusText":false}`); m["sideStatusText"] != false || on {
		t.Fatalf("after switching off: %v, saved %v", m["sideStatusText"], on)
	}
	if saves != 2 {
		t.Errorf("%d saves, want 2", saves)
	}
	fail = errors.New("disk full")
	if _, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"sideStatusText":true}`)); err == nil {
		t.Error("a failed save gave no error")
	}
	if _, err := s.Handle(context.Background(), "saveSettings", json.RawMessage(`{"sideStatusText":"yes"}`)); err == nil {
		t.Error("a value that is no switch was taken")
	}
}
