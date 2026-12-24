// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
)

// savingCalls are the calls that change the configuration folder, a
// device or the settings: at Detailed each says what it was asked to
// change and how it ended.
var savingCalls = map[string]bool{
	"saveSettings": true, "saveDeviceProfile": true, "saveDisplayPad": true, "saveMotherboard": true,
	"placeButton": true, "saveDeviceProfiles": true, "importPicture": true, "importFont": true,
	"saveDeviceLight": true, "saveGameProfile": true, "deleteGameProfile": true, "setDefaultProfile": true,
	"loadGameProfile": true, "duplicateProfile": true, "newProfile": true, "deleteProfile": true, "saveScreen": true,
	"restoreDefaults": true, "putProfilesBack": true, "keepAsIs": true, "saveDefaultsAgain": true,
	"factoryReset": true, "saveToKB7": true, "saveMouse": true, "restoreMouseDefaults": true,
	"switchService": true, "setDevice": true, "renameDevice": true, "setPlugin": true,
}

// shownValues are the arguments whose short text values a detailed line
// shows: which device, game profile or choice. Other text, such as names,
// pictures, programs and paths, is told by its field name only.
var shownValues = map[string]bool{
	"device": true, "profile": true, "id": true, "theme": true, "follow": true,
	"logDetail": true, "batteryTray": true, "module": true,
}

// detailAsked writes the detailed line of a saving call: its name and the
// fields it was sent, with short values where they say what was changed.
func detailAsked(call string, args json.RawMessage) {
	if !savingCalls[call] || !appdata.Detailed() {
		return
	}
	appdata.Detailf("window: %s asked: %s", call, describeArgs(args))
}

// detailAnswered writes the detailed line of how a saving call ended.
func detailAnswered(call string, out any, err error) {
	if !savingCalls[call] || !appdata.Detailed() {
		return
	}
	if err != nil {
		appdata.Detailf("window: %s: refused as a bad call", call)
		return
	}
	m, ok := out.(map[string]any)
	if !ok {
		appdata.Detailf("window: %s: done", call)
		return
	}
	switch {
	case m["changed"] == true:
		appdata.Detailf("window: %s: not saved, the file changed since the window read it", call)
	case m["ok"] == false && m["errors"] != nil:
		appdata.Detailf("window: %s: not saved, a field was refused", call)
	case m["ok"] == false:
		appdata.Detailf("window: %s: not saved", call)
	default:
		var parts []string
		if c, ok := m["change"].(string); ok && c != "" {
			parts = append(parts, "the change is "+c)
		}
		if b, ok := m["backups"].([]string); ok && len(b) > 0 {
			parts = append(parts, fmt.Sprintf("%d backup(s) made", len(b)))
		}
		if len(parts) == 0 {
			appdata.Detailf("window: %s: saved", call)
			return
		}
		appdata.Detailf("window: %s: saved; %s", call, strings.Join(parts, ", "))
	}
}

// logCall writes how a call of the window ended: a call that failed with
// its whole error at every level, and at Detailed every call with how long
// it took and its result.
func (s *Service) logCall(call string, took time.Duration, out any, err error) {
	ms := took.Milliseconds()
	if err != nil {
		s.logf("window: %s failed after %d ms: %v", call, ms, err)
		return
	}
	if !appdata.Detailed() {
		return
	}
	result := "ok"
	if m, ok := out.(map[string]any); ok && m["ok"] == false {
		result = "answered not ok"
	}
	appdata.Detailf("window: %s took %d ms: %s", call, ms, result)
}

// logPanic writes that a call of the window panicked, at every level.
func (s *Service) logPanic(call string, took time.Duration) {
	s.logf("window: %s panicked after %d ms", call, took.Milliseconds())
}

// describeArgs tells the fields of a call's arguments: numbers and
// switches with their values, the shownValues texts when short, lists by
// their length and objects by their field names. "nothing" for none.
func describeArgs(args json.RawMessage) string {
	var m map[string]json.RawMessage
	if json.Unmarshal(args, &m) != nil || len(m) == 0 {
		return "nothing"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, describeField(k, m[k]))
	}
	return strings.Join(parts, ", ")
}

func describeField(k string, v json.RawMessage) string {
	var x any
	if json.Unmarshal(v, &x) != nil {
		return k
	}
	switch x := x.(type) {
	case nil:
		return k + " none"
	case bool, float64:
		return fmt.Sprintf("%s %v", k, x)
	case string:
		if shownValues[k] && len(x) <= 40 && !strings.ContainsAny(x, `\:`) && !strings.Contains(strings.ToLower(x), ".exe") {
			return fmt.Sprintf("%s %q", k, x)
		}
		return k
	case []any:
		return fmt.Sprintf("%s (%d)", k, len(x))
	case map[string]any:
		fields := make([]string, 0, len(x))
		for f := range x {
			fields = append(fields, f)
		}
		slices.Sort(fields)
		return fmt.Sprintf("%s (%s)", k, strings.Join(fields, " "))
	}
	return k
}
