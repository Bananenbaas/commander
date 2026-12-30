// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"strings"
	"testing"
)

func TestTheListsInTheFileAreTheListsInTheCode(t *testing.T) {
	callsHere, eventsHere := map[callName]any{}, map[eventName]any{}
	for name, rule := range calls {
		callsHere[name] = map[string]any{"from": rule.from, "about": rule.about, "within": rule.within.Milliseconds()}
	}
	for name, rule := range events {
		eventsHere[name] = rule.abouts
	}
	here := map[string]any{
		"license": "SPDX-License-Identifier: GPL-2.0-or-later",
		"limits": map[string]any{
			"protocol":   protocol,
			"line":       maxLine,
			"end":        maxEnd,
			"number":     maxNumber,
			"units":      maxUnits,
			"open_calls": maxOpenCalls,
			"presses":    maxPresses,
			"logs":       maxLogs,
			"piece":      maxPiece,
			"pieces":     maxPieces,
			"within":     maxWithin,
			"depth":      maxDepth,
		},
		"calls":        callsHere,
		"events":       eventsHere,
		"codes":        codes,
		"states":       states,
		"reasons":      reasonNames,
		"parts":        partNames,
		"parts_now":    partsNow.names(),
		"parts_wanted": partsWanted.names(),
		"stop":         whys,
		"outcomes":     outcomes,
		"levels":       levels,
		"threads":      threads,
		"access":       accesses,
		"kinds":        kinds,
		"scopes":       scopes,
		"effects":      effectNames,
		"controls":     controls,
	}
	file := fileOfCases(t, "kinds.json")
	if text := asJSON(t, here); !sameJSON(t, []byte(file), text) {
		t.Errorf("kinds.json and the code differ, the code has:\n%s", text)
	}
	if names := asJSON(t, partsOffered.names()); !sameJSON(t, names, asJSON(t, partNames)) {
		t.Errorf("a device can offer %s", names)
	}
}

func TestEveryNameHasAGoodCase(t *testing.T) {
	good := fileOfCases(t, "good.jsonl")
	need := func(key, word string) {
		if !strings.Contains(good, `"`+key+`":"`+word+`"`) {
			t.Errorf("no good case has the %s %s", key, word)
		}
	}
	for name := range calls {
		need("call", string(name))
	}
	for name := range events {
		need("event", string(name))
	}
	for _, name := range partNames {
		need("part", string(name))
	}
	for _, name := range reasonNames {
		need("reason", string(name))
	}
}
