// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"fmt"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func refusedKB7(release uint16) error {
	l := &device.Layout{Name: "KB7", ShowVersion: true, KnownReleases: []uint16{0x0141}, Absent: device.ErrNotFound}
	return fmt.Errorf("open: %w", l.Refuse("no part", []device.HIDCollection{{Interface: 2, Number: 1, Release: release}}))
}

func TestSaveToARefusedKB7(t *testing.T) {
	const absent = "The KB7 isn't connected."
	for name, tt := range map[string]struct {
		seen, save error
		looks      int
		why, err   string
	}{
		"within ten seconds": {refusedKB7(0x0142), refusedKB7(0x0142), 2, absent, "Could not save to the KB7. " + absent},
		"told":               {refusedKB7(0x0142), refusedKB7(0x0142), 3, "Commander doesn't support the KB7's firmware yet.", "Could not save. Commander doesn't support the KB7's firmware yet."},
		"known release":      {refusedKB7(0x0141), refusedKB7(0x0141), 3, "The KB7 isn't responding.", "Could not save to the KB7. The KB7 isn't responding."},
		"unplugged since":    {refusedKB7(0x0142), device.ErrNotFound, 3, absent, "Could not save to the KB7. " + absent},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			h := newHandLoop()
			c := newClock()
			s := startInUse(t, f, h, nil)
			s.judge.Now = c.get
			for i := range tt.looks {
				if i > 0 {
					c.pass(5 * time.Second)
				}
				s.judge.See(tt.seen)
			}
			failSave(t, s, f, h, tt.save)
			st := f.last()
			if st.SaveErr != tt.why || st.Err != tt.err || st.Unsupported != (name == "told") {
				t.Errorf("SaveErr %q, Err %q, Unsupported %v; want %q, %q", st.SaveErr, st.Err, st.Unsupported, tt.why, tt.err)
			}
			if !st.Owed || st.NoAnswer || !st.NotConnected {
				t.Errorf("state %+v, want the save owed without the advice for no answer", st)
			}
		})
	}
}
