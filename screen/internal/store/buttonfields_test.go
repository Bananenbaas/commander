// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestButtonFieldsAfterDuplicateAndConversion(t *testing.T) {
	b := layout.FileButton{
		Page: 2, Position: 3, Title: "Gear", TitleX: new(0.3), TitleY: new(0.7), TitleOnKey: true,
		TitleSize: "large", Font: "Orbitron", Frame: new(false), HideTitle: true, SymbolSize: new(85),
		TitleColor: new("#FF9A3C"), Color: "#123456", Label: "G",
		Picture: "down.png", PictureText: true, PictureZoom: new(2.5), PictureX: new(0.4), PictureY: new(0.6),
		Action:  []string{"plugin sc eject"},
		Confirm: "hold 500ms", ConfirmOff: []string{"plugin sc eject"},
		Plugin: "sc", PluginValue: "gear", PluginText: new("Gear {value}"),
	}
	pad := layout.PadButtonOf(b)
	p := layout.PadFile{Brightness: new(int64(65)), Buttons: []layout.PadButton{pad}}
	data, err := p.Encode()
	if err != nil {
		t.Fatal(err)
	}
	_, buttons, ok := splitPad(data)
	back, err := layout.DecodePadFile(buttons)
	if !ok || err != nil || !reflect.DeepEqual(back.Buttons, p.Buttons) {
		t.Fatalf("portable DisplayPad settings: %s, %v", buttons, err)
	}
	b.Plugin, b.PluginValue, b.PluginText, b.TitleOnKey = "", "", nil, false
	b.PictureText = false
	b.Picture, b.PictureZoom, b.PictureX, b.PictureY = "", nil, nil, nil
	b.Symbol, b.Mode, b.Action, b.State = "gear.png", "hold", []string{"E"}, "gear"
	b.Confirm, b.ConfirmOff = "", nil
	checkDuplicateFields(t, b, pad)
	kb := layout.ProfileFile{Buttons: []layout.FileButton{b}}
	keys, err := kb.Encode()
	if err != nil {
		t.Fatal(err)
	}
	const kbDir = "devices/kb7/profiles/"
	const padDir = "devices/displaypad/profiles/"
	light := handSC[strings.Index(handSC, "[light]"):strings.Index(handSC, "[stored_light]")]
	dir := wholeFolder(t, map[string]string{
		kbDir + "sc.toml":  light + string(keys),
		padDir + "sc.toml": string(buttons),
		"gear.png":         "symbol", "down.png": "picture",
	})
	_, _, err = DuplicateGame(dir, starCitizen, CopyOpts{})
	if err != nil {
		t.Fatal(err)
	}
	files := snapshot(t, dir)
	pad.ConfirmOff = nil
	kbCopy, err := layout.DecodeProfileFile([]byte(files[kbDir+"star-citizen-copy.toml"]))
	if err != nil || !reflect.DeepEqual(kbCopy.Buttons, []layout.FileButton{b}) {
		t.Errorf("KB7 copy: %+v, %v", kbCopy, err)
	}
	padCopy, err := layout.DecodePadFile([]byte(files[padDir+"star-citizen-copy.toml"]))
	if err != nil || !reflect.DeepEqual(padCopy.Buttons, []layout.PadButton{pad}) {
		t.Errorf("DisplayPad copy: %+v, %v", padCopy, err)
	}
}

func checkDuplicateFields(t *testing.T, kb layout.FileButton, pad layout.PadButton) {
	t.Helper()
	v, other := reflect.ValueOf(kb), reflect.ValueOf(pad)
	for i := range v.NumField() {
		name := v.Type().Field(i).Name
		f := other.FieldByName(name)
		if v.Field(i).IsZero() && (!f.IsValid() || f.IsZero()) {
			t.Fatalf("give %s a test value for duplication", name)
		}
	}
}
