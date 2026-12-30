// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"errors"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func TestAControllerThatFailsIsNotGone(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.failSet = 1
	b.start()
	b.want(1, broken)
	b.event(events{changed: true})
	b.run(1500 * time.Millisecond)
	if got := b.o.status(); got != broken {
		t.Errorf("after another look at the devices: %+v", got)
	}
	b.absent = true
	b.event(events{changed: true})
	if got := b.o.status(); got != (Status{}) {
		t.Errorf("once it is gone: %+v", got)
	}
	b.absent, b.failSet = false, 0
	b.event(events{changed: true})
	b.run(5 * time.Second)
	if got := b.o.status(); got != inUse {
		t.Errorf("once it is back: %+v", got)
	}
}

func TestAControllerThatDoesNotAnswer(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.openErr = device.ErrTimeout
	b.start()
	b.want(0, Status{Present: true, Refusal: device.Refusal{Kind: device.Silent}})
	b.openErr = errors.New("access is denied")
	b.run(3 * time.Second)
	b.want(0, broken)
	b.openErr = nil
	b.run(time.Minute)
	b.want(1, inUse)
}

func TestAListThatFailsIsNotAnAbsentController(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.listErr = errors.New("no list")
	b.start()
	b.want(0, Status{Refusal: device.Refusal{Kind: device.Failed}})
	b.listErr = nil
	b.run(time.Minute)
	b.want(1, inUse)
	b.listErr = errors.New("no list")
	b.event(events{changed: true})
	if got := b.o.status(); !got.Connected {
		t.Errorf("a controller in use while the list fails: %+v", got)
	}
}
