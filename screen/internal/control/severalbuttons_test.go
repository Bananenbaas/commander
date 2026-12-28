// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func threeOn(t *testing.T, s *Service, device string, profile any) map[string]any {
	t.Helper()
	side := call(t, s, "deviceProfile", js(t, map[string]any{"device": device, "profile": profile}))
	var three []any
	for i, title := range []string{"Gear", "Boost", "Hail"} {
		three = append(three, map[string]any{"page": 1, "position": i, "title": title, "steps": []any{map[string]any{"keys": []any{"N"}}}})
	}
	side["buttons"] = three
	if res := call(t, s, "saveDeviceProfile", js(t, side)); res["ok"] != true {
		t.Fatalf("the first save: %v", res)
	}
	return call(t, s, "deviceProfile", js(t, map[string]any{"device": device, "profile": profile}))
}

func TestSeveralButtonsInOneCall(t *testing.T) {
	outside := func(old, now string) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			t.Helper()
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, now, 1)), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	gone := func(t *testing.T, path string) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data[:strings.LastIndex(string(data), "[[button]]")], 0o600); err != nil {
			t.Fatal(err)
		}
	}
	readOnly := func(t *testing.T, path string) {
		t.Helper()
		if err := os.Chmod(path, 0o444); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(path, 0o644) })
	}
	for how, c := range map[string]struct {
		meanwhile   func(*testing.T, string)
		ok, changed bool
	}{
		"nothing happened":            {func(*testing.T, string) {}, true, false},
		"one changed outside":         {outside(`"Boost"`, `"Afterburner"`), false, true},
		"one is gone":                 {gone, false, true},
		"the file can't be written":   {readOnly, false, false},
		"another setting of the file": {outside("[[button]]", "\n[[button]]"), true, false},
	} {
		for device, profile := range map[string]any{"kb7": 2, devicePad: "desktop"} {
			t.Run(how+", "+device, func(t *testing.T) {
				if how == "the file can't be written" && runtime.GOOS != "windows" {
					t.Skip("a file that is read only can be replaced here")
				}
				s, _, _ := twoProfiles(t)
				side := threeOn(t, s, device, profile)
				c.meanwhile(t, filepath.Join(s.d.Dir, filepath.FromSlash(side["file"].(string))))
				before := snapshotDir(t, s.d.Dir)
				for _, b := range side["buttons"].([]any) {
					b.(map[string]any)["color"] = "#3DDC84"
				}
				res := call(t, s, "saveDeviceProfile", js(t, side))
				if res["ok"] != c.ok || (res["changed"] == true) != c.changed {
					t.Fatalf("the answer: %v", res)
				}
				if !c.ok {
					if after := snapshotDir(t, s.d.Dir); !reflect.DeepEqual(before, after) {
						t.Error("a refused save changed the folder")
					}
					return
				}
				now := call(t, s, "deviceProfile", js(t, map[string]any{"device": device, "profile": profile}))
				for _, b := range now["buttons"].([]any) {
					if got := b.(map[string]any)["color"]; got != "#3DDC84" {
						t.Errorf("the color of %v is %v", b.(map[string]any)["title"], got)
					}
				}
			})
		}
	}
}
