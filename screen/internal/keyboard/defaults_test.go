// SPDX-License-Identifier: GPL-2.0-or-later

package keyboard

import (
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

type timed struct {
	*spy
	c  *clock
	at []time.Time
}

func (d *timed) SetFeature(b []byte) error {
	d.at = append(d.at, d.c.now())
	return d.spy.SetFeature(b)
}

func TestDefaultsWritesSendOnlyKnownReports(t *testing.T) {
	const profile = 1
	s := defaults.Factory()
	f := &device.Fake{}
	f.QueueFeature(ready(), ready())
	d := &timed{spy: &spy{Fake: f, afterSet: [][]byte{
		{0x03, 0x00, 0x01, profile},
		{0x03, 0x00, 0x31, 0x20},
	}}}
	kb, c := newTest(d)
	d.c = c

	steps := []struct {
		what string
		do   func() error
	}{
		{"names", func() error { return kb.WriteNamesTable(s.Names) }},
		{"switch", func() error { return kb.SwitchProfile(profile) }},
		{"buttons", func() error { return kb.WriteButtons(s.Buttons[profile]) }},
		{"types", func() error { return kb.WriteTypes(s.Types[profile]) }},
		{"redraw", func() error { return kb.WaitRedraw(5 * time.Second) }},
		{"lighting", func() error { return kb.WriteLightsTable(s.Lights[profile]) }},
	}
	for _, step := range steps {
		if err := step.do(); err != nil {
			t.Fatalf("%s: %v", step.what, err)
		}
	}

	sent := f.Features()
	want := []byte{0x16, 0x06, 0x29, 0x25, 0x11}
	if len(sent) != len(want) || len(d.at) != len(want) {
		t.Fatalf("%d feature reports set, want %d", len(sent), len(want))
	}
	for i, b := range sent {
		if b[0] == 0xa5 || b[0] == 0x35 {
			t.Errorf("report %d starts with 0x%02x, which is never to be sent", i, b[0])
		}
		if b[0] != want[i] {
			t.Errorf("report %d starts with 0x%02x, want 0x%02x", i, b[0], want[i])
		}
	}
	if gap := d.at[3].Sub(d.at[2]); gap < 200*time.Millisecond {
		t.Errorf("the type table came %v after the button table, want at least 200 ms", gap)
	}
	if frames := f.Frames(); len(frames) != 0 {
		t.Errorf("%d stream frames written, want none", len(frames))
	}
}
