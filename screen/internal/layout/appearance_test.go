// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"reflect"
	"strings"
	"testing"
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
	got := PadButtonOf(b).File()
	got.State = b.State
	if !reflect.DeepEqual(got, b) {
		t.Errorf("after the DisplayPad: %+v, want %+v", got, b)
	}
	raw := reflect.ValueOf(rawOf(b))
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
