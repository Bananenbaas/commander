// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

func measuredPad() []device.HIDCollection {
	return []device.HIDCollection{
		{Interface: 0, Number: -1, UsagePage: 0x0001, Usage: 6, InputLen: 9, OutputLen: 2},
		{Interface: 1, Number: -1, UsagePage: 0xff01, Usage: 2, OutputLen: 1025},
		{Interface: 3, Number: -1, UsagePage: 0xff00, Usage: 1, InputLen: 65, OutputLen: 65, FeatureLen: 65},
	}
}

func refusedPads() map[string][]device.HIDCollection {
	out := map[string][]device.HIDCollection{}
	with := func(name string, change func([]device.HIDCollection) []device.HIDCollection) {
		out[name] = change(measuredPad())
	}
	with("no command part", func(cs []device.HIDCollection) []device.HIDCollection { return cs[:2] })
	with("no data part", func(cs []device.HIDCollection) []device.HIDCollection { return slices.Delete(cs, 1, 2) })
	with("two data parts", func(cs []device.HIDCollection) []device.HIDCollection {
		extra := cs[1]
		extra.Interface = 4
		return append(cs, extra)
	})
	with("longer commands", func(cs []device.HIDCollection) []device.HIDCollection { cs[2].OutputLen = 129; return cs })
	with("longer answers", func(cs []device.HIDCollection) []device.HIDCollection { cs[2].InputLen = 129; return cs })
	with("no answers", func(cs []device.HIDCollection) []device.HIDCollection { cs[2].InputLen = 0; return cs })
	with("longer data", func(cs []device.HIDCollection) []device.HIDCollection { cs[1].OutputLen = 2049; return cs })
	return out
}

func TestPadLayout(t *testing.T) {
	cs := measuredPad()
	for i := range cs {
		cs[i].Release = 0x7777
	}
	if idx, err := padLayout.Find(cs); err != nil || idx[0] != 2 || idx[1] != 1 {
		t.Fatalf("Find = %v, %v; want 2, 1", idx, err)
	}
	var le *device.LayoutError
	for name, cs := range refusedPads() {
		if _, err := padLayout.Find(cs); !errors.As(err, &le) || !errors.Is(err, ErrNotFound) || le.Version != "" {
			t.Errorf("%s: %v, want a LayoutError without a version", name, err)
		}
	}
	if _, err := padLayout.Find(nil); !errors.Is(err, ErrNotFound) || errors.As(err, &le) {
		t.Errorf("nothing connected: %v", err)
	}
	if _, err := padLayout.Find(append(measuredPad(), measuredPad()...)); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("two DisplayPads: %v", err)
	}
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *clock) add(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.now = c.now.Add(d) }

func TestRefusedPadIsToldAfterTenSecondsAndNeverWrittenTo(t *testing.T) {
	for name, cs := range refusedPads() {
		t.Run(name, func(t *testing.T) {
			c := &clock{now: time.Unix(1000, 0)}
			var mu sync.Mutex
			var log []string
			present, looks := cs, 0
			count := func() int { mu.Lock(); defer mu.Unlock(); return looks }
			h := start(t, setupWith(nil), func(h *harness) {
				h.judge = &device.Judge{Now: c.Now, Logf: func(f string, _ ...any) { mu.Lock(); defer mu.Unlock(); log = append(log, f) }}
				pad := h.pad
				h.open = func() (Transport, error) {
					mu.Lock()
					defer mu.Unlock()
					looks++
					if _, err := padLayout.Find(present); err != nil {
						return nil, err
					}
					return pad.Open()
				}
			})
			for range 2 {
				n := count()
				h.until("two more looks", func() bool { return count() >= n+2 })
				if s := h.status(); s != (Status{}) {
					t.Fatalf("within ten seconds: %+v", s)
				}
				c.add(5 * time.Second)
			}
			told := Status{Refusal: device.Refusal{Kind: device.Firmware}}
			h.until("the refusal", func() bool { return h.status() == told })
			if len(h.pad.writes()) != 0 || h.pad.openCount() != 0 {
				t.Error("the refused DisplayPad was opened")
			}
			mu.Lock()
			if len(log) != 1 || !strings.Contains(log[0], "connected, but") {
				t.Errorf("log %q", log)
			}
			mu.Unlock()

			h.setRunning(procs.BaseCamp[0], true)
			h.until("Base Camp's own notice", func() bool { return h.status() == Status{BaseCamp: true} })
			h.setRunning(procs.BaseCamp[0], false)
			h.until("the wait starts again", func() bool { return h.status() == Status{} })

			mu.Lock()
			present = measuredPad()
			mu.Unlock()
			h.until("in use", func() bool { return h.status().Connected && h.status().Refusal == device.Refusal{} })
		})
	}
}
