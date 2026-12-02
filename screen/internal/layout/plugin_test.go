// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

// TestPluginValueRoundTrip: a button that shows a plugin value is written,
// read back and loaded; without a text it shows the value alone, and it
// needs no step.
func TestPluginValueRoundTrip(t *testing.T) {
	dir := t.TempDir()
	f := &File{Profile: 0, Buttons: []FileButton{
		{Page: 1, Position: 0, Plugin: "star-citizen", PluginValue: "shields", PluginText: "{value} %"},
		{Page: 1, Position: 1, Plugin: "star-citizen", PluginValue: "quantum", Action: []string{"plugin star-citizen gear"}},
		{Page: 1, Position: 2, Title: "C", Action: []string{"C"}},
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
	back, err := DecodeFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, f) {
		t.Fatalf("decoded %+v\nwant %+v", back.Buttons, f.Buttons)
	}
	write(t, dir, "a.toml", text)
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	bs := c.Profiles[0].Buttons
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

func TestPluginValueRefused(t *testing.T) {
	for _, c := range []struct {
		b    FileButton
		want string
	}{
		{FileButton{Page: 1, Position: 0, PluginValue: "shields"}, "named by its folder"},
		{FileButton{Page: 1, Position: 0, Plugin: "../sc", PluginValue: "shields"}, "named by its folder"},
		{FileButton{Page: 1, Position: 0, Plugin: "sc"}, "plugin_value"},
		{FileButton{Page: 1, Position: 0, Plugin: "sc", PluginValue: "a b"}, "plugin_value"},
		{FileButton{Page: 1, Position: 0, Plugin: "sc", PluginValue: "v", PluginText: strings.Repeat("x", 65)}, "at most 64"},
	} {
		err := CheckButton(t.TempDir(), c.b, nil)
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != "plugin" || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v, want a plugin error with %q", c.b, err, c.want)
		}
	}
}

// TestPadButtonKeepsPluginValue: the DisplayPad's buttons carry the plugin
// value both ways.
func TestPadButtonKeepsPluginValue(t *testing.T) {
	pb := PadButton{Position: 3, Plugin: "sc", PluginValue: "v", PluginText: "Q {value}"}
	if back := PadButtonOf(pb.File()); !reflect.DeepEqual(back, pb) {
		t.Fatalf("got %+v", back)
	}
	if err := CheckPadButton(t.TempDir(), pb); err != nil {
		t.Fatal(err)
	}
}
