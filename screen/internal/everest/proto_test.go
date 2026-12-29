// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"bytes"
	"encoding/hex"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestMeasured(t *testing.T) {
	for _, tc := range []struct {
		effect, kind, dir string
		speed             int
		want              string
	}{
		{"", "", "", 0, "1114"},
		{"color", "", "", 0, "142c0000ff4b00ffff123456"},
		{"breathing", "one", "", 1, "142c0100004b00ffff123456"},
		{"breathing", "two", "", 5, "142c0100044b10ffff123456abcdef"},
		{"breathing", "rainbow", "", 3, "142c0100024b02ffff"},
		{"reactive", "", "", 5, "142c0300054b00ffff123456000000000000abcdef"},
		{"matrix", "", "", 5, "142c0900144b00ffff123456000000000000abcdef"},
		{"yeti", "", "", 5, "142c06000a4b00ffff123456000000000000abcdef"},
		{"wave", "one", "left", 1, "142c0400064b0000000164123456ff"},
		{"wave", "two", "down", 5, "142c04000a4b000602041912345632abcdef4b12345664abcdef"},
		{"wave", "rainbow", "up", 3, "142c0400084b02040200ff000000ff"},
		{"tornado", "rainbow", "counterclockwise", 3, "142c0700074b020a0200ff000000ff"},
		{"tornado", "one", "clockwise", 5, "142c0700084b0009000164123456ff"},
		{"tornado", "two", "clockwise", 2, "142c0700064b000902041912345632abcdef4b12345664abcdef"},
		{"off", "", "", 0, "142c0c00ff4bffffff"},
	} {
		got := stateCommand()
		if tc.effect != "" {
			l := layout.EverestLighting{Effect: tc.effect, Kind: tc.kind, Direction: tc.dir, Speed: tc.speed, Brightness: 75}
			if tc.kind != "rainbow" && tc.effect != "off" {
				l.Color = "#123456"
			}
			if tc.kind == "two" || tc.kind == "" && tc.speed != 0 {
				l.Color2 = "#ABCDEF"
			}
			got = lightingCommand(l)
		}
		data, err := hex.DecodeString(tc.want)
		want := make([]byte, 64)
		copy(want, data)
		if err != nil || !bytes.Equal(got, want) || !Allowed(got) {
			t.Errorf("%+v: %x", tc, got)
		}
		for i := range want {
			bad := bytes.Clone(want)
			bad[i] ^= 0x80
			if Allowed(bad) && !colorByte(tc.effect, tc.kind, i) {
				t.Errorf("%s %s: allowed change at %d", tc.effect, tc.kind, i)
			}
		}
	}
}

func colorByte(effect, kind string, i int) bool {
	switch effect {
	case "color":
		return i >= 9 && i < 12
	case "breathing":
		return kind != "rainbow" && i >= 9 && (i < 12 || kind == "two" && i < 15)
	case "reactive", "matrix", "yeti":
		return i >= 9 && i < 12 || i >= 18 && i < 21
	case "wave", "tornado":
		return kind == "one" && i >= 11 && i < 14
	}
	return false
}

func TestAllSettings(t *testing.T) {
	for effect, a := range layout.EverestEffects() {
		kinds, dirs := a.Kinds, a.Directions
		if len(kinds) == 0 {
			kinds = []string{""}
		}
		if len(dirs) == 0 {
			dirs = []string{""}
		}
		for _, kind := range kinds {
			for _, dir := range dirs {
				for speed := 0; speed <= 5; speed++ {
					for b := 0; b <= 100; b++ {
						l := layout.EverestLighting{Effect: effect, Kind: kind, Direction: dir, Speed: speed, Brightness: b}
						if a.Speed != (speed > 0) || !a.Brightness && b != 75 {
							continue
						}
						if a.Colors > 0 && kind != "rainbow" {
							l.Color = "#ff00ab"
						}
						if a.Colors == 2 && kind != "one" && kind != "rainbow" {
							l.Color2 = "#987654"
						}
						if err := l.Check(); err != nil || !Allowed(lightingCommand(l)) {
							t.Fatalf("%+v: %v", l, err)
						}
					}
				}
			}
		}
	}
}

func TestRefused(t *testing.T) {
	for _, prefix := range [][]byte{{0x13}, {0x14, 0}, {0x11, 0x80}, {0x11, 0x14, 0, 1}, {0xaa, 0x55}, {0x14, 0x2c, 2}, {0x14, 0x2c, 0, 0, 255, 101, 0, 255, 255}, {0x14, 0x2c, 4, 0, 7, 50, 2, 1, 2, 0, 255, 0, 0, 0, 255}} {
		r := make([]byte, 64)
		copy(r, prefix)
		if Allowed(r) {
			t.Fatalf("allowed %x", r)
		}
	}
	for n := 0; n < 10000; n++ {
		r := make([]byte, n%67)
		for i := range r {
			r[i] = byte(rand.Uint32())
		}
		if Allowed(r) {
			t.Fatalf("allowed %x", r)
		}
	}
}

func TestNoFeatureReports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range []string{"OpenFeature", "SetFeature", "GetFeature", "FeatureReport", "HidD_", "DeviceIoControl"} {
			if bytes.Contains(b, []byte(call)) {
				t.Errorf("%s uses %s", f, call)
			}
		}
	}
}
