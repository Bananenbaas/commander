// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

func TestADeviceThatFailsNeedsAttention(t *testing.T) {
	n := module.DeviceName{Name: "Board"}
	for name, c := range map[string]struct {
		e    deviceInfo
		kind device.RefusalKind
		want deviceInfo
	}{
		"failed":           {deviceInfo{Status: "not connected"}, device.Failed, deviceInfo{Known: true, Failed: true, Status: "error"}},
		"no answer":        {deviceInfo{Status: "not connected"}, device.Silent, deviceInfo{Known: true, Unanswered: true, Status: "not responding"}},
		"failed, no words": {deviceInfo{}, device.Failed, deviceInfo{Known: true, Failed: true}},
		"in use":           {deviceInfo{Connected: true, Status: "connected"}, device.Failed, deviceInfo{Connected: true, Status: "connected"}},
		"held":             {deviceInfo{Held: true, Status: "not connected"}, device.Failed, deviceInfo{Held: true, Status: "not connected"}},
	} {
		c.e.refuse(n, device.Refusal{Kind: c.kind})
		if got, want := asJSON(t, c.e), asJSON(t, c.want); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

func TestAMouseCheckFromBeforeASwitchCountsForNothing(t *testing.T) {
	s, _ := mouseModuleService(t, writeFolder(t), false)
	connected := func() bool { return s.mouseNow().connected }
	old := s.mouseHere()
	if !s.noteMouse(old, true) || !connected() {
		t.Fatal("a check in time isn't taken")
	}
	call(t, s, "setDevice", `{"id":"g703","on":false}`)
	between := s.mouseHere()
	call(t, s, "setDevice", `{"id":"g703","on":true}`)
	if s.noteMouse(old, true) || s.noteMouse(between, true) || connected() {
		t.Error("the sidebar shows the mouse of an old check")
	}
	if now := s.mouseHere(); now.owner == nil || !s.noteMouse(now, true) || !connected() {
		t.Error("the next check isn't taken")
	}
}
