// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

func refusedKB7(release uint16) error {
	l := &device.Layout{Name: "KB7", ShowVersion: true, KnownReleases: []uint16{0x0141}, Absent: device.ErrNotFound}
	return l.Refuse("no part", []device.HIDCollection{{Interface: 2, Number: 1, Release: release}})
}

var (
	lookingFor = Status{Profile: -1, Waiting: "keyboard"}
	newer      = Status{Profile: -1, Waiting: WaitFirmware, USBRelease: 0x0142, Refusal: device.Refusal{Kind: device.Firmware, Version: "1.42"}}
	hidden     = Status{Profile: -1, Waiting: WaitIncomplete, USBRelease: 0x0141, Refusal: device.Refusal{Kind: device.Incomplete}}
)

func TestRefusedKeyboardIsToldAfterTenSeconds(t *testing.T) {
	for _, tt := range []struct {
		release uint16
		told    Status
	}{{0x0142, newer}, {0x0141, hidden}} {
		test(t, func(h *harness) {
			var at []time.Duration
			h.openErr = func(n int) error {
				if n < 8 {
					return refusedKB7(tt.release)
				}
				return nil
			}
			h.onPoll[9] = h.cancel
			d := h.deps()
			var got []Status
			d.Status = func(s Status) { got, at = append(got, s), append(at, time.Since(h.start)) }
			if err := Run(h.ctx, testConfig(), d); err != nil {
				t.Fatal(err)
			}
			wantStatuses(h, &got, lookingFor, tt.told, Status{Profile: 0})
			if at[1] != 10*time.Second || at[2] != 16*time.Second {
				t.Errorf("told at %v, in use at %v; want 10 s and 16 s", at[1], at[2])
			}
			if n := len(h.logged("KB7: connected, but")); n != 1 {
				t.Errorf("%d lines about it, want 1", n)
			}
			h.wantLogged(0, replugMsg)
		})
	}
}

func TestSwarmTakesARefusedKeyboard(t *testing.T) {
	test(t, func(h *harness) {
		h.openErr = func(int) error { return refusedKB7(0x0142) }
		h.onPoll[6] = func() { h.running[procs.Swarm[0]] = true }
		h.onPoll[7] = func() { h.running[procs.Swarm[0]] = false }
		h.onPoll[13] = h.cancel
		got := statusRun(h)
		swarm := Status{Profile: -1, Waiting: "Swarm II"}
		wantStatuses(h, got, lookingFor, newer, swarm, lookingFor, newer)
		if slices.ContainsFunc(h.log, func(s string) bool { return strings.HasPrefix(s, "notify") }) {
			t.Error("something was sent")
		}
	})
}

func TestTheNoticeGoesWhenTheKeyboardIsUnplugged(t *testing.T) {
	test(t, func(h *harness) {
		h.openErr = func(n int) error {
			if n < 6 {
				return refusedKB7(0x0142)
			}
			return device.ErrNotFound
		}
		h.onPoll[7] = h.cancel
		wantStatuses(h, statusRun(h), lookingFor, newer, lookingFor)
	})
}

func TestTheJudgeOutlivesTheLoop(t *testing.T) {
	test(t, func(h *harness) {
		h.openErr = func(int) error { return refusedKB7(0x0142) }
		j := &device.Judge{}
		for range 6 {
			j.See(refusedKB7(0x0142))
			time.Sleep(2 * time.Second)
		}
		h.onPoll[1] = h.cancel
		d := h.deps()
		d.Judge = j
		if err := Run(h.ctx, testConfig(), d); err != nil && !errors.Is(err, h.ctx.Err()) {
			t.Fatal(err)
		}
		wantStatuses(h, &h.statuses, lookingFor, newer)
	})
}
