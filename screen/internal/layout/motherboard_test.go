// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

const boardFile = Header + `

[[board]]
name = "X570 AORUS MASTER"

[[board.zone]]
id = "d_led"
effect = "color"
color = "#00AAFF"
brightness = 80
speed = 3

[[board.zone]]
id = "pcie"
effect = "off"
color = "#FF0000"
brightness = 100
speed = 5
`

func TestMotherboardFileRoundTrip(t *testing.T) {
	f, err := DecodeMotherboardFile([]byte(boardFile))
	if err != nil {
		t.Fatal(err)
	}
	want := []BoardZone{
		{ID: "d_led", Effect: "color", Color: "#00AAFF", Brightness: 80, Speed: 3},
		{ID: "pcie", Effect: "off", Color: "#FF0000", Brightness: 100, Speed: 5},
	}
	if got := f.Zones("X570 AORUS MASTER"); !reflect.DeepEqual(got, want) {
		t.Errorf("zones %+v", got)
	}
	if got := f.Zones("Other"); got != nil {
		t.Errorf("another board has %+v", got)
	}
	if rgb, err := want[0].RGB(); err != nil || rgb != [3]byte{0, 0xaa, 0xff} {
		t.Errorf("RGB: % x, %v", rgb, err)
	}
	data, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	again, err := DecodeMotherboardFile(data)
	if err != nil || !reflect.DeepEqual(again, f) || !strings.HasPrefix(string(data), Header) {
		t.Errorf("written as\n%s\nread back %+v, %v", data, again, err)
	}
}

func TestMotherboardFileRefuses(t *testing.T) {
	for name, c := range map[string]struct{ old, new, want string }{
		"unknown key":       {"speed = 3", "speed = 3\npace = 1", "unknown key"},
		"not TOML":          {"speed = 3", "speed =", "speed"},
		"unknown effect":    {`"off"`, `"wave"`, "effect must be one of color, cycle, breathing, off"},
		"no effect":         {`effect = "off"`, "", "effect must be"},
		"a color with more": {"#00AAFF", "#00AAFF80", "color must be #RRGGBB"},
		"a color name":      {"#00AAFF", "blue", "color must be #RRGGBB"},
		"brightness 0":      {"brightness = 80", "brightness = 0", "brightness must be 1 to 100"},
		"brightness 101":    {"brightness = 80", "brightness = 101", "brightness must be 1 to 100"},
		"speed 0":           {"speed = 3", "speed = 0", "speed must be 1 to 5"},
		"speed 6":           {"speed = 3", "speed = 6", "speed must be 1 to 5"},
		"zone twice":        {`"pcie"`, `"d_led"`, "there twice"},
		"zone without id":   {`"pcie"`, `""`, "needs an id"},
		"board twice":       {"[[board]]\n", "[[board]]\nname = \"X570 AORUS MASTER \"\n[[board]]\n", "there twice"},
		"board without":     {`name = "X570 AORUS MASTER"`, `name = " "`, "needs a name"},
	} {
		text := strings.Replace(boardFile, c.old, c.new, 1)
		if text == boardFile {
			t.Fatalf("%s: nothing changed", name)
		}
		if _, err := DecodeMotherboardFile([]byte(text)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestMotherboardFileKeepsWhatItDoesNotKnow(t *testing.T) {
	f, err := DecodeMotherboardFile([]byte(strings.Replace(boardFile, `"pcie"`, `"later_zone"`, 1)))
	if err != nil || f.Zones("X570 AORUS MASTER")[1].ID != "later_zone" {
		t.Errorf("%+v, %v", f, err)
	}
}

func TestLoadMotherboard(t *testing.T) {
	dir := t.TempDir()
	if f, err := LoadMotherboard(dir, nil); err != nil || len(f.Boards) != 0 {
		t.Errorf("no file: %+v, %v", f, err)
	}
	path := paths.Path(dir, MotherboardSettingsFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(boardFile), 0o644); err != nil {
		t.Fatal(err)
	}
	if f, err := LoadMotherboard(dir, nil); err != nil || len(f.Boards) != 1 {
		t.Errorf("the file: %+v, %v", f, err)
	}
	bad := map[string][]byte{MotherboardSettingsFile: []byte("x = 1\n")}
	if _, err := LoadMotherboard(dir, bad); err == nil || !strings.HasPrefix(err.Error(), "devices/motherboard/settings.toml: ") {
		t.Errorf("a bad file: %v", err)
	}
}
