// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"errors"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func TestOpenTellsARefusedCableFromAReceiver(t *testing.T) {
	odd := []device.HIDCollection{{Interface: 2, Number: 1, UsagePage: 0xff00, Usage: 1, InputLen: 7, OutputLen: 7}}
	unread := []device.HIDCollection{{Interface: 2, Number: 1, Unread: true}}
	find := func(l *device.Layout, cs []device.HIDCollection) error { _, err := l.Find(cs); return err }
	denied := errors.New("access denied")
	for name, tt := range map[string]struct {
		wired, receiver error
		index           byte
		refused, absent bool
	}{
		"cable":                         {index: WiredIndex},
		"receiver":                      {wired: device.ErrNoReports, index: MouseIndex},
		"nothing":                       {wired: device.ErrNoReports, receiver: device.ErrNoReports, absent: true},
		"cable laid out differently":    {wired: find(WiredLayout, odd), refused: true, absent: true},
		"cable half read":               {wired: find(WiredLayout, unread), index: MouseIndex},
		"cable half read, alone":        {wired: find(WiredLayout, unread), receiver: device.ErrNoReports, refused: true, absent: true},
		"receiver laid out differently": {wired: device.ErrNoReports, receiver: find(receiverLayout, odd), absent: true},
		"cable denied":                  {wired: denied, receiver: device.ErrNoReports},
		"receiver denied":               {wired: device.ErrNoReports, receiver: denied},
	} {
		t.Run(name, func(t *testing.T) {
			f := &Fake{}
			d, err := open(func(l *device.Layout) (Transport, error) {
				e := tt.receiver
				if l == WiredLayout {
					e = tt.wired
				}
				if e != nil {
					return nil, e
				}
				return f, nil
			})
			if tt.index != 0 {
				if err != nil || d.index != tt.index {
					t.Fatalf("%v, %v; want device index %02x", d, err, tt.index)
				}
				return
			}
			var le *device.LayoutError
			if err == nil || errors.As(err, &le) != tt.refused || errors.Is(err, ErrNotFound) != tt.absent {
				t.Fatalf("err = %v, want refused %v, not found %v", err, tt.refused, tt.absent)
			}
			if len(f.Written()) != 0 {
				t.Error("something was written")
			}
		})
	}
}
