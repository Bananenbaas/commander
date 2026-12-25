// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func outsideFiles(t *testing.T, dir string) (pic, font string) {
	t.Helper()
	face, err := os.ReadFile(filepath.Join("..", "picture", "fonts", "Rajdhani-SemiBold.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"outside.png": pngOf(t, 40, 20, color.NRGBA{R: 255, A: 255}), "outside.ttf": face} {
		if err := os.WriteFile(filepath.Join(filepath.Dir(dir), name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return "outside.png", "outside.ttf"
}

func TestNoCallTakesAFileOutsideTheFolder(t *testing.T) {
	s, _, _ := twoProfiles(t)
	pic, font := outsideFiles(t, s.d.Dir)
	before := snapshotDir(t, s.d.Dir)
	press := []any{map[string]any{"keys": []any{"N"}}}
	for _, up := range []string{"../", `..\`, "symbols/../../", `media\symbols\..\..\..\`} {
		if m := call(t, s, "symbols", js(t, map[string]any{"used": []string{up + pic}})); len(m["files"].(map[string]any)) != 0 {
			t.Errorf("symbols shows %s", up+pic)
		}
		for field, name := range map[string]string{"symbol": pic, "picture": pic, "font": font} {
			button := map[string]any{"page": 1, "position": 4, "title": "Gear", field: up + name, "steps": press}
			for device, profile := range map[string]any{"kb7": 2, devicePad: "desktop"} {
				for _, large := range []bool{false, true} {
					_, err := s.Handle(t.Context(), "renderButton", []byte(js(t, map[string]any{"device": device, "large": large, "button": button})))
					if err == nil || !strings.HasPrefix(err.Error(), "renderButton: "+field+": ") {
						t.Errorf("renderButton, %s, %s %s: %v", device, field, up+name, err)
					}
				}
				side := call(t, s, "deviceProfile", js(t, map[string]any{"device": device, "profile": profile}))
				side["buttons"] = []any{button}
				for call1, args := range map[string]any{"saveDeviceProfile": side, "saveDeviceProfiles": map[string]any{"sides": []any{side}}} {
					res := call(t, s, call1, js(t, args))
					bad, _ := res["errors"].([]any)
					if res["ok"] != false || len(bad) != 1 || bad[0].(map[string]any)["field"] != field {
						t.Errorf("%s, %s, %s %s: %v", call1, device, field, up+name, res)
					}
				}
			}
		}
		if _, err := s.Handle(t.Context(), "fitTitle", []byte(js(t, map[string]any{"title": "Gear", "font": up + font}))); err == nil {
			t.Errorf("fitTitle measures with %s", up+font)
		}
		if _, err := s.Handle(t.Context(), "renderLockPicture", []byte(js(t, map[string]any{"picture": up + pic}))); err == nil {
			t.Errorf("renderLockPicture draws %s", up+pic)
		}
		if res := call(t, s, "saveDisplayPad", js(t, map[string]any{"brightness": 50, "lockPicture": up + pic})); res["ok"] != false {
			t.Errorf("saveDisplayPad takes %s: %v", up+pic, res)
		}
	}
	if after := snapshotDir(t, s.d.Dir); !reflect.DeepEqual(before, after) {
		t.Error("a refused call changed the folder")
	}
}

func TestSymbolsInTheirUsualPlacesKeepWorking(t *testing.T) {
	s, _, _ := twoProfiles(t)
	for there, forms := range map[string][]string{
		"media/symbols/now.png": {"media/symbols/now.png", `media\symbols\now.png`, "symbols/now.png", "./media/symbols/now.png", "symbols/a/../now.png"},
		"symbols/then.png":      {"symbols/then.png", `symbols\then.png`, "media/symbols/then.png", "Symbols/then.png"},
		"own/mine.png":          {"own/mine.png"},
	} {
		at := filepath.Join(s.d.Dir, filepath.FromSlash(there))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, pngOf(t, 40, 20, color.NRGBA{A: 255}), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, form := range forms {
			if form == "Symbols/then.png" && filepath.Separator == '/' {
				continue
			}
			if m := call(t, s, "symbols", js(t, map[string]any{"used": []string{form}})); m["files"].(map[string]any)[form] == nil {
				t.Errorf("symbols has no picture of %s", form)
			}
			button := map[string]any{"page": 1, "position": 4, "symbol": form, "steps": []any{map[string]any{"keys": []any{"N"}}}}
			for device, profile := range map[string]any{"kb7": 2, devicePad: "desktop"} {
				decodeDataURL(t, call(t, s, "renderButton", js(t, map[string]any{"device": device, "button": button}))["png"])
				side := call(t, s, "deviceProfile", js(t, map[string]any{"device": device, "profile": profile}))
				side["buttons"] = []any{button}
				if res := call(t, s, "saveDeviceProfile", js(t, side)); res["ok"] != true {
					t.Errorf("%s on %s: %v", form, device, res)
				}
			}
		}
	}
}

func TestAFolderWithASymbolOutsideItStillLoads(t *testing.T) {
	s, _, _ := twoProfiles(t)
	pic, _ := outsideFiles(t, s.d.Dir)
	at := filepath.Join(s.d.Dir, "devices", "displaypad", "profiles", "desktop.toml")
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte("[[button]]\nposition = 0\nsymbol = \"../"+pic+"\"\naction = [\"A\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	side := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"desktop"}`)
	if side["buttons"].([]any)[0].(map[string]any)["symbol"] != "../"+pic {
		t.Fatalf("the button: %v", side["buttons"])
	}
	if out := padState(s.d.Dir, s.pad); out.LoadError != "" {
		t.Errorf("the folder no longer loads: %s", out.LoadError)
	}
	side["buttons"].([]any)[0].(map[string]any)["symbol"] = ""
	if res := call(t, s, "saveDeviceProfile", js(t, side)); res["ok"] != true {
		t.Errorf("taking the symbol away: %v", res)
	}
}

func TestABrokenSymbolIsExplainedWhereTheButtonIsDrawn(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	putSymbol(t, dir, "broken.png", []byte("no picture"))
	for path, why := range map[string]string{
		"media/symbols/broken.png": "renderButton: the symbol can't be read: broken.png: png: invalid format: not a PNG file",
		"media/symbols/gone.png":   `renderButton: symbol: symbol file "media/symbols/gone.png" does not exist`,
	} {
		if m := call(t, s, "symbols", js(t, map[string]any{"used": []string{path}})); m["files"].(map[string]any)[path] != nil {
			t.Errorf("symbols has a picture of %s", path)
		}
		for _, device := range []string{"kb7", devicePad} {
			_, err := s.Handle(t.Context(), "renderButton", []byte(js(t, map[string]any{"device": device, "button": map[string]any{"page": 1, "position": 0, "symbol": path}})))
			if err == nil || err.Error() != why {
				t.Errorf("%s on %s: %v, want %s", path, device, err, why)
			}
		}
	}
}
