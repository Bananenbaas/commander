// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"slices"
	"testing"
	"unicode/utf16"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func TestOneNotificationAboutTheFirmwarePerStart(t *testing.T) {
	n := module.DeviceName{Name: "KB7"}
	state := func(waiting string, r device.Refusal) supervisor.State {
		return supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: waiting, Refusal: r}}
	}
	newer := state(run.WaitFirmware, device.Refusal{Kind: device.Firmware, Version: "1.42"})
	hidden := state(run.WaitIncomplete, device.Refusal{Kind: device.Incomplete})
	looking := state("keyboard", device.Refusal{})
	for name, tt := range map[string]struct {
		st       supervisor.State
		want     balloon
		tip      string
		blinking bool
	}{
		"firmware": {newer, balloon{"KB7 not in use by Commander",
			"The KB7 is connected, but Commander doesn't support its firmware (version 1.42) yet. Check for a Commander update. If there's no update, select Help to report the problem."},
			"Commander: KB7 not in use by Commander", false},
		"a part missing": {hidden, balloon{"KB7 not responding", "Unplug the KB7 and plug it back in."}, "Commander: KB7 not responding", true},
	} {
		t.Run(name, func(t *testing.T) {
			var r refusalBalloon
			if got := append(r.next(n, looking, true), r.next(n, tt.st, false)...); got != nil {
				t.Errorf("before it shows: %+v", got)
			}
			if got := r.next(n, tt.st, true); !slices.Equal(got, []balloon{tt.want}) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			for _, st := range []supervisor.State{tt.st, looking, newer, hidden} {
				if got := r.next(n, st, true); got != nil {
					t.Errorf("once more: %+v", got)
				}
			}
			if got := balloonsShown(n, looking, tt.st, true); got != nil {
				t.Errorf("the other notifications say %+v", got)
			}
			if got := tipFor(tt.st, n); got != tt.tip {
				t.Errorf("tooltip %q, want %q", got, tt.tip)
			}
			if notAnswering(tt.st) != tt.blinking {
				t.Errorf("blinking %v, want %v", !tt.blinking, tt.blinking)
			}
		})
	}
}

func TestTheNotificationFitsWithTheLongestName(t *testing.T) {
	n := module.DeviceName{Name: "Wwwwwwwwwwwwwwwwwwwwwwwwwwwwwwww", Given: true}
	st := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: run.WaitFirmware, Refusal: device.Refusal{Kind: device.Firmware, Version: "1.42"}}}
	got := new(refusalBalloon).next(n, st, true)[0]
	if len(utf16.Encode([]rune(got.title))) > 63 || len(utf16.Encode([]rune(got.text))) > 255 {
		t.Errorf("Windows cuts %+v", got)
	}
}
