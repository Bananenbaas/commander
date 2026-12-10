// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
)

// TestSideWidthRoundTrip: the sidebar's width is the default without the
// calls to read it, and saving one is then refused; with them it goes to
// Commander as dragged and comes back, with the limits beside it, and a
// width outside the limits is held to them.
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
