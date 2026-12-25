// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func handWritten(t *testing.T, s *Service, rel, text string) {
	t.Helper()
	at := filepath.Join(s.d.Dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

type savedSide struct {
	t       *testing.T
	s       *Service
	call    string
	device  string
	profile any
}

func (d savedSide) read() map[string]any {
	d.t.Helper()
	return call(d.t, d.s, "deviceProfile", js(d.t, map[string]any{"device": d.device, "profile": d.profile}))
}

func (d savedSide) save(side map[string]any) map[string]any {
	d.t.Helper()
	if d.call == "saveDeviceProfiles" {
		return call(d.t, d.s, d.call, js(d.t, map[string]any{"sides": []any{side}}))
	}
	return call(d.t, d.s, d.call, js(d.t, side))
}

func withOutsideFile(t *testing.T, field, file string, check func(t *testing.T, d savedSide)) {
	t.Helper()
	buttons := func(page string) string {
		return fmt.Sprintf("[[button]]\n%sposition = 0\ntitle = \"Gear\"\n%s = %q\naction = [\"N\"]\n[[button]]\n%sposition = 1\ntitle = \"Map\"\naction = [\"M\"]\n", page, field, file, page)
	}
	for device, profile := range map[string]any{"kb7": 2, devicePad: "desktop"} {
		for _, how := range []string{"saveDeviceProfile", "saveDeviceProfiles"} {
			t.Run(field+" "+device+" "+how, func(t *testing.T) {
				s, _, _ := twoProfiles(t)
				outsideFiles(t, s.d.Dir)
				handWritten(t, s, "sc.toml", "profile = 2\n"+buttons("page = 1\n"))
				handWritten(t, s, layout.PadProfilesFolder+"/"+layout.PadDesktopFile, buttons(""))
				check(t, savedSide{t, s, how, device, profile})
			})
		}
	}
}

func TestAButtonWithAFileOutsideTheFolderStopsNoSave(t *testing.T) {
	for field, file := range map[string]string{"symbol": "../outside.png", "picture": "../outside.png", "font": "../outside.ttf"} {
		withOutsideFile(t, field, file, func(t *testing.T, d savedSide) {
			for name, change := range map[string]func(first, second map[string]any){
				"another button":    func(_, second map[string]any) { second["title"] = "Chart" },
				"the button itself": func(first, _ map[string]any) { first["title"] = "Boost" },
				"at another place":  func(first, _ map[string]any) { first["position"] = 4 },
			} {
				side := d.read()
				list := side["buttons"].([]any)
				change(list[0].(map[string]any), list[1].(map[string]any))
				if list[0].(map[string]any)["title"] == "Map" {
					t.Fatalf("%s: the buttons are in another order: %v", name, list)
				}
				if res := d.save(side); res["ok"] != true {
					t.Fatalf("%s: %v", name, res)
				}
				kept := 0
				for _, b := range d.read()["buttons"].([]any) {
					if b.(map[string]any)[field] == file {
						kept++
					}
				}
				if kept != 1 {
					t.Errorf("%s: %d buttons have the file, want 1", name, kept)
				}
				side = d.read()
				list = side["buttons"].([]any)
				for _, b := range list {
					if m := b.(map[string]any); m[field] == file {
						m["position"] = 0
					}
				}
				if res := d.save(side); res["ok"] != true {
					t.Fatalf("back after %s: %v", name, res)
				}
			}
		})
	}
}

func TestAnotherFileOutsideTheFolderIsStillRefused(t *testing.T) {
	for field, file := range map[string]string{"symbol": "../outside.png", "picture": "../outside.png", "font": "../outside.ttf"} {
		withOutsideFile(t, field, file, func(t *testing.T, d savedSide) {
			for _, other := range []string{"media/../" + file, "../gone" + filepath.Ext(file)} {
				side := d.read()
				side["buttons"].([]any)[1].(map[string]any)[field] = other
				res := d.save(side)
				bad, _ := res["errors"].([]any)
				want := fmt.Sprintf("%s file %q is outside the configuration folder", field, other)
				if res["ok"] != false || len(bad) != 1 {
					t.Fatalf("%s: %v", other, res)
				}
				if e := bad[0].(map[string]any); e["field"] != field || e["position"] != float64(1) || e["message"] != want {
					t.Errorf("%s: %v, want %q", other, e, want)
				}
			}
		})
	}
}

func TestAButtonWithAFileOutsideTheFolderStaysInItsGameProfile(t *testing.T) {
	button := func(field, file string) map[string]any {
		return map[string]any{"page": 1, "position": 0, "title": "Gear", field: file, "steps": []any{map[string]any{"keys": []any{"N"}}}}
	}
	for field, file := range map[string]string{"symbol": "../outside.png", "picture": "../outside.png", "font": "../outside.ttf"} {
		for _, to := range []map[string]any{{"device": "kb7", "profile": 0}, {"device": devicePad, "profile": "desktop"}} {
			for mode, lead := range map[string]string{"move": "Could not move the button. ", "copy": "Could not copy the button. "} {
				s, _, _ := twoProfiles(t)
				outsideFiles(t, s.d.Dir)
				place := func(to map[string]any, target ...any) map[string]any {
					args := map[string]any{"mode": mode, "device": "kb7", "profile": 2, "page": 1, "position": 0, "source": []any{button(field, file)}, "to": to}
					if target != nil {
						args["target"] = map[string]any{"version": "v", "buttons": target, "states": []string{}}
					}
					return call(t, s, "placeButton", js(t, args))
				}
				want := lead + strings.ToUpper(field[:1]) + field[1:] + fmt.Sprintf(" file %q is outside the configuration folder.", file)
				if m := place(to); m["ok"] != false || m["error"] != want || m["target"] != nil {
					t.Errorf("%s, %s to %v: %v, want %q", field, mode, to["device"], m, want)
				}
				has := button(field, file)
				has["position"] = 1
				to["page"], to["position"] = 1, 5
				if m := place(to, has); m["ok"] != true {
					t.Errorf("%s, %s to a game profile that has the file: %v", field, mode, m)
				}
				delete(to, "page")
				delete(to, "position")
				if mode == "copy" {
					if m := place(map[string]any{"device": "kb7", "profile": 2}); m["ok"] != true {
						t.Errorf("%s, copy within the game profile: %v", field, m)
					}
				}
			}
		}
	}
}

func TestAFileOutsideTheFolderThatIsGoneMeanwhile(t *testing.T) {
	withOutsideFile(t, "symbol", "../outside.png", func(t *testing.T, d savedSide) {
		old, now := d.read(), d.read()
		now["buttons"].([]any)[0].(map[string]any)["symbol"] = ""
		if res := d.save(now); res["ok"] != true {
			t.Fatalf("taking the symbol away: %v", res)
		}
		if res := d.save(old); res["changed"] != true {
			t.Errorf("a save of the old buttons: %v, want changed", res)
		}
	})
}

func TestOtherFaultsNextToAFileOutsideTheFolder(t *testing.T) {
	withOutsideFile(t, "symbol", "../outside.png", func(t *testing.T, d savedSide) {
		for field, change := range map[string]func(b map[string]any){
			"title":  func(b map[string]any) { b["title"] = strings.Repeat("W", 40) },
			"color":  func(b map[string]any) { b["color"] = "red" },
			"action": func(b map[string]any) { b["steps"] = []any{} },
		} {
			side := d.read()
			change(side["buttons"].([]any)[0].(map[string]any))
			res := d.save(side)
			bad, _ := res["errors"].([]any)
			if res["ok"] != false || len(bad) != 1 || bad[0].(map[string]any)["field"] != field || bad[0].(map[string]any)["position"] != float64(0) {
				t.Errorf("%s: %v", field, res)
			}
		}
	})
}

func TestALockPictureOutsideTheFolderStopsNoSave(t *testing.T) {
	s, _, _ := twoProfiles(t)
	outsideFiles(t, s.d.Dir)
	handWritten(t, s, layout.PadSettingsFile, "brightness = 50\nlock_picture = \"../outside.png\"\n")
	save := func(brightness int, lock string, zoom any) map[string]any {
		return call(t, s, "saveDisplayPad", js(t, map[string]any{"brightness": brightness, "lockPicture": lock, "lockZoom": zoom}))
	}
	if res := save(70, "../outside.png", nil); res["ok"] != true {
		t.Fatalf("the brightness: %v", res)
	}
	if res := save(70, "../outside.png", picture.MaxZoom); res["ok"] != true {
		t.Errorf("the zoom: %v", res)
	}
	if now := padState(s.d.Dir, s.pad); now.Brightness != 70 || now.LockPicture != "../outside.png" || now.LoadError != "" {
		t.Errorf("the settings: %+v", now)
	}
	if res := save(70, "media/../../outside.png", nil); res["ok"] != false || res["error"] != `picture file "media/../../outside.png" is outside the configuration folder` {
		t.Errorf("another one: %v", res)
	}
	if res := save(70, "", nil); res["ok"] != true {
		t.Errorf("taking it away: %v", res)
	}
	if res := save(70, "../outside.png", nil); res["ok"] != false {
		t.Errorf("it is taken again after it was gone: %v", res)
	}
}
