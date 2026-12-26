// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

const tooLong = "This text doesn't fit on the button. Shorten it."

func TestLongNamesOnTheWayToAnotherDevice(t *testing.T) {
	s, _, _ := twoProfiles(t)
	press := []any{map[string]any{"keys": []any{"A"}}}
	for _, w := range []struct {
		says, title, size, font, want string
	}{
		{says: "Speed\n{value}", want: "Speed"},
		{says: "Altitude above ground\n{value}", want: "Altitude above ground"},
		{says: "Incoming missile warning\n{value}", want: "Incoming missile"},
		{says: "Speed, or time left in quantum\n{value}", want: "Speed, or time left in"},
		{says: "Plugin connection to the game\n{value}", size: "large", want: "Plugin connection to"},
		{says: "Incoming missile warning\n{value}", font: "Orbitron", want: "Incoming"},
		{says: "Pneumonoultramicroscopicsilicovolcanoconiosis\n{value}", want: "Pneumonoultramicros"},
		{title: strings.Repeat("Long words ", 5), want: "Long words Long"},
	} {
		for _, place := range []any{nil, 0.5} {
			for mode, to := range map[string]map[string]any{"copy": {"device": "kb7", "profile": 2}, "move": {"device": "kb7", "profile": 2, "page": 2, "position": 5}} {
				b := map[string]any{"page": 1, "position": 3, "title": w.title, "titleX": place, "titleY": place, "titleSize": w.size, "font": w.font, "steps": press}
				if w.says != "" {
					b["plugin"], b["pluginValue"], b["pluginText"] = "clock", "time", w.says
				}
				m := call(t, s, "placeButton", js(t, map[string]any{"mode": mode, "device": "displaypad", "profile": "desktop", "page": 1, "position": 3, "source": []any{b}, "to": to}))
				if m["ok"] != true {
					t.Fatalf("%s %q: %v", mode, w.says, m)
				}
				if got := m["target"].([]any)[0].(map[string]any)["title"]; got != w.want {
					t.Errorf("%s %q became %q, want %q", mode, w.says+w.title, got, w.want)
				}
				if cut := w.want != strings.TrimSuffix(w.says+w.title, "\n{value}"); m["titleCut"] != cut {
					t.Errorf("%s %q: shortened %v, want %v", mode, w.says+w.title, m["titleCut"], cut)
				}
				res := call(t, s, "saveDeviceProfiles", js(t, map[string]any{"sides": []any{
					map[string]any{"device": "kb7", "profile": 2, "version": m["version"], "buttons": m["target"]},
				}}))
				if res["ok"] != true {
					t.Errorf("%s %q can't be saved on the KB7: %v", mode, w.says, res)
					continue
				}
				call(t, s, "saveDeviceProfile", js(t, map[string]any{"device": "kb7", "profile": 2, "version": res["versions"].([]any)[0], "buttons": []any{}}))
			}
		}
	}
}

func TestTextThatStaysAsItIs(t *testing.T) {
	s, _, _ := twoProfiles(t)
	long := strings.Repeat("Long words ", 5)
	press := []any{map[string]any{"keys": []any{"A"}}}
	for name, w := range map[string]struct{ device, title, picture, want string }{
		"under a picture":              {"kb7", long, "media/pictures/x.png", long},
		"in the same game profile":     {"displaypad", long, "", long},
		"a text that fits on its line": {"kb7", " Gear ", "", " Gear "},
	} {
		profile := any(2)
		if w.device == devicePad {
			profile = "desktop"
		}
		m := call(t, s, "placeButton", js(t, map[string]any{"mode": "copy", "device": "displaypad", "profile": "desktop", "page": 1, "position": 3,
			"source": []any{map[string]any{"page": 1, "position": 3, "title": w.title, "picture": w.picture, "steps": press}}, "to": map[string]any{"device": w.device, "profile": profile}}))
		target := m["target"].([]any)
		if got := target[len(target)-1].(map[string]any)["title"]; got != w.want {
			t.Errorf("%s: %q, want %q", name, got, w.want)
		}
		if m["titleCut"] != false {
			t.Errorf("%s: it counts as shortened: %v", name, m["titleCut"])
		}
	}
}

func TestStatusLightLeftBehind(t *testing.T) {
	s, _, _ := twoProfiles(t)
	source := []any{map[string]any{"page": 1, "position": 0, "title": "Gear", "state": "gear", "steps": []any{map[string]any{"keys": []any{"A"}}}}}
	for name, w := range map[string]struct {
		device  string
		profile any
		states  []string
		left    string
	}{
		"to the DisplayPad":         {devicePad, "desktop", []string{}, "gear"},
		"to a profile without it":   {"kb7", 2, []string{"radio"}, "gear"},
		"to a profile that has it":  {"kb7", 2, []string{"radio", "gear"}, ""},
		"copied in its own profile": {"kb7", 0, []string{"gear"}, ""},
	} {
		m := call(t, s, "placeButton", js(t, map[string]any{"mode": "copy", "device": "kb7", "profile": 0, "page": 1, "position": 0, "source": source,
			"to": map[string]any{"device": w.device, "profile": w.profile}, "target": map[string]any{"version": "v", "buttons": map[bool][]any{true: source, false: {}}[w.profile == 0], "states": w.states}}))
		if m["ok"] != true || m["lightDropped"] != w.left {
			t.Errorf("%s: %v, want the light %q", name, m, w.left)
		}
	}
}

func TestTitleTooLongOnBothDevices(t *testing.T) {
	s, _, _ := twoProfiles(t)
	button := []any{map[string]any{"page": 1, "position": 4, "title": "Toggle landing gear lights and indicators", "steps": []any{map[string]any{"keys": []any{"N"}}}}}
	want := []any{map[string]any{"page": 1.0, "position": 4.0, "field": "title", "step": -1.0, "message": tooLong}}
	for device, profile := range map[string]any{"kb7": 2, devicePad: "desktop"} {
		side := call(t, s, "deviceProfile", js(t, map[string]any{"device": device, "profile": profile}))
		side["buttons"] = button
		for name, args := range map[string]any{"saveDeviceProfile": side, "saveDeviceProfiles": map[string]any{"sides": []any{side}}} {
			if res := call(t, s, name, js(t, args)); res["ok"] != false || !reflect.DeepEqual(res["errors"], any(want)) {
				t.Errorf("%s, %s: %v", device, name, res)
			}
		}
	}
}

func TestLargePictureOfATextThatDoesNotFit(t *testing.T) {
	s, _, _ := twoProfiles(t)
	for _, device := range []string{"kb7", devicePad} {
		ask := func(title string, large bool) string {
			return js(t, map[string]any{"device": device, "large": large, "button": map[string]any{"page": 1, "position": 0, "title": title, "color": "#00AAFF"}})
		}
		fits := call(t, s, "fitTitle", js(t, map[string]any{"device": device, "title": "Toggle landing gear lights and indicators"}))["title"].(string)
		m := call(t, s, "renderButton", ask("Toggle landing gear lights and indicators", true))
		if m["cut"] != true || m["png"] != call(t, s, "renderButton", ask(fits, true))["png"] {
			t.Errorf("%s: a text that is too long isn't drawn as far as it fits: cut %v", device, m["cut"])
		}
		if m := call(t, s, "renderButton", ask("Gear", true)); m["cut"] != nil {
			t.Errorf("%s: a text that fits counts as cut", device)
		}
		_, err := s.Handle(context.Background(), "renderButton", json.RawMessage(ask("Toggle landing gear lights and indicators", false)))
		if err == nil || err.Error() != "renderButton: this text doesn't fit on the button" {
			t.Errorf("%s: the small picture: %v", device, err)
		}
	}
}

func TestLargePictureOfAValueThatDoesNotFit(t *testing.T) {
	s, p := pluginService(t)
	args := `{"device":"displaypad","large":true,"button":{"page":1,"position":0,"plugin":"sc","pluginValue":"shields","pluginText":"{value}"}}`
	for _, cut := range []bool{true, false} {
		p.cuts = cut
		if m := call(t, s, "renderButton", args); (m["cut"] == true) != cut {
			t.Errorf("cut %v, want %v", m["cut"], cut)
		}
	}
}

func movedTitle(t *testing.T, s *Service, mode string, to map[string]any, button map[string]any) (title string, cut any) {
	t.Helper()
	button["page"], button["position"] = 1, 3
	button["steps"] = []any{map[string]any{"keys": []any{"A"}}}
	m := call(t, s, "placeButton", js(t, map[string]any{"mode": mode, "device": devicePad, "profile": "desktop", "page": 1, "position": 3, "source": []any{button},
		"to": to, "target": map[string]any{"version": "v", "buttons": []any{}, "states": []string{}}}))
	if m["ok"] != true {
		t.Fatalf("placeButton: %v", m)
	}
	return m["target"].([]any)[0].(map[string]any)["title"].(string), m["titleCut"]
}

func TestATitleLosesLettersOnlyInSight(t *testing.T) {
	s, _, _ := twoProfiles(t)
	long := strings.Repeat("Long words ", 5)
	pad, keyboard := map[string]any{"device": devicePad, "profile": "profiles/sc.toml"}, map[string]any{"device": "kb7", "profile": 2}
	for name, w := range map[string]struct {
		to     map[string]any
		button map[string]any
		want   string
		cut    bool
	}{
		"under a value":             {pad, map[string]any{"title": long, "plugin": "clock", "pluginValue": "time"}, long, false},
		"under a picture":           {pad, map[string]any{"title": long, "picture": "media/pictures/x.png"}, long, false},
		"a text that fits":          {pad, map[string]any{"title": "Gear"}, "Gear", false},
		"a text that doesn't fit":   {pad, map[string]any{"title": long}, "Long words", true},
		"no longer under a value":   {keyboard, map[string]any{"title": long, "plugin": "clock", "pluginValue": "time"}, "Long words Long", true},
		"the name before a value":   {keyboard, map[string]any{"plugin": "clock", "pluginValue": "time", "pluginText": "Incoming missile warning\n{value}"}, "Incoming missile", true},
		"a short name before value": {keyboard, map[string]any{"plugin": "clock", "pluginValue": "time", "pluginText": "Speed\n{value}"}, "Speed", false},
	} {
		for _, mode := range []string{"move", "copy"} {
			if got, cut := movedTitle(t, s, mode, w.to, w.button); got != w.want || cut != w.cut {
				t.Errorf("%s, %s: %q, cut %v; want %q, %v", name, mode, got, cut, w.want, w.cut)
			}
		}
	}
}

func TestPreviewSaysWhereTheTextStands(t *testing.T) {
	s, _, _ := twoProfiles(t)
	ask := func(device string, more map[string]any) any {
		b := map[string]any{"page": 1, "position": 0, "title": "Gear"}
		for key, v := range more {
			b[key] = v
		}
		return call(t, s, "renderButton", js(t, map[string]any{"device": device, "large": true, "button": b}))["text"]
	}
	for name, c := range map[string]struct {
		device string
		more   map[string]any
		want   any
	}{
		"in its own place": {devicePad, nil, map[string]any{"x": 0.5, "y": 0.5}},
		"moved on the key": {devicePad, map[string]any{"titleX": 0.4, "titleY": 0.6, "titleOnKey": true}, map[string]any{"x": 0.4, "y": 0.6}},
		"cut to fit":       {devicePad, map[string]any{"title": strings.Repeat("Long words ", 5)}, map[string]any{"x": 0.5, "y": 0.44}},
		"hidden":           {devicePad, map[string]any{"hideTitle": true}, nil},
		"on the KB7":       {deviceKB7, nil, nil},
	} {
		got := ask(c.device, c.more)
		at, ok := got.(map[string]any)
		want, is := c.want.(map[string]any)
		if ok != is || ok && (math.Abs(at["x"].(float64)-want["x"].(float64)) > 0.02 || math.Abs(at["y"].(float64)-want["y"].(float64)) > 0.02) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestTextMovedOnAKeyIsMeasuredThere(t *testing.T) {
	s, _, _ := twoProfiles(t)
	const title = "Countermeasures"
	fits := func(onKey bool) any {
		return call(t, s, "fitTitle", js(t, map[string]any{"device": devicePad, "title": title, "symbol": "x.png", "titleX": 0.4, "titleY": 0.4, "titleOnKey": onKey}))["title"]
	}
	if got := fits(false); got != title {
		t.Errorf("the earlier drawing leaves %q", got)
	}
	if got := fits(true); got == title {
		t.Error("on the key it fits as a whole")
	}
	button := map[string]any{"title": title, "titleX": 0.4, "titleY": 0.4, "titleOnKey": true}
	if got, cut := movedTitle(t, s, "move", map[string]any{"device": devicePad, "profile": "profiles/sc.toml"}, button); got == title || cut != true {
		t.Errorf("moved to another game profile it is %q, cut %v", got, cut)
	}
}

func TestATitleAtAPlaceIsMeasuredThere(t *testing.T) {
	s, _, _ := twoProfiles(t)
	title := "Speed\n" + strings.Repeat("W", 10)
	draws := func(title string, x any) bool {
		_, err := s.Handle(t.Context(), "renderButton", []byte(js(t, map[string]any{"device": devicePad, "button": map[string]any{"page": 1, "position": 0, "title": title, "titleX": x, "titleY": x}})))
		return err == nil
	}
	if draws(title, nil) || draws(title, 0.5) {
		t.Fatal("a long value overflows the square at both default positions")
	}
	for name, got := range map[string]string{
		"fitTitle": call(t, s, "fitTitle", js(t, map[string]any{"device": devicePad, "title": title, "titleX": 0.5, "titleY": 0.5}))["title"].(string),
		"a move": func() string {
			got, _ := movedTitle(t, s, "move", map[string]any{"device": devicePad, "profile": "profiles/sc.toml"}, map[string]any{"title": title, "titleX": 0.5, "titleY": 0.5})
			return got
		}(),
	} {
		if !strings.HasPrefix(title, got) || len(got) <= len("Speed\n") || !draws(got, 0.5) {
			t.Errorf("%s leaves %q, which can't be drawn there", name, got)
		}
	}
	if got := call(t, s, "fitTitle", js(t, map[string]any{"device": devicePad, "title": title}))["title"]; got == title || !draws(got.(string), nil) {
		t.Errorf("in its usual place %q is left", got)
	}
}
