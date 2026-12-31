// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

type heard struct {
	state   guest.State
	reasons string
	want    unit.Status
}

var (
	failed     = unit.Status{Refusal: device.Refusal{Kind: device.Failed}}
	silent     = unit.Status{Refusal: device.Refusal{Kind: device.Silent}}
	incomplete = unit.Status{Refusal: device.Refusal{Kind: device.Incomplete}}
	other      = unit.Status{Refusal: device.Refusal{Kind: device.Failed}, TakesOther: true}
	ready      = unit.Status{Connected: true}
	onlyReads  = unit.Status{Connected: true, OnlyReads: true}
	held       = unit.Status{Held: true}
	byWindows  = unit.Status{Held: true, ByWindows: true}
	nothing    = unit.Status{}
)

var hearing = []heard{
	{"opening", "", nothing}, {"paused", "", nothing}, {"stopping", "", nothing}, {"still_stopping", "", nothing}, {"closed", "", nothing},
	{"ready", "", ready}, {"ready", "firmware", onlyReads},
	{"held", "maker_software", held}, {"held", "windows_lighting", byWindows}, {"held", "maker_software windows_lighting", held},
	{"held", "windows_lighting maker_software", held}, {"held", "", failed},
	{"silent", "", silent}, {"failed", "", failed},
	{"refused", "two_alike", failed}, {"refused", "shape", failed}, {"refused", "not_identified", incomplete}, {"refused", "", other},
}

func says(state guest.State, reasons string) guest.Status {
	s := guest.Status{State: state}
	for _, name := range strings.Fields(reasons) {
		s.Reasons = append(s.Reasons, guest.Reason{Reason: guest.ReasonName(name)})
	}
	return s
}

func TestWhatAStateIsForTheWindow(t *testing.T) {
	for _, c := range hearing {
		if got := (&hears{}).status(says(c.state, c.reasons)); got != c.want {
			t.Errorf("%s with %q: %+v, want %+v", c.state, c.reasons, got, c.want)
		}
	}
}

func TestEveryStateAndReasonOfTheMessagesHasARow(t *testing.T) {
	text, err := os.ReadFile("../../../crates/wire/cases/kinds.json")
	if err != nil {
		t.Fatal(err)
	}
	var kinds struct{ States, Reasons []string }
	if err := json.Unmarshal(text, &kinds); err != nil || len(kinds.States) == 0 || len(kinds.Reasons) == 0 {
		t.Fatalf("%+v, %v", kinds, err)
	}
	for _, state := range kinds.States {
		if !slices.ContainsFunc(hearing, func(h heard) bool { return string(h.state) == state && h.reasons == "" }) {
			t.Errorf("no row for the state %s", state)
		}
		for _, reason := range kinds.Reasons {
			got := (&hears{}).status(says(guest.State(state), reason))
			if got.Ready() != (state == "ready") {
				t.Errorf("%s with %s: %+v", state, reason, got)
			}
		}
	}
	for _, reason := range kinds.Reasons {
		if !slices.ContainsFunc(hearing, func(h heard) bool { return h.reasons == reason }) {
			t.Errorf("no row for the reason %s", reason)
		}
	}
}

func TestOpeningKeepsTheLastTrouble(t *testing.T) {
	for _, c := range hearing {
		h := &hears{}
		said := h.status(says(c.state, c.reasons))
		want := said
		if said.Ready() {
			want = unit.Status{OnlyReads: said.OnlyReads}
		}
		for _, state := range []guest.State{"opening", "paused", "opening"} {
			if got := h.status(says(state, "")); got != want {
				t.Errorf("%s with %q, then %s: %+v, want %+v", c.state, c.reasons, state, got, want)
			}
		}
	}
	h := &hears{}
	h.status(says("silent", ""))
	h.status(says("closed", ""))
	if got := h.status(says("opening", "")); got != nothing {
		t.Errorf("used again: %+v", got)
	}
}

func TestOnlyReadingIsRememberedUntilAReadyWithoutIt(t *testing.T) {
	h := &hears{}
	h.status(says("ready", "firmware"))
	for _, c := range []heard{{"held", "maker_software", held}, {"silent", "", silent}, {"opening", "", silent}, {"failed", "", failed}} {
		c.want.OnlyReads = true
		if got := h.status(says(c.state, c.reasons)); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.state, got, c.want)
		}
	}
	if got := h.status(says("closed", "")); got != nothing {
		t.Errorf("let go: %+v", got)
	}
	if got := h.status(says("held", "maker_software")); !got.OnlyReads {
		t.Errorf("used again: %+v", got)
	}
	if got := h.status(says("ready", "")); got != ready {
		t.Errorf("with other firmware: %+v", got)
	}
	if got := h.status(says("held", "maker_software")); got != held {
		t.Errorf("after that: %+v", got)
	}
}

func TestWhatWasReadGoesAlong(t *testing.T) {
	firmware := "1.3"
	s := guest.Status{State: "ready", Rev: 7, Firmware: &firmware, Parts: []guest.PartNow{
		guest.DPINow{X: 800}, guest.BatteryNow{Percent: 82, Charging: true},
	}}
	want := unit.Status{Connected: true, Rev: 7, Read: unit.Readings{Firmware: "1.3", HasBattery: true, Battery: battery.Level{Percent: 82, Charging: true}}}
	if got := (&hears{}).status(s); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
	s.Parts = nil
	want.Read.HasBattery, want.Read.Battery = false, battery.Level{}
	if got := (&hears{}).status(s); got != want {
		t.Errorf("without a battery: %+v, want %+v", got, want)
	}
}

func TestWhichPartsHaveLightsGoesAlong(t *testing.T) {
	s := guest.Status{State: "ready"}
	if got := (&hears{}).status(s).Read.Lights; got != nil {
		t.Errorf("without a word about it: %+v", got)
	}
	for _, zones := range [][]string{{"channel-1", "channel-3"}, {}} {
		s.Parts = []guest.PartNow{guest.LightingNow{Zones: zones}}
		if got := (&hears{}).status(s).Read.Lights; got == nil || !slices.Equal(got.Zones, zones) {
			t.Errorf("%q: %+v", zones, got)
		}
	}
}
