// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func pluginSteps(ids ...string) []stepJSON {
	var out []stepJSON
	for _, id := range ids {
		sc := "sc"
		out = append(out, stepJSON{Plugin: &sc, Action: id})
	}
	return out
}

func holdOff(page, position int, ids ...string) *confirmOffJSON {
	off := &confirmOffJSON{Page: page, Position: position}
	for _, id := range ids {
		off.Actions = append(off.Actions, pluginStepJSON{Plugin: "sc", Action: id})
	}
	return off
}

func TestConfirmOffRoundTrip(t *testing.T) {
	fb := layout.FileButton{Page: 1, Position: 2, Action: []string{"N", "plugin sc eject"}, ConfirmOff: []string{"plugin sc eject"}}
	b, err := fromFile(fb)
	if err != nil {
		t.Fatal(err)
	}
	if want := holdOff(1, 2, "eject"); !reflect.DeepEqual(b.ConfirmOff, want) {
		t.Fatalf("got %+v, want %+v", b.ConfirmOff, want)
	}
	raw, _ := json.Marshal(b)
	if want := `"confirmOff":{"page":1,"position":2,"actions":[{"plugin":"sc","action":"eject"}]}`; !strings.Contains(string(raw), want) {
		t.Errorf("json %s, want %s", raw, want)
	}
	if back, err := toFile(b); err != nil || !reflect.DeepEqual(back, fb) {
		t.Errorf("back %+v, %v, want %+v", back, err, fb)
	}
	plain, _ := fromFile(layout.FileButton{Page: 1, Action: []string{"plugin sc eject"}})
	if raw, _ = json.Marshal(plain); strings.Contains(string(raw), "confirmOff") {
		t.Errorf("a button that says nothing: %s", raw)
	}
	for name, file := range map[string]layout.FileButton{
		"another action":   {Page: 1, Action: []string{"plugin sc destruct"}, ConfirmOff: []string{"plugin sc eject"}},
		"a hold beside it": {Page: 1, Action: []string{"plugin sc eject"}, ConfirmOff: []string{"plugin sc eject"}, Confirm: "hold 2s"},
	} {
		if b, err := fromFile(file); err != nil || b.ConfirmOff != nil {
			t.Errorf("%s: %+v, %v", name, b.ConfirmOff, err)
		}
	}
}

func TestWhatASaveKeepsOfConfirmOff(t *testing.T) {
	at := func(b buttonJSON) buttonJSON { b.Page, b.Position = 1, 2; return b }
	for name, tt := range map[string]struct {
		b    buttonJSON
		want []string
	}{
		"its own":              {at(buttonJSON{Steps: pluginSteps("eject"), ConfirmOff: holdOff(1, 2, "eject")}), []string{"plugin sc eject"}},
		"twice":                {at(buttonJSON{Steps: pluginSteps("eject"), ConfirmOff: holdOff(1, 2, "eject", "eject")}), []string{"plugin sc eject"}},
		"nothing said":         {at(buttonJSON{Steps: pluginSteps("eject")}), nil},
		"another action":       {at(buttonJSON{Steps: pluginSteps("destruct"), ConfirmOff: holdOff(1, 2, "eject")}), nil},
		"one that is left":     {at(buttonJSON{Steps: pluginSteps("exit"), ConfirmOff: holdOff(1, 2, "eject", "exit")}), []string{"plugin sc exit"}},
		"on another place":     {at(buttonJSON{Steps: pluginSteps("eject"), ConfirmOff: holdOff(1, 3, "eject")}), nil},
		"on another page":      {at(buttonJSON{Steps: pluginSteps("eject"), ConfirmOff: holdOff(2, 2, "eject")}), nil},
		"with a hold set too":  {at(buttonJSON{Steps: pluginSteps("eject"), ConfirmOff: holdOff(1, 2, "eject"), ConfirmMs: 2000}), nil},
		"a name that is wrong": {at(buttonJSON{Steps: pluginSteps("eject"), ConfirmOff: holdOff(1, 2, "../eject")}), nil},
	} {
		if fb, err := toFile(tt.b); err != nil || !slices.Equal(fb.ConfirmOff, tt.want) {
			t.Errorf("%s: %q, %v, want %q", name, fb.ConfirmOff, err, tt.want)
		}
	}
}

func TestAPlacedButtonAsksToHoldAgain(t *testing.T) {
	source := []buttonJSON{{Page: 1, Position: 0, Steps: pluginSteps("eject"), ConfirmOff: holdOff(1, 0, "eject")}}
	for _, tt := range []struct {
		mode, from, to string
		same           bool
	}{
		{"copy", "kb7", "kb7", true}, {"copy", "kb7", "kb7", false}, {"move", "kb7", "kb7", false},
		{"copy", "displaypad", "displaypad", true}, {"copy", "displaypad", "kb7", false}, {"move", "kb7", "displaypad", false},
	} {
		got, err := place(tt.mode, tt.from, 1, 0, source, tt.to, nil, nil, tt.same, nil)
		if err != nil {
			t.Fatal(err)
		}
		if last := got.target[len(got.target)-1]; last.ConfirmOff != nil || len(last.Steps) != 1 {
			t.Errorf("%+v: the placed button is %+v", tt, last)
		}
		if tt.mode == "copy" && !reflect.DeepEqual(got.source[0].ConfirmOff, holdOff(1, 0, "eject")) {
			t.Errorf("%+v: the button that was copied lost its choice", tt)
		}
	}
}

func TestSavingWithTheHoldSwitchedOff(t *testing.T) {
	s, _, _ := twoProfiles(t)
	button := `{"page":1,"position":0,"title":"Eject","color":"#FF0000","steps":[{"plugin":"sc","action":"eject"}],"confirmOff":{"page":1,"position":0,"actions":[{"plugin":"sc","action":"eject"}]}}`
	const line = `confirm_off = ["plugin sc eject"]`
	pad := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"desktop"}`)
	m := call(t, s, "saveDeviceProfile", `{"device":"displaypad","profile":"desktop","version":"`+pad["version"].(string)+`","buttons":[`+button+`]}`)
	if m["ok"] != true {
		t.Fatalf("saving the DisplayPad: %v", m)
	}
	data, err := os.ReadFile(filepath.Join(s.d.Dir, filepath.FromSlash(layout.PadProfilesFolder), "desktop.toml"))
	if err != nil || !strings.Contains(string(data), line) {
		t.Errorf("the DisplayPad's file, %v:\n%s", err, data)
	}
	kb7 := profileCall(t, s)
	m = call(t, s, "saveDeviceProfile", `{"device":"kb7","profile":0,"version":"`+kb7["version"].(string)+`","buttons":[`+button+`]}`)
	if m["ok"] != true {
		t.Fatalf("saving the KB7: %v", m)
	}
	b := profileCall(t, s)["buttons"].([]any)[0].(map[string]any)
	if want := map[string]any{"page": 1.0, "position": 0.0, "actions": []any{map[string]any{"plugin": "sc", "action": "eject"}}}; !reflect.DeepEqual(b["confirmOff"], want) {
		t.Errorf("read back %v, want %v", b["confirmOff"], want)
	}
}
