// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"image"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func TestButtonFieldCopies(t *testing.T) {
	var b FileButton
	v := reflect.ValueOf(&b).Elem()
	for i := range v.NumField() {
		field := v.Field(i)
		switch field.Addr().Interface().(type) {
		case *int:
			field.SetInt(1)
		case *string:
			field.SetString("a")
		case *[]string:
			field.Set(reflect.ValueOf([]string{"A"}))
		case **float64:
			field.Set(reflect.ValueOf(new(0.5)))
		case **string:
			field.Set(reflect.ValueOf(new("#105abc")))
		case **int:
			field.Set(reflect.ValueOf(new(85)))
		case **bool:
			field.Set(reflect.ValueOf(new(false)))
		case *bool:
			field.SetBool(true)
		default:
			t.Fatalf("give %s a test value", v.Type().Field(i).Name)
		}
	}
	pad := PadButtonOf(b)
	if reflect.TypeOf(pad).NumField() != v.NumField()-2 {
		t.Fatal("check the DisplayPad fields against FileButton without Page and State")
	}
	got := pad.File()
	got.State = b.State
	if !reflect.DeepEqual(got, b) {
		t.Errorf("after the DisplayPad: %+v, want %+v", got, b)
	}
	raw := reflect.ValueOf(rawOf(b))
	if raw.NumField() != v.NumField() {
		t.Fatal("check rawButton against FileButton")
	}
	for i := range v.NumField() {
		name := v.Type().Field(i).Name
		got := raw.FieldByName(name)
		if name == "Page" || name == "Position" {
			got = got.Elem()
		}
		if !got.IsValid() || !reflect.DeepEqual(got.Interface(), v.Field(i).Interface()) {
			t.Errorf("rawOf lost %s", name)
		}
	}
	checkButtonFiles(t, b, pad)
	copy := HoldingAgain([]FileButton{b})
	b.ConfirmOff = nil
	if !reflect.DeepEqual(copy, []FileButton{b}) {
		t.Errorf("duplicate: %+v, want %+v", copy, b)
	}
}

func checkButtonFiles(t *testing.T, b FileButton, pad PadButton) {
	t.Helper()
	f := File{Profile: 1, Buttons: []FileButton{b}}
	data, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeFile(data)
	if err != nil || !reflect.DeepEqual(back, &f) {
		t.Fatalf("portable settings: %s, %v", data, err)
	}
	data, err = ProfileOf(back).Encode()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := DecodeProfileFile(data)
	if err != nil || !reflect.DeepEqual(profile.At(1), &f) {
		t.Fatalf("KB7 profile: %s, %v", data, err)
	}
	data, err = (PadFile{Buttons: []PadButton{pad}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	p, err := DecodePadFile(data)
	if err != nil || !reflect.DeepEqual(p.Buttons, []PadButton{pad}) {
		t.Fatalf("DisplayPad profile: %s, %v", data, err)
	}
}

func TestLoadedButtonFields(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "gear.png", "gear")
	b := FileButton{
		Page: 2, Position: 3, Title: "Gear", Label: "G", TitleX: new(0.3), TitleY: new(0.7), TitleOnKey: true,
		TitleSize: "large", Font: "Orbitron", Frame: new(false), HideTitle: true, SymbolSize: new(85),
		TitleColor: new("#FF9A3C"), Color: "#123456", Symbol: "gear.png", State: "gear",
		Action: []string{"plugin sc eject"}, Confirm: "hold 500ms", ConfirmOff: []string{"plugin sc eject"},
		Plugin: "sc", PluginValue: "gear", PluginText: new("Gear {value}"),
	}
	icon, err := buildButton(dir, rawOf(b), false, true)
	if err != nil {
		t.Fatal(err)
	}
	icon.Dim = true
	b.Picture, b.Symbol, b.PictureText = b.Symbol, "", true
	b.PictureZoom, b.PictureX, b.PictureY = new(2.5), new(0.4), new(0.6)
	b.Mode, b.Confirm, b.ConfirmOff, b.Action = "hold", "", nil, []string{"A"}
	photo, err := buildButton(dir, rawOf(b), false, true)
	if err != nil {
		t.Fatal(err)
	}
	v, other := reflect.ValueOf(icon), reflect.ValueOf(photo)
	for i := range v.NumField() {
		if v.Field(i).IsZero() && other.Field(i).IsZero() {
			t.Errorf("no value reached Button.%s", v.Type().Field(i).Name)
		}
	}
	style := reflect.ValueOf(icon.Style(image.White))
	for i := range style.NumField() {
		name := style.Type().Field(i).Name
		want := v.FieldByName(name)
		switch name {
		case "Shape":
			want = reflect.ValueOf(picture.Keyboard)
		case "Symbol":
			want = reflect.ValueOf(image.White)
		case "HasSymbol":
			want = reflect.ValueOf(true)
		}
		if !want.IsValid() || !reflect.DeepEqual(style.Field(i).Interface(), want.Interface()) {
			t.Errorf("Button.Style lost %s", name)
		}
	}
}

func TestButtonChoicesInBothFiles(t *testing.T) {
	for _, line := range []string{"symbol_size = 0", "symbol_size = 9", "symbol_size = 101", `title_color = ""`, `title_color = "#AB12CDFF"`, `title_color = "112233"`, `title_color = "#00xx00"`, `frame = "false"`, `hide_title = 1`} {
		for _, pad := range []bool{false, true} {
			_, err := readChoices(t, pad, line)
			if err == nil || !strings.Contains(err.Error(), strings.Fields(line)[0]) {
				t.Errorf("pad %v, %s: %v", pad, line, err)
			}
		}
	}
	const choices = `frame = false
hide_title = true
symbol_size = 100
title_color = "#FF9A3C"`
	for _, pad := range []bool{false, true} {
		b, err := readChoices(t, pad, choices)
		if err != nil {
			t.Fatal(err)
		}
		s := b.Style(nil)
		if !s.NoFrame || !s.HideTitle || s.SymbolSize != 100 || s.TitleColor.G != 154 || b.Title != "Gear" {
			t.Errorf("pad %v: %+v", pad, s)
		}
	}
}

func TestPlaceOnTheKey(t *testing.T) {
	const place = "title_x = 0.3\ntitle_y = 0.4\n"
	b, err := readChoices(t, true, place+"title_on_key = true")
	if err != nil || !b.Style(nil).TitleOnKey {
		t.Errorf("on the DisplayPad: %+v, %v", b, err)
	}
	if b, err := readChoices(t, true, place); err != nil || b.TitleOnKey {
		t.Errorf("without the key: %+v, %v", b, err)
	}
	for name, c := range map[string]struct {
		pad         bool
		lines, says string
	}{
		"without a place": {true, "title_on_key = true", "title_on_key needs title_x and title_y"},
		"on the KB7":      {false, place + "title_on_key = true", "title_on_key is only for a DisplayPad button"},
		"not a boolean":   {true, place + "title_on_key = 1", "title_on_key"},
	} {
		if _, err := readChoices(t, c.pad, c.lines); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
	saved, err := (PadFile{Buttons: []PadButton{{Title: "Gear", TitleOnKey: true}}}).Encode()
	if err != nil || strings.Contains(string(saved), "title_on_key") {
		t.Errorf("a button without a place is saved as %s, %v", saved, err)
	}
}

func readChoices(t *testing.T, pad bool, lines string) (Button, error) {
	const body = "[[button]]\nposition = 0\ntitle = \"Gear\"\naction = [\"C\"]\n"
	if pad {
		dir := padFolder(t, map[string]string{"devices/displaypad/profiles/desktop.toml": body + lines})
		p, err := LoadPad(dir, nil)
		if err != nil {
			return Button{}, err
		}
		return p.Buttons[PadDesktopFile][0], nil
	}
	cfg, err := LoadWith(t.TempDir(), map[string][]byte{"keys.toml": []byte("profile = 1\n" + body + "page = 1\n" + lines)})
	if err != nil {
		return Button{}, err
	}
	return cfg.Profiles[0].Buttons[0], nil
}

func TestOmitButtonDefaults(t *testing.T) {
	f := File{Buttons: []FileButton{{Page: 1, Frame: new(true), TitleColor: new("#ffffff")}}}
	data, err := f.Encode()
	if err != nil || strings.Contains(string(data), "frame") || strings.Contains(string(data), "title_color") {
		t.Errorf("%s: %v", data, err)
	}
}

func TestPictureButtonBytes(t *testing.T) {
	const saved = "[[button]]\npage = 1\nposition = 0\ntitle = \"Lights\"\npicture = \"sky.png\"\naction = [\"A\"]\n"
	f, err := DecodeProfileFile([]byte(Header + "\n" + saved))
	if err != nil {
		t.Fatal(err)
	}
	data, err := f.Encode()
	if err != nil || string(data) != Header+"\n"+saved {
		t.Fatalf("%s, %v", data, err)
	}
}

func TestButtonChoicesWaitWithAPicture(t *testing.T) {
	b := FileButton{Page: 1, Position: 0, Picture: "g.png", Frame: new(false), HideTitle: true, SymbolSize: new(85), TitleColor: new("#FF9A3C")}
	p := ProfileFile{Buttons: []FileButton{b}}
	data, err := p.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeProfileFile(data)
	if err != nil || !reflect.DeepEqual(&p, back) {
		t.Fatalf("saved picture: %s, %v", data, err)
	}
}

func TestHiddenValueKeepsTheTemplate(t *testing.T) {
	b := PadButton{Plugin: "sc", PluginValue: "gear", PluginText: new("Gear {value}"), HideTitle: true}
	data, err := (PadFile{Buttons: []PadButton{b}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	f, err := DecodePadFile(data)
	if err != nil || !reflect.DeepEqual(f.Buttons[0], b) {
		t.Fatalf("saved value: %s, %v", data, err)
	}
}
