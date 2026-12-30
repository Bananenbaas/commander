// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/battery"
)

func TestStateTellsTheBattery(t *testing.T) {
	for name, c := range map[string]struct {
		level battery.Level
		away  bool
		want  any
	}{
		"known":         {level: battery.Level{Percent: 82}, want: "82%"},
		"charging":      {level: battery.Level{Percent: 82, Charging: true}, want: "82%, charging"},
		"empty":         {level: battery.Level{}, want: "0%"},
		"unknown":       {level: battery.Unknown},
		"not connected": {level: battery.Level{Percent: 82}, away: true},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := mouseModuleService(t, writeFolder(t), false)
			s.d.BatteryLevel = func(id string) battery.Level {
				if id == "g703" {
					return c.level
				}
				return battery.Unknown
			}
			s.noteMouse(s.mouseHere(), !c.away)
			opened := mouseOpens.Load()
			state := asJSON(t, s.state(running)).(map[string]any)
			if got := mouseEntryOf(state)["battery"]; got != c.want {
				t.Errorf("the G703's battery is %v, want %v", got, c.want)
			}
			for _, d := range state["devices"].([]any) {
				if e := d.(map[string]any); e["id"] != "g703" && e["battery"] != nil {
					t.Errorf("%v has the battery %v", e["id"], e["battery"])
				}
			}
			if n := mouseOpens.Load() - opened; n != 0 {
				t.Errorf("the state opened the mouse %d times", n)
			}
		})
	}
}

func TestStateWithoutABatteryReader(t *testing.T) {
	s, _ := mouseModuleService(t, writeFolder(t), false)
	s.noteMouse(s.mouseHere(), true)
	if got := mouseEntryOf(asJSON(t, s.state(running)).(map[string]any))["battery"]; got != nil {
		t.Errorf("the G703's battery is %v without a reader", got)
	}
}

func TestBatteryThatChangesReachesTheWindow(t *testing.T) {
	s, _ := mouseModuleService(t, writeFolder(t), false)
	level := battery.Level{Percent: 82}
	s.d.BatteryLevel = func(string) battery.Level { return level }
	s.noteMouse(s.mouseHere(), true)
	for nextEvent(s, 300*time.Millisecond) != "" {
	}
	s.BatteryChanged()
	if got := nextEvent(s, 5*time.Second); got != "state" {
		t.Errorf("the event after the battery changed is %q, want state", got)
	}
}

func nextEvent(s *Service, within time.Duration) string {
	select {
	case m := <-s.Events():
		return m.Event
	case <-time.After(within):
		return ""
	}
}
