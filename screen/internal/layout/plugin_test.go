// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

func TestPluginValueRoundTrip(t *testing.T) {
	f := &PadFile{Buttons: []PadButton{
		{Position: 0, Plugin: "star-citizen", PluginValue: "shields", PluginText: new("{value} %")},
		{Position: 1, Plugin: "star-citizen", PluginValue: "quantum", Action: []string{"plugin star-citizen gear"}},
		{Position: 2, Title: "C", Action: []string{"C"}},
	}}
	data, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"plugin = \"star-citizen\"\n", "plugin_value = \"shields\"\n", "plugin_text = \"{value} %\"\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("encoded file lacks %q:\n%s", want, text)
		}
	}
	back, err := DecodePadFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, f) {
		t.Fatalf("decoded %+v\nwant %+v", back.Buttons, f.Buttons)
	}
	dir := padFolder(t, map[string]string{"devices/displaypad/profiles/desktop.toml": text})
	pad, err := LoadPad(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	bs := pad.Buttons[PadDesktopFile]
	if len(bs) != 3 {
		t.Fatalf("buttons %+v", bs)
	}
	if got := bs[0].Shows; got == nil || *got != (PluginValue{"star-citizen", "shields", "{value} %"}) {
		t.Errorf("button 0 shows %+v", got)
	}
	if got := bs[1].Shows; got == nil || got.Text != ValueMark {
		t.Errorf("button 1 shows %+v", got)
	}
	if want := (action.Plugin{Plugin: "star-citizen", Action: "gear"}); len(bs[1].Action) != 1 || bs[1].Action[0] != want {
		t.Errorf("button 1 steps %+v", bs[1].Action)
	}
	if bs[2].Shows != nil {
		t.Errorf("button 2 shows %+v", bs[2].Shows)
	}
}

func TestAValueWithoutItsText(t *testing.T) {
	const button = "[[button]]\nposition = 3\nplugin = \"sc\"\nplugin_value = \"gear\"\n"
	for name, c := range map[string]struct {
		line string
		want PluginValue
	}{
		"no text":         {"plugin_text = \"\"\n", PluginValue{Plugin: "sc", Value: "gear", Text: ValueMark}},
		"nothing is said": {"", PluginValue{Plugin: "sc", Value: "gear", Text: ValueMark}},
	} {
		dir := padFolder(t, map[string]string{"devices/displaypad/profiles/desktop.toml": button + c.line})
		pad, err := LoadPad(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if pad.Buttons[PadDesktopFile][0].HideTitle != (c.line != "") {
			t.Errorf("%s: wrong visibility", name)
		}
		if got := pad.Buttons[PadDesktopFile][0].Shows; got == nil || *got != c.want {
			t.Errorf("%s: shows %+v, want %+v", name, got, c.want)
		}
		f, err := DecodePadFile([]byte(button + c.line))
		if err != nil {
			t.Fatal(err)
		}
		data, err := (&PadFile{Buttons: []PadButton{PadButtonOf(f.Buttons[0].File())}}).Encode()
		wantFile := button
		if c.line != "" {
			wantFile = strings.Replace(button, "plugin =", "hide_title = true\nplugin =", 1)
		}
		if err != nil || string(data) != Header+"\n"+wantFile {
			t.Errorf("%s: saved as\n%s\n%v", name, data, err)
		}
	}
	empty := FileButton{Page: 1, Position: 0, PluginText: new(""), Action: []string{"C"}}
	if got, err := PreviewButton(t.TempDir(), empty); err != nil || got.Shows != nil {
		t.Errorf("an empty text without a plugin: %+v, %v", got.Shows, err)
	}
	if err := CheckButton(t.TempDir(), empty, nil); err != nil {
		t.Errorf("an empty text without a plugin on the KB7: %v", err)
	}
}

func TestKB7RefusesPluginValues(t *testing.T) {
	for _, b := range []FileButton{
		{Page: 1, Position: 0, Plugin: "sc", PluginValue: "shields"},
		{Page: 1, Position: 0, Plugin: "sc", PluginValue: "shields", Action: []string{"C"}},
		{Page: 2, Position: 4, PluginText: new("{value} %"), Action: []string{"C"}},
		{Page: 1, Position: 0, Plugin: "../sc"},
	} {
		err := CheckButton(t.TempDir(), b, nil)
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != "plugin" || !errors.Is(err, errKB7Value) {
			t.Errorf("%+v: %v, want the KB7's plugin error", b, err)
		}
	}
	dir := t.TempDir()
	write(t, dir, "a.toml", "profile = 0\n\n[[button]]\npage = 1\nposition = 3\nplugin = \"sc\"\nplugin_value = \"shields\"\naction = [\"C\"]\n")
	_, err := Load(dir)
	var fe *FieldError
	if !errors.As(err, &fe) || fe.Field != "plugin" || !strings.Contains(err.Error(), "a.toml: page 1 position 3: a KB7 button can't show a plugin value") {
		t.Errorf("Load: %v", err)
	}
	write(t, dir, "a.toml", "profile = 0\n\n[[button]]\npage = 1\nposition = 3\naction = [\"plugin sc gear\"]\n")
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := (action.Plugin{Plugin: "sc", Action: "gear"}); len(c.Profiles[0].Buttons[0].Action) != 1 || c.Profiles[0].Buttons[0].Action[0] != want {
		t.Errorf("steps %+v", c.Profiles[0].Buttons[0].Action)
	}
}

func TestPluginValueRefused(t *testing.T) {
	for _, c := range []struct {
		b    PadButton
		want string
	}{
		{PadButton{Position: 0, PluginValue: "shields"}, "named by its folder"},
		{PadButton{Position: 0, Plugin: "../sc", PluginValue: "shields"}, "named by its folder"},
		{PadButton{Position: 0, Plugin: "sc"}, "plugin_value"},
		{PadButton{Position: 0, Plugin: "sc", PluginValue: "a b"}, "plugin_value"},
		{PadButton{Position: 0, Plugin: "sc", PluginValue: "v", PluginText: new(strings.Repeat("x", 65))}, "at most 64"},
	} {
		err := CheckPadButton(t.TempDir(), c.b)
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != "plugin" || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v, want a plugin error with %q", c.b, err, c.want)
		}
	}
}

func TestPadButtonKeepsPluginValue(t *testing.T) {
	pb := PadButton{Position: 3, Plugin: "sc", PluginValue: "v", PluginText: new("Q {value}")}
	if back := PadButtonOf(pb.File()); !reflect.DeepEqual(back, pb) {
		t.Fatalf("got %+v", back)
	}
	if err := CheckPadButton(t.TempDir(), pb); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewTakesAnUnfinishedButton(t *testing.T) {
	b := FileButton{
		Page: 1, Position: 0, Title: "New",
		Action: []string{"bogus"}, Mode: "bogus", State: "undeclared", Confirm: "bogus",
		Plugin: "sc", PluginValue: "shields",
	}
	got, err := PreviewButton(t.TempDir(), b)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "New" || got.Shows == nil || got.Shows.Value != "shields" {
		t.Errorf("preview %+v", got)
	}
	b.Color = "red"
	var fe *FieldError
	if _, err := PreviewButton(t.TempDir(), b); !errors.As(err, &fe) || fe.Field != "color" {
		t.Errorf("a wrong color: %v, want a color error", err)
	}
}
