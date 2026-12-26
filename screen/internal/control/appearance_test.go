// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestDraftAppearance(t *testing.T) {
	const draft = `{"page":1,"frame":false,"hideTitle":true,"title":"Gear","symbolSize":85,"titleColor":"#FF9A3C"}`
	var b buttonJSON
	if err := json.Unmarshal([]byte(draft), &b); err != nil {
		t.Fatal(err)
	}
	fb, err := toFile(b)
	if err != nil {
		t.Fatal(err)
	}
	want := layout.FileButton{Page: 1, Title: "Gear", Frame: new(false), HideTitle: true, SymbolSize: new(85), TitleColor: new("#FF9A3C")}
	if !reflect.DeepEqual(fb, want) {
		t.Fatalf("saved %+v", fb)
	}
	again, err := fromFile(fb)
	if err != nil {
		t.Fatal(err)
	}
	defaults, err := fromFile(layout.FileButton{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		b           buttonJSON
		frame, hide bool
		size        any
		ink         string
	}{
		{again, false, true, float64(85), "#FF9A3C"},
		{defaults, true, false, nil, "#FFFFFF"},
	} {
		var m map[string]any
		if err := json.Unmarshal([]byte(js(t, c.b)), &m); err != nil {
			t.Fatal(err)
		}
		size, ok := m["symbolSize"]
		if !ok || size != c.size || m["frame"] != c.frame || m["hideTitle"] != c.hide || m["titleColor"] != c.ink {
			t.Errorf("draft: %v", m)
		}
	}
}

func TestButtonFieldsReachTheWindow(t *testing.T) {
	b := layout.FileButton{
		Page: 2, Position: 6, Title: "Gear", TitleX: new(0.5), TitleY: new(0.2), TitleSize: "large", Font: "Orbitron",
		Frame: new(false), HideTitle: true, SymbolSize: new(95), TitleColor: new("#FF9A3C"),
		Label: "E", Color: "#AABBCC", Symbol: "g.png", Picture: "p.png", PictureZoom: new(2.5), PictureX: new(0.4), PictureY: new(0.5),
		Action: []string{"plugin sc eject"}, Mode: "hold", State: "gear", ConfirmOff: []string{"plugin sc eject"},
		Plugin: "sc", PluginValue: "gear", PluginText: new("Gear {value}"),
	}
	v := reflect.ValueOf(b)
	for i := range v.NumField() {
		if v.Type().Field(i).Name != "Confirm" && v.Field(i).IsZero() {
			t.Fatalf("give %s a test value", v.Type().Field(i).Name)
		}
	}
	draft, err := fromFile(b)
	if err != nil {
		t.Fatal(err)
	}
	var again buttonJSON
	if err := json.Unmarshal([]byte(js(t, draft)), &again); err != nil {
		t.Fatal(err)
	}
	back, err := toFile(again)
	if err != nil || !reflect.DeepEqual(b, back) {
		t.Errorf("after the window: %+v, %v, want %+v", back, err, b)
	}
}

func TestDraftChoicesInBothPreviews(t *testing.T) {
	s, _, _ := twoProfiles(t)
	for _, device := range []string{"kb7", devicePad} {
		for _, large := range []bool{false, true} {
			b := map[string]any{"page": 1, "position": 0, "title": "Gear"}
			preview := func() map[string]any {
				return call(t, s, "renderButton", js(t, map[string]any{"device": device, "large": large, "button": b}))
			}
			old := preview()["png"]
			b["frame"], b["titleColor"] = false, "#FF9A3C"
			free := preview()["png"]
			b["hideTitle"] = true
			b["title"] = "This hidden title can be as long as needed"
			hidden := preview()
			if hidden["cut"] != nil || hidden["png"] == free || free == old {
				t.Errorf("%s, large %v: wrong preview", device, large)
			}
		}
	}
}
