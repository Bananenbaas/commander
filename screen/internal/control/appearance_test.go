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

func filledFileButton() layout.FileButton {
	return layout.FileButton{
		Page: 2, Position: 6, Title: "Gear", TitleX: new(0.5), TitleY: new(0.2), TitleOnKey: true, TitleSize: "large", Font: "Orbitron",
		Frame: new(false), HideTitle: true, SymbolSize: new(95), TitleColor: new("#FF9A3C"),
		Label: "E", Color: "#AABBCC", Symbol: "g.png", Picture: "p.png", PictureText: true, PictureZoom: new(2.5), PictureX: new(0.4), PictureY: new(0.5),
		Action: []string{"plugin sc eject"}, Mode: "hold", State: "gear", ConfirmOff: []string{"plugin sc eject"},
		Plugin: "sc", PluginValue: "gear", PluginText: new("Gear {value}"),
	}
}

func TestButtonFieldsReachTheWindow(t *testing.T) {
	b := filledFileButton()
	checkWindowCopy(t, b)
	b.Mode, b.ConfirmOff, b.Confirm = "", nil, "hold 500ms"
	checkWindowCopy(t, b)
}

func checkWindowCopy(t *testing.T, b layout.FileButton) {
	t.Helper()
	draft, err := fromFile(b)
	if err != nil {
		t.Fatal(err)
	}
	var again buttonJSON
	if err := json.Unmarshal([]byte(js(t, draft)), &again); err != nil {
		t.Fatal(err)
	}
	for _, v := range []reflect.Value{reflect.ValueOf(b), reflect.ValueOf(again)} {
		for i := range v.NumField() {
			name := v.Type().Field(i).Name
			switch name {
			case "Confirm", "ConfirmMs":
				if b.Confirm == "" {
					continue
				}
			case "Mode", "Hold", "ConfirmOff":
				if b.Confirm != "" {
					continue
				}
			}
			if v.Field(i).IsZero() {
				t.Fatalf("give %s.%s a test value", v.Type(), name)
			}
		}
	}
	back, err := toFile(again)
	if err != nil || !reflect.DeepEqual(b, back) {
		t.Errorf("after the window: %+v, %v, want %+v", back, err, b)
	}
}

func TestCopyAndMoveThroughBothDevices(t *testing.T) {
	b := filledFileButton()
	b.Page, b.Position = 1, 3
	b.Symbol, b.Mode, b.Confirm = "", "", "hold 500ms"
	for _, mode := range []string{"copy", "move"} {
		want := b
		want.State = ""
		for _, path := range [][2]string{{devicePad, "kb7"}, {"kb7", devicePad}} {
			draft, err := fromFile(want)
			if err != nil {
				t.Fatal(err)
			}
			source := []buttonJSON{draft}
			before := js(t, source)
			m, err := place(mode, path[0], 1, 3, source, path[1], nil, nil, false, &[2]int{1, 3})
			if err != nil || len(m.target) != 1 {
				t.Fatalf("%s to %s: %+v, %v", mode, path[1], m, err)
			}
			if mode == "move" && len(m.source) != 0 || mode == "copy" && js(t, m.source) != before {
				t.Fatalf("%s left %+v", mode, m.source)
			}
			got, err := toFile(m.target[0])
			if err != nil {
				t.Fatal(err)
			}
			want.ConfirmOff = nil
			if path[1] == devicePad {
				want.Label = ""
				data, err := (layout.PadFile{Buttons: []layout.PadButton{layout.PadButtonOf(got)}}).Encode()
				if err != nil {
					t.Fatal(err)
				}
				pad, err := layout.DecodePadFile(data)
				if err != nil || !reflect.DeepEqual(pad.Buttons, []layout.PadButton{layout.PadButtonOf(want)}) {
					t.Fatalf("%s to DisplayPad: %s, %v", mode, data, err)
				}
				if !reflect.DeepEqual(pad.Buttons[0].File(), want) {
					t.Fatalf("%s changed the saved button: %+v", mode, pad.Buttons[0])
				}
				want = pad.Buttons[0].File()
				continue
			}
			want.Plugin, want.PluginValue, want.PluginText, want.TitleOnKey = "", "", nil, false
			data, err := (layout.ProfileFile{Buttons: []layout.FileButton{got}}).Encode()
			if err != nil {
				t.Fatal(err)
			}
			saved, err := layout.DecodeProfileFile(data)
			if err != nil || !reflect.DeepEqual(saved.Buttons, []layout.FileButton{want}) {
				t.Fatalf("%s to %s: %+v, %v, want %+v", mode, path[1], got, err, want)
			}
			want = saved.Buttons[0]
		}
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
