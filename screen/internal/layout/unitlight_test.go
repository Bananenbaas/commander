// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"reflect"
	"strings"
	"testing"
)

const cometLight = `[[zone]]
id = "logo"
effect = "color"
colors = ["#FF9A3D"]
brightness = 80

[[zone]]
id = "wheel"
effect = "off"
brightness = 60
`

func TestUnitFile(t *testing.T) {
	want := UnitFile{Zones: []UnitLight{{"logo", "color", []string{"#FF9A3D"}, 80}, {"wheel", "off", nil, 60}}}
	got, err := DecodeUnitFile([]byte(cometLight))
	if err != nil || !reflect.DeepEqual(*got, want) {
		t.Fatalf("%+v, %v", got, err)
	}
	data, err := want.Encode()
	if err != nil || string(data) != Header+"\n"+cometLight {
		t.Fatalf("%v\n%s", err, data)
	}
	if got, err = DecodeUnitFile([]byte("[[zone]]\nid = 'logo'\neffect = 'wave'\ncolors = ['#aabbcc', '#112233']\n")); err != nil || got.Zones[0].Brightness != 75 || len(got.Zones[0].Colors) != 2 {
		t.Errorf("an unknown effect without a brightness: %+v, %v", got, err)
	}
	if got, err = DecodeUnitFile(nil); err != nil || len(got.Zones) != 0 {
		t.Errorf("an empty file: %+v, %v", got, err)
	}

	dir := t.TempDir()
	if f, err := LoadUnitFile(dir, "acme-comet", "sc.toml"); f != nil || err != nil {
		t.Errorf("without a file: %+v, %v", f, err)
	}
	putFile(t, dir, "devices/acme-comet/profiles/sc.toml", cometLight)
	if f, err := LoadUnitFile(dir, "acme-comet", "sc.toml"); err != nil || !reflect.DeepEqual(*f, want) {
		t.Errorf("%+v, %v", f, err)
	}
	putFile(t, dir, "devices/acme-comet/profiles/sc.toml", "[[zone]]\nid = 3\n")
	if f, err := LoadUnitFile(dir, "acme-comet", "sc.toml"); f != nil || err == nil || !strings.HasPrefix(err.Error(), "devices/acme-comet/profiles/sc.toml: ") {
		t.Errorf("a damaged file: %+v, %v", f, err)
	}
}

func TestUnitFileRefusals(t *testing.T) {
	for _, c := range []struct{ old, line, at string }{
		{`brightness = 60`, `brighness = 60`, "line 10"},
		{`id = "wheel"`, `id = "logo"`, "line 8"},
		{`id = "wheel"`, `id = "Wheel"`, "line 8"},
		{`id = "wheel"`, ``, "line 7"},
		{`effect = "off"`, `effect = ""`, "line 9"},
		{`effect = "off"`, `effect = "no way"`, "line 9"},
		{`"#FF9A3D"`, `"#FF8"`, "line 4"},
		{`"#FF9A3D"`, `"#FF9A3D80"`, "line 4"},
		{`"#FF9A3D"`, `"orange"`, "line 4"},
		{`brightness = 60`, `brightness = 0`, "line 10"},
		{`brightness = 60`, `brightness = 101`, "line 10"},
		{`brightness = 60`, `brightness = "full"`, "line 10"},
		{`effect = "off"`, `effect = "off`, "line 9"},
		{`id = "logo"`, "id = \"logo\"\nspeed = 3", "line 3"},
	} {
		_, err := DecodeUnitFile([]byte(strings.Replace(cometLight, c.old, c.line, 1)))
		if err == nil || !strings.Contains(err.Error(), c.at) || strings.Contains(err.Error(), c.at+"0") {
			t.Errorf("%s: %v, want %s", c.line, err, c.at)
		}
	}
	if _, err := DecodeUnitFile([]byte("id = 'logo'\n" + cometLight)); err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Errorf("a key outside a zone: %v", err)
	}
}

func TestLooks(t *testing.T) {
	part := lightingPart("logo", "wheel")
	color := UnitLight{"logo", "color", []string{"#FF9A3D"}, 80}
	off := UnitLight{"wheel", "off", nil, 75}
	for name, c := range map[string]struct{ file, want []UnitLight }{
		"nothing": {nil, []UnitLight{{"logo", "off", nil, 75}, off}},
		"a part that is gone": {
			[]UnitLight{{"strip", "color", []string{"#112233"}, 50}, color, {"wheel", "color", []string{"#445566"}, 1}},
			[]UnitLight{color, {"wheel", "color", []string{"#445566"}, 1}},
		},
		"a new part":    {[]UnitLight{color}, []UnitLight{color, off}},
		"another order": {[]UnitLight{off, color}, []UnitLight{color, off}},
		"an unknown effect": {
			[]UnitLight{{"logo", "wave", []string{"#112233", "#445566"}, 40}, off},
			[]UnitLight{{"logo", "off", []string{"#112233"}, 40}, off},
		},
		"off with a color": {
			[]UnitLight{{"logo", "off", []string{"#112233"}, 40}},
			[]UnitLight{{"logo", "off", []string{"#112233"}, 40}, off},
		},
		"one color without a color": {[]UnitLight{{"logo", "color", nil, 40}}, []UnitLight{{"logo", "off", nil, 40}, off}},
		"one color with two":        {[]UnitLight{{"logo", "color", []string{"#112233", "#445566"}, 40}}, []UnitLight{{"logo", "color", []string{"#112233"}, 40}, off}},
		"small letters":             {[]UnitLight{{"logo", "color", []string{"#aabbcc"}, 40}}, []UnitLight{{"logo", "color", []string{"#AABBCC"}, 40}, off}},
	} {
		got := part.Looks(UnitFile{Zones: c.file})
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
		if err := part.CheckLooks(got); err != nil {
			t.Errorf("%s: what counts isn't valid: %v", name, err)
		}
	}
	file := []UnitLight{{"logo", "color", []string{"#aabbcc"}, 40}}
	part.Looks(UnitFile{Zones: file})
	if file[0].Colors[0] != "#aabbcc" {
		t.Error("the file was changed")
	}
}

func TestLooksOfAController(t *testing.T) {
	part, _ := sixChannels().Lighting()
	one := UnitLight{"one", "color", []string{"#FF9A3D"}, 80}
	two := UnitLight{"two", "color", []string{"#112233"}, 50}
	three := UnitLight{"three", "off", nil, 75}
	four := UnitLight{"four", "color", []string{"#445566"}, 60}
	for name, c := range map[string]struct{ file, want []UnitLight }{
		"nothing":                   {nil, []UnitLight{}},
		"one that was set":          {[]UnitLight{one}, []UnitLight{one}},
		"one without lights":        {[]UnitLight{two, one}, []UnitLight{one, two}},
		"one that can't be set":     {[]UnitLight{four, three}, []UnitLight{three}},
		"one that isn't known here": {[]UnitLight{{"nine", "off", nil, 75}, one}, []UnitLight{one}},
		"an effect of a newer Commander": {
			[]UnitLight{{"one", "wave", []string{"#112233", "#445566"}, 40}},
			[]UnitLight{{"one", "off", []string{"#112233"}, 40}},
		},
	} {
		if got := part.Looks(UnitFile{Zones: c.file}); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}

	mouse := comet("logo", "wheel")
	mouse.Parts[0].Zones[1].Untried = true
	tried, _ := mouse.Lighting()
	want := []UnitLight{{"logo", "off", nil, 75}}
	if got := tried.Looks(UnitFile{}); !reflect.DeepEqual(got, want) {
		t.Errorf("a mouse with a part that can't be set: %+v, want %+v", got, want)
	}
}

func TestCheckLooksOfAController(t *testing.T) {
	part, _ := sixChannels().Lighting()
	one, two, three := UnitLight{"one", "off", nil, 75}, UnitLight{"two", "off", nil, 75}, UnitLight{"three", "off", nil, 75}
	for name, looks := range map[string][]UnitLight{"one of them": {one}, "one without lights": {two}, "all of them": {one, two, three}} {
		if err := part.CheckLooks(looks); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, looks := range map[string][]UnitLight{
		"none at all":           {},
		"an unknown one":        {one, {"nine", "off", nil, 75}},
		"one that can't be set": {one, two, three, {"four", "off", nil, 75}},
		"one twice":             {one, one},
	} {
		if err := part.CheckLooks(looks); err == nil {
			t.Errorf("%s passed", name)
		}
	}

	mouse := comet("logo", "wheel", "strip")
	mouse.Parts[0].Zones[2].Untried = true
	tried, _ := mouse.Lighting()
	logo, wheel := UnitLight{"logo", "off", nil, 75}, UnitLight{"wheel", "off", nil, 75}
	if err := tried.CheckLooks([]UnitLight{logo, wheel}); err != nil {
		t.Errorf("every part of a mouse that can be set: %v", err)
	}
	if err := tried.CheckLooks([]UnitLight{logo}); err == nil {
		t.Error("a mouse without one of its parts passed")
	}
}

func TestSentAndChecked(t *testing.T) {
	part := lightingPart("logo", "wheel")
	color := UnitLight{"logo", "color", []string{"#FF9A3D"}, 80}
	off := UnitLight{"wheel", "off", []string{"#112233"}, 40}
	looks := []UnitLight{color, off}
	if err := part.CheckLooks(looks); err != nil {
		t.Fatal(err)
	}
	if got, want := part.Sent(looks), []UnitLight{color, {ID: "wheel", Effect: "off"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("sent %+v, want %+v", got, want)
	}
	if looks[1].Brightness != 40 || len(looks[1].Colors) != 1 {
		t.Error("what counts was changed")
	}
	for name, c := range map[string][]UnitLight{
		"one color without a color": {{"logo", "color", nil, 80}, off},
		"one color with two":        {{"logo", "color", []string{"#112233", "#445566"}, 80}, off},
		"off with two":              {color, {"wheel", "off", []string{"#112233", "#445566"}, 40}},
		"a bad color":               {{"logo", "color", []string{"red"}, 80}, off},
		"a bad color at off":        {color, {"wheel", "off", []string{"red"}, 40}},
		"brightness 0":              {{"logo", "color", []string{"#112233"}, 0}, off},
		"brightness 101":            {{"logo", "color", []string{"#112233"}, 101}, off},
		"an unknown effect":         {{"logo", "wave", nil, 80}, off},
		"a part that is missing":    {color},
		"an unknown part":           {color, off, {"strip", "off", nil, 75}},
		"a part twice":              {color, color},
		"another part":              {color, {"strip", "off", nil, 75}},
	} {
		if err := part.CheckLooks(c); err == nil {
			t.Errorf("%s passed", name)
		}
	}
}
