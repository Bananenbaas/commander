// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

func TestMoveAndCopyTexts(t *testing.T) {
	if copyFullText != "Could not copy the button. That game profile is full." {
		t.Errorf("copy: %q", copyFullText)
	}
	if moveFullText != "Could not move the button. That game profile is full." {
		t.Errorf("move: %q", moveFullText)
	}
	if copyTakenText != "Could not copy the button. That spot already has a button." {
		t.Errorf("copy to a taken place: %q", copyTakenText)
	}
	if moveTakenText != "Could not move the button. That spot already has a button." {
		t.Errorf("move to a taken place: %q", moveTakenText)
	}
	if copyNoStepText != "Could not copy the button. Add at least one step first." {
		t.Errorf("copy without a step: %q", copyNoStepText)
	}
	if moveNoStepText != "Could not move the button. Add at least one step first." {
		t.Errorf("move without a step: %q", moveNoStepText)
	}
}

func twoProfiles(t *testing.T) (*Service, *counts, *int) {
	t.Helper()
	dir := writeFolder(t)
	if err := os.WriteFile(filepath.Join(dir, "sc.toml"), []byte("profile = 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &counts{}
	pads := 0
	d := (&fake{}).deps(dir)
	d.Reload = func() { c.reload++ }
	d.Apply = func() { c.apply++ }
	d.PadReload = func() { pads++ }
	return newService(t, d), c, &pads
}

func js(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func titles(bs []any) []string {
	var out []string
	for _, b := range bs {
		m := b.(map[string]any)
		out = append(out, fmt.Sprintf("%v/%v %v", m["page"], m["position"], m["title"]))
	}
	return out
}

func TestMoveBetweenGameProfiles(t *testing.T) {
	s, c, _ := twoProfiles(t)
	from := profileCall(t, s)
	to := call(t, s, "deviceProfile", `{"device":"kb7","profile":2}`)
	m := call(t, s, "placeButton", js(t, map[string]any{
		"mode": "move", "device": "kb7", "profile": 0, "page": 1, "position": 1,
		"source": from["buttons"], "to": map[string]any{"device": "kb7", "profile": 2},
	}))
	if m["ok"] != true || m["version"] != to["version"] || m["labelDropped"] != false {
		t.Fatalf("placeButton: %v", m)
	}
	if m["page"] != float64(1) || m["position"] != float64(0) {
		t.Errorf("placed at page %v position %v, want 1 and 0", m["page"], m["position"])
	}
	if got := titles(m["source"].([]any)); !reflect.DeepEqual(got, []string{"1/0 Browser"}) {
		t.Errorf("the profile it left: %v", got)
	}
	if got := titles(m["target"].([]any)); !reflect.DeepEqual(got, []string{"1/0 Two"}) {
		t.Errorf("the profile it went to: %v", got)
	}
	if c.apply+c.reload != 0 {
		t.Fatalf("placeButton had Commander act: %+v", *c)
	}

	res := call(t, s, "saveDeviceProfiles", js(t, map[string]any{"sides": []any{
		map[string]any{"device": "kb7", "profile": 0, "version": from["version"], "buttons": m["source"]},
		map[string]any{"device": "kb7", "profile": 2, "version": m["version"], "buttons": m["target"]},
	}}))
	if res["ok"] != true || res["change"] != "apply" || c.apply != 1 || c.reload != 0 {
		t.Fatalf("save: %v, %+v", res, *c)
	}
	vs := res["versions"].([]any)
	from, to = profileCall(t, s), call(t, s, "deviceProfile", `{"device":"kb7","profile":2}`)
	if vs[0] != from["version"] || vs[1] != to["version"] {
		t.Errorf("versions %v, files %v and %v", vs, from["version"], to["version"])
	}
	if got := titles(to["buttons"].([]any)); !reflect.DeepEqual(got, []string{"1/0 Two"}) {
		t.Errorf("saved in the profile it went to: %v", got)
	}
	if got := titles(from["buttons"].([]any)); !reflect.DeepEqual(got, []string{"1/0 Browser"}) {
		t.Errorf("saved in the profile it left: %v", got)
	}
}

func TestCopyToTheDisplayPadDropsTheLabel(t *testing.T) {
	s, c, pads := twoProfiles(t)
	from := profileCall(t, s)
	source := from["buttons"].([]any)
	source[0].(map[string]any)["label"] = "WEB"
	source[0].(map[string]any)["titleX"] = 0.25
	source[0].(map[string]any)["titleY"] = 0.75
	source[0].(map[string]any)["font"] = "Orbitron"
	m := call(t, s, "placeButton", js(t, map[string]any{
		"mode": "copy", "device": "kb7", "profile": 0, "page": 1, "position": 0,
		"source": source, "to": map[string]any{"device": "displaypad", "profile": "desktop"},
	}))
	if m["ok"] != true || m["labelDropped"] != true {
		t.Fatalf("placeButton: %v", m)
	}
	if !reflect.DeepEqual(m["source"], any(source)) {
		t.Errorf("a copy changed the profile it came from: %v", m["source"])
	}
	target := m["target"].([]any)
	b := target[0].(map[string]any)
	if len(target) != 1 || b["label"] != "" || b["title"] != "Browser" || b["page"] != float64(1) || b["position"] != float64(0) ||
		b["titleX"] != 0.25 || b["titleY"] != 0.75 || b["font"] != "Orbitron" {
		t.Fatalf("the copy: %v", target)
	}
	res := call(t, s, "saveDeviceProfiles", js(t, map[string]any{"sides": []any{
		map[string]any{"device": "displaypad", "profile": "desktop", "version": m["version"], "buttons": target},
	}}))
	if res["ok"] != true || *pads != 1 || c.apply+c.reload != 0 {
		t.Fatalf("save: %v, %d DisplayPad reloads, %+v", res, *pads, *c)
	}
	pad, err := layout.LoadPad(s.d.Dir, nil)
	if err != nil || len(pad.Buttons["desktop.toml"]) != 1 || pad.Buttons["desktop.toml"][0].Label != "" {
		t.Fatalf("the DisplayPad's file: %+v, %v", pad, err)
	}

	padNow := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"desktop"}`)
	back := padNow["buttons"].([]any)
	back[0].(map[string]any)["label"] = "PAD"
	m = call(t, s, "placeButton", js(t, map[string]any{
		"mode": "copy", "device": "displaypad", "profile": "desktop", "page": 1, "position": 0,
		"source": back, "to": map[string]any{"device": "kb7", "profile": 0},
	}))
	got := m["target"].([]any)
	if m["ok"] != true || m["labelDropped"] != false || len(got) != 3 || got[2].(map[string]any)["label"] != "PAD" || got[2].(map[string]any)["position"] != float64(2) {
		t.Fatalf("to the KB7: %v", m)
	}
}

func TestPlaceOnAFullGameProfile(t *testing.T) {
	s, c, pads := twoProfiles(t)
	from := profileCall(t, s)
	before := snapshotDir(t, s.d.Dir)
	full := func(places [][2]int) []any {
		var out []any
		for _, p := range places {
			out = append(out, map[string]any{"page": p[0], "position": p[1], "title": "X", "steps": []any{map[string]any{"keys": []any{"A"}}}})
		}
		return out
	}
	for _, c := range []struct {
		mode, device string
		profile      any
		places       [][2]int
		want         string
	}{
		{"copy", "displaypad", "desktop", padPlaces(), "Could not copy the button. That game profile is full."},
		{"move", "displaypad", "desktop", padPlaces(), "Could not move the button. That game profile is full."},
		{"move", "kb7", 2, kb7Places(), "Could not move the button. That game profile is full."},
	} {
		m := call(t, s, "placeButton", js(t, map[string]any{
			"mode": c.mode, "device": "kb7", "profile": 0, "page": 1, "position": 1,
			"source": from["buttons"], "to": map[string]any{"device": c.device, "profile": c.profile},
			"target": map[string]any{"version": "v", "buttons": full(c.places), "states": []string{}},
		}))
		if m["ok"] != false || m["error"] != c.want || m["source"] != nil || m["target"] != nil {
			t.Errorf("%s to a full %s: %v", c.mode, c.device, m)
		}
	}
	if len(kb7Places()) != 35 || len(padPlaces()) != 12 {
		t.Errorf("places: KB7 %d, DisplayPad %d", len(kb7Places()), len(padPlaces()))
	}
	m := call(t, s, "placeButton", js(t, map[string]any{
		"mode": "copy", "device": "kb7", "profile": 0, "page": 1, "position": 1,
		"source": from["buttons"], "to": map[string]any{"device": "kb7", "profile": 2},
		"target": map[string]any{"version": "v", "buttons": full(kb7Places()[:34]), "states": []string{}},
	}))
	if last := m["target"].([]any)[34].(map[string]any); m["ok"] != true || last["page"] != float64(3) || last["position"] != float64(10) {
		t.Errorf("the last place: %v", m["target"])
	}
	if after := snapshotDir(t, s.d.Dir); !reflect.DeepEqual(before, after) || c.apply+c.reload+*pads != 0 {
		t.Errorf("placeButton changed the folder or had Commander act")
	}
}

func TestPlaceAtAChosenPlace(t *testing.T) {
	s, c, pads := twoProfiles(t)
	before := snapshotDir(t, s.d.Dir)
	source := profileCall(t, s)["buttons"].([]any)
	first := source[0].(map[string]any)
	first["frame"], first["hideTitle"], first["symbolSize"], first["titleColor"] = false, true, 85, "#FF9A3C"
	first["label"], first["state"] = "WEB", "gear"
	ask := func(mode, device string, profile any, at map[string]any) string {
		to := map[string]any{"device": device, "profile": profile}
		for k, v := range at {
			to[k] = v
		}
		return js(t, map[string]any{"mode": mode, "device": "kb7", "profile": 0, "page": 1, "position": 0, "source": source, "to": to})
	}
	at := func(page, position int) map[string]any { return map[string]any{"page": page, "position": position} }
	for _, w := range []struct {
		mode, device   string
		profile        any
		page, position int
		left           int
	}{
		{"copy", "kb7", 2, 3, 10, 2},
		{"move", "kb7", 2, 2, 11, 1},
		{"copy", "kb7", 0, 1, 7, 3},
		{"copy", "displaypad", "desktop", 1, 11, 2},
		{"move", "displaypad", "desktop", 1, 0, 1},
	} {
		m := call(t, s, "placeButton", ask(w.mode, w.device, w.profile, at(w.page, w.position)))
		if m["ok"] != true || m["page"] != float64(w.page) || m["position"] != float64(w.position) || len(m["source"].([]any)) != w.left {
			t.Errorf("%s to %s %v: %v", w.mode, w.device, w.profile, m)
			continue
		}
		target := m["target"].([]any)
		b := target[len(target)-1].(map[string]any)
		if b["frame"] != false || b["hideTitle"] != true || b["symbolSize"] != float64(85) || b["titleColor"] != "#FF9A3C" {
			t.Errorf("%s to %s lost a drawing choice: %v", w.mode, w.device, b)
		}
		if b["title"] != "Browser" || b["page"] != float64(w.page) || b["position"] != float64(w.position) || b["state"] != "" {
			t.Errorf("%s to %s %v: %v", w.mode, w.device, w.profile, b)
		}
		if pad := w.device == "displaypad"; (b["label"] == "") != pad || m["labelDropped"] != pad {
			t.Errorf("the label on %s: %v, dropped %v", w.device, b["label"], m["labelDropped"])
		}
	}
	for mode, want := range map[string]string{"copy": copyTakenText, "move": moveTakenText} {
		var args map[string]any
		if err := json.Unmarshal([]byte(ask(mode, "kb7", 2, at(1, 1))), &args); err != nil {
			t.Fatal(err)
		}
		args["target"] = map[string]any{"version": "v", "buttons": source, "states": []string{}}
		if m := call(t, s, "placeButton", js(t, args)); m["ok"] != false || m["error"] != want || m["source"] != nil || m["target"] != nil {
			t.Errorf("%s to a taken place: %v", mode, m)
		}
	}
	for _, w := range []struct {
		device  string
		profile any
		at      map[string]any
		want    string
	}{
		{"kb7", 2, at(3, 11), "there is no place at page 3 position 11"},
		{"kb7", 2, at(4, 0), "there is no place at page 4 position 0"},
		{"kb7", 2, at(1, -1), "there is no place at page 1 position -1"},
		{"displaypad", "desktop", at(1, 12), "there is no place at page 1 position 12"},
		{"displaypad", "desktop", at(2, 0), "there is no place at page 2 position 0"},
		{"kb7", 2, map[string]any{"page": 1}, "page and position go together"},
		{"kb7", 2, map[string]any{"position": 1}, "page and position go together"},
	} {
		_, err := s.Handle(context.Background(), "placeButton", json.RawMessage(ask("copy", w.device, w.profile, w.at)))
		if err == nil || !strings.HasPrefix(err.Error(), "placeButton: ") || !strings.HasSuffix(err.Error(), w.want) {
			t.Errorf("%s at %v: %v", w.device, w.at, err)
		}
	}
	if after := snapshotDir(t, s.d.Dir); !reflect.DeepEqual(before, after) || c.apply+c.reload+*pads != 0 {
		t.Error("placeButton changed the folder or had Commander act")
	}
}

func TestPlaceKeepsOnlyStatesTheTargetHas(t *testing.T) {
	act := "gear"
	source := []buttonJSON{{Page: 1, Position: 0, Title: "Gear", State: "gear", Steps: []stepJSON{{Plugin: &act, Action: "gear"}}}}
	for _, c := range []struct {
		to     string
		states []string
		want   string
	}{
		{"kb7", []string{"gear"}, "gear"},
		{"kb7", nil, ""},
		{devicePad, []string{"gear"}, ""},
	} {
		got, err := place("copy", "kb7", 1, 0, source, c.to, nil, c.states, false, nil)
		if err != nil || got.target[0].State != c.want {
			t.Errorf("to %s with %v: %+v, %v", c.to, c.states, got.target, err)
		}
	}
	valued := []buttonJSON{{Page: 1, Position: 0, Plugin: "sc", PluginValue: "shields", PluginText: "{value}",
		Steps: []stepJSON{{Plugin: &act, Action: "gear"}}}}
	for _, to := range []string{devicePad, "kb7"} {
		got, err := place("copy", devicePad, 1, 0, valued, to, nil, nil, false, nil)
		b := got.target[0]
		if err != nil || len(b.Steps) != 1 || b.Steps[0].Plugin == nil {
			t.Fatalf("to %s: %+v, %v", to, got.target, err)
		}
		if kept := b.Plugin == "sc" && b.PluginValue == "shields" && b.PluginText == "{value}"; kept != (to == devicePad) {
			t.Errorf("to %s: plugin %q %q %q", to, b.Plugin, b.PluginValue, b.PluginText)
		}
	}
	valued[0].PluginText = ""
	for _, to := range []string{devicePad, "kb7"} {
		got, err := place("copy", devicePad, 1, 0, valued, to, nil, nil, false, nil)
		if b := got.target[0]; err != nil || b.Title != "" || b.PluginText != "" || (b.Plugin == "sc") != (to == devicePad) {
			t.Errorf("a value without its text to %s: %+v, %v", to, b, err)
		}
	}
	got, err := place("copy", "kb7", 1, 0, source, "kb7", nil, []string{"gear"}, true, nil)
	if err != nil || len(got.target) != 2 || got.target[1].Position != 1 || !reflect.DeepEqual(got.source, got.target) {
		t.Errorf("a copy within the profile: %+v, %v", got, err)
	}
}

func TestSaveDeviceProfilesErrors(t *testing.T) {
	s, c, pads := twoProfiles(t)
	from := profileCall(t, s)
	to := call(t, s, "deviceProfile", `{"device":"kb7","profile":2}`)
	bad := []any{map[string]any{"page": 1, "position": 0, "color": "red", "steps": []any{map[string]any{"keys": []any{"A"}}}}}
	res := call(t, s, "saveDeviceProfiles", js(t, map[string]any{"sides": []any{
		map[string]any{"device": "kb7", "profile": 0, "version": from["version"], "buttons": from["buttons"]},
		map[string]any{"device": "kb7", "profile": 2, "version": to["version"], "buttons": bad},
	}}))
	if errs, _ := res["errors"].([]any); res["ok"] != false || res["side"] != float64(1) || len(errs) != 1 || errs[0].(map[string]any)["field"] != "color" {
		t.Fatalf("a wrong color: %v", res)
	}
	res = call(t, s, "saveDeviceProfiles", js(t, map[string]any{"sides": []any{
		map[string]any{"device": "kb7", "profile": 2, "version": "0000000000000000", "buttons": []any{}},
	}}))
	if res["ok"] != false || res["changed"] != true {
		t.Fatalf("a stale version: %v", res)
	}
	orig := saveSides
	t.Cleanup(func() { saveSides = orig })
	saveSides = func(string, []store.Side) (store.SidesResult, error) {
		return store.SidesResult{Pad: true}, errors.New("disk full")
	}
	res = call(t, s, "saveDeviceProfiles", js(t, map[string]any{"sides": []any{
		map[string]any{"device": "kb7", "profile": 2, "version": to["version"], "buttons": []any{}},
		map[string]any{"device": "displaypad", "profile": "desktop", "version": "", "buttons": []any{}},
	}}))
	if res["ok"] != false || !strings.Contains(res["error"].(string), "disk full") || c.apply+c.reload+*pads != 0 {
		t.Fatalf("a failed save: %v, %+v, %d", res, *c, *pads)
	}
	saveSides = func(string, []store.Side) (store.SidesResult, error) {
		return store.SidesResult{Result: store.Result{Written: true}, Pad: true}, errors.New("disk full")
	}
	call(t, s, "saveDeviceProfiles", js(t, map[string]any{"sides": []any{
		map[string]any{"device": "kb7", "profile": 2, "version": to["version"], "buttons": []any{}},
		map[string]any{"device": "displaypad", "profile": "desktop", "version": "", "buttons": []any{}},
	}}))
	if c.reload != 1 || *pads != 1 {
		t.Fatalf("after a half-done save: %+v, %d", *c, *pads)
	}
}

func TestASaveThatStopsForANewerChangeReloadsWhatItWrote(t *testing.T) {
	origSides, origKB7, origPad := saveSides, saveButtons, savePadButtons
	t.Cleanup(func() { saveSides, saveButtons, savePadButtons = origSides, origKB7, origPad })
	for _, written := range []bool{false, true} {
		half := store.Result{Written: written}
		saveSides = func(string, []store.Side) (store.SidesResult, error) {
			return store.SidesResult{Result: half, Pad: true}, store.ErrChanged
		}
		saveButtons = func(string, byte, string, []layout.FileButton) (store.Result, error) { return half, store.ErrChanged }
		savePadButtons = func(string, string, string, []layout.PadButton) (store.Result, error) { return half, store.ErrChanged }
		kb7Side := map[string]any{"device": "kb7", "profile": 2, "version": "v", "buttons": []any{}}
		padSide := map[string]any{"device": devicePad, "profile": "desktop", "version": "v", "buttons": []any{}}
		for name, w := range map[string]struct {
			call     string
			args     any
			kb7, pad int
		}{
			"together":             {"saveDeviceProfiles", map[string]any{"sides": []any{kb7Side, padSide}}, 1, 1},
			"the KB7 alone":        {"saveDeviceProfile", kb7Side, 1, 0},
			"the DisplayPad alone": {"saveDeviceProfile", padSide, 0, 1},
		} {
			s, c, pads := twoProfiles(t)
			if res := call(t, s, w.call, js(t, w.args)); res["changed"] != true {
				t.Errorf("%s: %v", name, res)
			}
			if !written {
				w.kb7, w.pad = 0, 0
			}
			if c.reload != w.kb7 || *pads != w.pad {
				t.Errorf("%s, written %v: %d and %d reloads, want %d and %d", name, written, c.reload, *pads, w.kb7, w.pad)
			}
		}
	}
}

func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		m[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTransferNameOnAPicture(t *testing.T) {
	for _, mode := range []string{"copy", "move"} {
		b := buttonJSON{Page: 1, Picture: "media/pictures/sky.png", PictureText: true, Plugin: "flight", PluginValue: "speed", PluginText: "Speed\n{value}", Steps: []stepJSON{{Keys: []string{"A"}}}}
		got, err := place(mode, devicePad, 1, 0, []buttonJSON{b}, deviceKB7, nil, nil, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		if target := got.target[0]; target.Picture != b.Picture || !target.PictureText || target.Title != "Speed" || target.Plugin != "" || target.PluginValue != "" || target.PluginText != "" {
			t.Fatalf("%s: %+v", mode, target)
		}
		b.PluginText = "{value}"
		got, err = place(mode, devicePad, 1, 0, []buttonJSON{b}, deviceKB7, nil, nil, false, nil)
		if err != nil || got.target[0].PictureText || got.target[0].Title != "" {
			t.Fatalf("no name: %+v, %v", got, err)
		}
	}
}

func TestPluginValueOnTheWayToTheKB7(t *testing.T) {
	s, c, _ := twoProfiles(t)
	value := func(title, says string, steps ...any) map[string]any {
		return map[string]any{"page": 1, "position": 3, "title": title, "plugin": "clock", "pluginValue": "time", "pluginText": says, "steps": append([]any{}, steps...)}
	}
	press := map[string]any{"keys": []any{"A"}}
	send := func(mode string, b map[string]any) map[string]any {
		return call(t, s, "placeButton", js(t, map[string]any{
			"mode": mode, "device": "displaypad", "profile": "desktop", "page": 1, "position": 3,
			"source": []any{b}, "to": map[string]any{"device": "kb7", "profile": 2},
		}))
	}
	for _, w := range []struct{ title, says, want string }{
		{"", "Speed\n{value}", "Speed"},
		{"", "Speed: {value} now", "Speed:"},
		{"", "{value} left", ""},
		{"", "", ""},
		{"Mine", "Speed\n{value}", "Mine"},
	} {
		m := send("copy", value(w.title, w.says, press))
		if m["ok"] != true {
			t.Fatalf("%q: %v", w.says, m)
		}
		b := m["target"].([]any)[0].(map[string]any)
		if b["title"] != w.want || b["plugin"] != "" || b["pluginValue"] != "" || b["pluginText"] != "" {
			t.Errorf("%q became %v, want the title %q and no value", w.says, b, w.want)
		}
		res := call(t, s, "saveDeviceProfiles", js(t, map[string]any{"sides": []any{
			map[string]any{"device": "kb7", "profile": 2, "version": m["version"], "buttons": m["target"]},
		}}))
		if res["ok"] != true {
			t.Errorf("%q can't be saved on the KB7: %v", w.says, res)
		}
		call(t, s, "saveDeviceProfile", js(t, map[string]any{"device": "kb7", "profile": 2, "version": res["versions"].([]any)[0], "buttons": []any{}}))
	}
	if c.apply+c.reload == 0 {
		t.Error("nothing was saved")
	}
	for mode, want := range map[string]string{"copy": "Could not copy the button. Add at least one step first.", "move": "Could not move the button. Add at least one step first."} {
		if m := send(mode, value("", "Speed\n{value}")); m["ok"] != false || m["error"] != want || m["target"] != nil {
			t.Errorf("%s without a step: %v", mode, m)
		}
	}
	light := map[string]any{"page": 1, "position": 0, "title": "Gear", "state": "gear", "steps": []any{}}
	m := call(t, s, "placeButton", js(t, map[string]any{
		"mode": "copy", "device": "kb7", "profile": 0, "page": 1, "position": 0,
		"source": []any{light}, "to": map[string]any{"device": "displaypad", "profile": "desktop"},
	}))
	if m["ok"] != false || m["error"] != "Could not copy the button. Add at least one step first." {
		t.Errorf("a button with only a status light: %v", m)
	}
}
