// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type sending struct {
	mode, from, to string
	source, target []buttonJSON
	group          []int
	states         []string
	spots          []int
	replace        bool
}

func (c sending) ask(t *testing.T, s *Service) map[string]any {
	t.Helper()
	var group []map[string]int
	for _, b := range c.source {
		for _, at := range c.group {
			if b.Page == 1 && b.Position == at {
				group = append(group, map[string]int{"page": 1, "position": at})
			}
		}
	}
	columns := 3
	if c.to == devicePad {
		columns = 6
	}
	to := map[string]any{"device": c.to, "profile": 2, "columns": columns}
	if c.spots != nil {
		to["page"], to["positions"] = 1, c.spots
	}
	return call(t, s, "placeButton", js(t, map[string]any{
		"mode": c.mode, "device": c.from, "profile": 0, "source": c.source, "group": group, "replace": c.replace,
		"to": to, "target": map[string]any{"version": "v", "buttons": c.target, "states": c.states},
	}))
}

func pressing(position int, title string) buttonJSON {
	return buttonJSON{Page: 1, Position: position, Title: title, Steps: []stepJSON{{Keys: []string{"A"}}}}
}

func onSpots(page int, spots ...int) []buttonJSON {
	var out []buttonJSON
	for _, at := range spots {
		b := pressing(at, fmt.Sprint("T", at))
		b.Page = page
		out = append(out, b)
	}
	return out
}

func listed(v any) string {
	if v == nil {
		return "nil"
	}
	return strings.Join(titles(v.([]any)), ", ")
}

func TestSeveralGoTogether(t *testing.T) {
	s, _, _ := twoProfiles(t)
	source := []buttonJSON{pressing(0, "One"), pressing(1, "Stay"), pressing(2, "Two")}
	for mode, left := range map[string]string{"move": "1/1 Stay", "copy": "1/0 One, 1/1 Stay, 1/2 Two"} {
		m := sending{mode: mode, from: "kb7", to: "kb7", source: source, group: []int{0, 2}, target: onSpots(1, 4), spots: []int{5, 7}}.ask(t, s)
		if m["ok"] != true {
			t.Fatalf("%s: %v", mode, m)
		}
		if got := listed(m["source"]); got != left {
			t.Errorf("%s leaves %q, want %q", mode, got, left)
		}
		if got := listed(m["target"]); got != "1/4 T4, 1/5 One, 1/7 Two" {
			t.Errorf("%s arrives as %q", mode, got)
		}
		if m["version"] != "v" || m["page"] != float64(1) || m["position"] != float64(5) || m["skipped"] != float64(0) {
			t.Errorf("%s answers %v", mode, m)
		}
	}
}

func TestSeveralLeaveBehindWhatTheOtherSideHasNot(t *testing.T) {
	s, _, _ := twoProfiles(t)
	one, two := pressing(0, "One"), pressing(1, "Two")
	one.Label, one.State, one.ConfirmOff = "A", "gear", &confirmOffJSON{Page: 1, Position: 0}
	two.Label, two.State, two.ConfirmOff = "B", "speed", &confirmOffJSON{Page: 1, Position: 1}
	ask := func(to string) (target, arrivals []any) {
		m := sending{mode: "copy", from: "kb7", to: to, source: []buttonJSON{one, two}, group: []int{0, 1}, states: []string{"gear"}}.ask(t, s)
		if m["ok"] != true {
			t.Fatalf("to %s: %v", to, m)
		}
		return m["target"].([]any), m["arrivals"].([]any)
	}
	for to, want := range map[string]struct {
		labels, lights [2]string
		dropped        bool
	}{
		devicePad: {[2]string{"", ""}, [2]string{"", ""}, true},
		"kb7":     {[2]string{"A", "B"}, [2]string{"gear", ""}, false},
	} {
		target, arrivals := ask(to)
		for i := range 2 {
			b, a := target[i].(map[string]any), arrivals[i].(map[string]any)
			if b["label"] != want.labels[i] || b["state"] != want.lights[i] || b["confirmOff"] != nil {
				t.Errorf("button %d on %s: %v", i, to, b)
			}
			light := ""
			if want.lights[i] == "" {
				light = []string{"gear", "speed"}[i]
			}
			if a["labelDropped"] != want.dropped || a["lightDropped"] != light || a["position"] != float64(i) {
				t.Errorf("arrival %d on %s: %v", i, to, a)
			}
		}
	}
}

func TestValueWithoutAStepStaysOfSeveral(t *testing.T) {
	s, _, _ := twoProfiles(t)
	one, value, two := pressing(0, ""), pressing(1, ""), pressing(2, "Own")
	value.Steps = nil
	for _, b := range []*buttonJSON{&one, &value, &two} {
		b.Plugin, b.PluginValue, b.PluginText = "sc", "speed", "Speed {value}"
	}
	c := sending{mode: "move", from: devicePad, to: "kb7", source: []buttonJSON{one, value, two}, group: []int{0, 1, 2}, spots: []int{3, 4}}
	m := c.ask(t, s)
	if m["ok"] != true || m["skipped"] != float64(1) {
		t.Fatalf("the value alone stopped the others: %v", m)
	}
	left := m["source"].([]any)
	if len(left) != 1 || left[0].(map[string]any)["position"] != float64(1) || left[0].(map[string]any)["plugin"] != "sc" {
		t.Errorf("what stays: %v", left)
	}
	if got := listed(m["target"]); got != "1/3 Speed, 1/4 Own" {
		t.Errorf("what arrives: %q", got)
	}
	for _, one := range m["target"].([]any) {
		b := one.(map[string]any)
		if b["plugin"] != "" || b["pluginValue"] != "" || b["pluginText"] != "" {
			t.Errorf("a value arrived: %v", b)
		}
	}
	c.to, c.spots = devicePad, []int{3, 4, 5}
	if m = c.ask(t, s); m["ok"] != true || m["skipped"] != float64(0) || len(m["target"].([]any)) != 3 {
		t.Errorf("a device with values: %v", m)
	}
	c.to, c.spots, c.group = "kb7", nil, []int{1}
	if m = c.ask(t, s); m["ok"] != false || m["why"] != "step" {
		t.Errorf("only values: %v", m)
	}
}

func TestSeveralOrNone(t *testing.T) {
	s, _, _ := twoProfiles(t)
	first := pressing(0, "One")
	light, empty, outside := pressing(1, "Lamp"), pressing(1, "Bare"), pressing(1, "Photo")
	light.Steps, light.State = nil, "missing"
	empty.Steps = nil
	outside.Picture = "../outside.png"
	for name, c := range map[string]struct {
		second buttonJSON
		spots  []int
		want   map[string]any
	}{
		"a light it doesn't have":  {light, []int{5, 6}, map[string]any{"ok": false, "why": "step", "name": "Lamp"}},
		"nothing to do":            {empty, []int{5, 6}, map[string]any{"ok": false, "why": "step", "name": "Bare"}},
		"a file outside":           {outside, []int{5, 6}, map[string]any{"ok": false, "why": "file"}},
		"a spot that is taken":     {pressing(1, "Two"), []int{5, 7}, map[string]any{"ok": false, "why": "taken"}},
		"one spot for two buttons": {pressing(1, "Two"), []int{5, 5}, map[string]any{"ok": false, "why": "taken"}},
	} {
		for _, mode := range []string{"move", "copy"} {
			m := sending{mode: mode, from: "kb7", to: "kb7", source: []buttonJSON{first, c.second}, group: []int{0, 1}, target: onSpots(1, 7), spots: c.spots}.ask(t, s)
			says, _ := m["says"].(string)
			delete(m, "says")
			if !reflect.DeepEqual(m, c.want) || (says != "") != (c.want["why"] == "file") {
				t.Errorf("%s, %s: %v %q", name, mode, m, says)
			}
		}
	}
}

func TestFirstPageWithRoomForSeveral(t *testing.T) {
	s, _, _ := twoProfiles(t)
	full := func(page, most int, free ...int) []buttonJSON {
		var spots []int
		for at := range most {
			if !slices.Contains(free, at) {
				spots = append(spots, at)
			}
		}
		return onSpots(page, spots...)
	}
	three := onSpots(1, 0, 1, 4)
	for name, c := range map[string]struct {
		to     string
		target []buttonJSON
		page   int
		spots  []int
		why    string
		room   int
	}{
		"the same spots":                    {"kb7", nil, 1, []int{0, 1, 4}, "", 0},
		"the same shape, one row down":      {"kb7", onSpots(1, 0, 1, 2), 1, []int{3, 4, 7}, "", 0},
		"the empty spots":                   {"kb7", onSpots(1, 1), 1, []int{0, 2, 3}, "", 0},
		"the empty spots from its own on":   {"kb7", full(1, 12, 0, 3, 8), 1, []int{0, 3, 8}, "", 0},
		"the next page":                     {"kb7", full(1, 12, 5, 9), 2, []int{0, 1, 4}, "", 0},
		"the last page, without its last":   {"kb7", append(full(1, 12), append(full(2, 12), full(3, 11, 0, 1, 2)...)...), 3, []int{0, 1, 2}, "", 0},
		"no page with enough":               {"kb7", append(full(1, 12, 5, 9), append(full(2, 12, 3), full(3, 11, 2)...)...), 0, nil, "room", 4},
		"no spot at all":                    {"kb7", append(full(1, 12), append(full(2, 12), full(3, 11)...)...), 0, nil, "full", 0},
		"too few on a device with one page": {devicePad, full(1, 12, 5, 9), 0, nil, "room", 2},
	} {
		m := sending{mode: "move", from: "kb7", to: c.to, source: three, group: []int{0, 1, 4}, target: c.target}.ask(t, s)
		if c.why != "" {
			if m["ok"] != false || m["why"] != c.why || c.room > 0 && m["room"] != float64(c.room) || m["target"] != nil {
				t.Errorf("%s: %v", name, m)
			}
			continue
		}
		if m["ok"] != true {
			t.Errorf("%s: %v", name, m)
			continue
		}
		var got []int
		for _, a := range m["arrivals"].([]any) {
			got = append(got, int(a.(map[string]any)["position"].(float64)))
		}
		if m["page"] != float64(c.page) || !reflect.DeepEqual(got, c.spots) {
			t.Errorf("%s: page %v, spots %v", name, m["page"], got)
		}
	}
}

func TestPasteOverOneButton(t *testing.T) {
	s, _, _ := twoProfiles(t)
	c := sending{mode: "copy", from: "kb7", to: "kb7", source: onSpots(1, 0), group: []int{0}, target: onSpots(1, 4, 5), spots: []int{4}}
	if m := c.ask(t, s); m["why"] != "taken" {
		t.Errorf("a taken spot: %v", m)
	}
	c.replace = true
	if m := c.ask(t, s); listed(m["target"]) != "1/5 T5, 1/4 T0" {
		t.Errorf("over the button: %v", m)
	}
}

func TestSelectionThatIsNotRight(t *testing.T) {
	s, _, _ := twoProfiles(t)
	at := func(page, position int) map[string]int { return map[string]int{"page": page, "position": position} }
	for name, c := range map[string]struct {
		group []map[string]int
		spots []int
	}{
		"none":             {[]map[string]int{}, []int{}},
		"twice the same":   {[]map[string]int{at(1, 0), at(1, 0)}, []int{4, 5}},
		"on two pages":     {[]map[string]int{at(1, 0), at(2, 0)}, []int{4, 5}},
		"no button":        {[]map[string]int{at(1, 0), at(1, 9)}, []int{4, 5}},
		"too few spots":    {[]map[string]int{at(1, 0), at(1, 1)}, []int{4}},
		"outside the page": {[]map[string]int{at(1, 0), at(1, 1)}, []int{4, 12}},
	} {
		_, err := s.placeButton([]byte(js(t, map[string]any{
			"mode": "move", "device": "kb7", "profile": 0, "source": append(onSpots(1, 0, 1), onSpots(2, 0)...), "group": c.group,
			"to":     map[string]any{"device": "kb7", "profile": 2, "page": 1, "positions": c.spots},
			"target": map[string]any{"buttons": []any{}, "states": []string{}},
		})))
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
