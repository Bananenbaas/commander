// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

var newer = Status{Refusal: device.Refusal{Kind: device.Firmware}}

func refusedBoard() error {
	return Layout.Refuse("no lighting part", []device.HIDCollection{{Interface: -1, Number: 1, Release: 0x0200}})
}

func (b *bench) told(n int) {
	b.t.Helper()
	got := 0
	for _, l := range b.log {
		if strings.HasPrefix(l, "motherboard: connected, but") {
			got++
		}
	}
	if got != n {
		b.t.Errorf("%d lines about it, want %d\n%s", got, n, strings.Join(b.log, "\n"))
	}
}

func TestRefusedBoardIsToldAfterTenSecondsAndNeverOpened(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.listErr = refusedBoard()
	b.start()
	b.run(9 * time.Second)
	b.want(0, Status{})
	b.run(time.Second)
	b.want(0, newer)
	b.told(1)
	if out := b.save(); out.Sent || out.Status != newer {
		t.Errorf("a save gives %+v", out)
	}
	b.run(time.Hour)
	b.event(events{resumed: true})
	b.want(0, newer)
	b.told(1)

	b.fusion = true
	b.run(3 * time.Second)
	b.want(0, Status{Held: true})
	b.run(time.Minute)
	b.want(0, Status{Held: true})
	b.fusion = false
	b.run(6 * time.Second)
	b.want(0, Status{})
	b.run(12 * time.Second)
	b.want(0, newer)

	b.listErr = nil
	b.event(events{changed: true})
	b.want(1, inUse)
}

func TestTheNoticeGoesWhenTheBoardIsGone(t *testing.T) {
	b := newBench(t)
	b.listErr = refusedBoard()
	b.start()
	b.run(10 * time.Second)
	b.want(0, newer)
	b.listErr, b.absent = nil, true
	b.event(events{changed: true})
	b.want(0, Status{})
}

func TestABoardInUseThatIsRefusedLater(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.start()
	b.want(1, inUse)
	b.listErr = refusedBoard()
	b.event(events{changed: true})
	b.want(1, Status{})
	b.run(12 * time.Second)
	b.want(1, newer)
	b.told(1)
	for _, l := range b.log {
		if strings.Contains(l, "is gone") || strings.Contains(l, "looking for") {
			t.Errorf("logged %q", l)
		}
	}
}
