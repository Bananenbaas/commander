// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func padService(t *testing.T) (*Service, *atomic.Int32) {
	t.Helper()
	var reloads atomic.Int32
	d := (&fake{}).deps(writeFolder(t))
	d.PadReload = func() { reloads.Add(1) }
	return newService(t, d), &reloads
}

func padEntryOf(m map[string]any) map[string]any {
	for _, d := range m["devices"].([]any) {
		if e := d.(map[string]any); e["id"] == "displaypad" {
			return e
		}
	}
	return nil
}

func TestStateListsTheDisplayPad(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	m := call(t, s, "state", "")
	if padEntryOf(m) != nil || m["displaypad"] != nil {
		t.Fatalf("a Commander without a DisplayPad loop lists one: %v", m["devices"])
	}

	s, _ = padService(t)
	m = call(t, s, "state", "")
	if e := padEntryOf(m); e == nil || e["known"] != false || e["connected"] != false || e["name"] != "DisplayPad" {
		t.Fatalf("before anything: %v", e)
	}
	s.SetPad(displaypad.Status{Connected: true})
	m = call(t, s, "state", "")
	if e := padEntryOf(m); e["known"] != true || e["connected"] != true || e["held"] != nil {
		t.Fatalf("connected: %v", e)
	}
	s.SetPad(displaypad.Status{BaseCamp: true})
	m = call(t, s, "state", "")
	p := m["displaypad"].(map[string]any)
	if e := padEntryOf(m); e["known"] != true || e["connected"] != false || e["held"] != true || p["baseCamp"] != true || p["brightness"] != float64(-1) {
		t.Fatalf("with Base Camp: %v, %v", e, p)
	}
	s.SetPad(displaypad.Status{})
	if e := padEntryOf(call(t, s, "state", "")); e["held"] != nil {
		t.Fatalf("unplugged and free: %v", e)
	}
}

func TestStateKnowsTheDisplayPadFromItsFolder(t *testing.T) {
	s, _ := padService(t)
	if err := os.MkdirAll(filepath.Join(s.d.Dir, "devices", "displaypad"), 0o700); err != nil {
		t.Fatal(err)
	}
	if e := padEntryOf(call(t, s, "state", "")); e["known"] != true {
		t.Fatalf("with devices/displaypad/: %v", e)
	}
}

func TestStateKnowsTheDisplayPadFromItsSettings(t *testing.T) {
	s, _ := padService(t)
	file := filepath.Join(s.d.Dir, "devices", "displaypad", "settings.toml")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("brightness = 40\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := call(t, s, "state", "")
	if e := padEntryOf(m); e["known"] != true {
		t.Fatalf("with only a settings file: %v", e)
	}
	if p := m["displaypad"].(map[string]any); p["brightness"] != float64(40) || p["loadError"] != "" {
		t.Fatalf("state %v", p)
	}
}

func TestPadCallsWithoutALoop(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	if _, err := s.Handle(t.Context(), "saveDisplayPad", []byte(`{"brightness":10,"lockPicture":""}`)); err == nil {
		t.Fatal("saveDisplayPad answered without a DisplayPad loop")
	}
}

func TestPadButtonsRoundTrip(t *testing.T) {
	s, reloads := padService(t)
	m := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"profiles/sc.toml"}`)
	if m["file"] != "devices/displaypad/profiles/sc.toml" || len(m["buttons"].([]any)) != 0 {
		t.Fatalf("an empty game profile: %v", m)
	}
	save := `{"device":"displaypad","profile":"profiles/sc.toml","version":"` + m["version"].(string) + `","buttons":[
		{"page":1,"position":7,"title":"Gear","color":"#FF0000","steps":[{"keys":["N"]}],"hold":false,"confirmMs":0},
		{"page":1,"position":11,"title":"Talk","steps":[{"keys":["T"]}],"hold":true}]}`
	res := call(t, s, "saveDeviceProfile", save)
	if res["ok"] != true || res["change"] != "reload" || res["connected"] != false {
		t.Fatalf("save: %v", res)
	}
	if reloads.Load() != 1 {
		t.Fatalf("%d reloads after a save, want 1", reloads.Load())
	}
	pad, err := layout.LoadPad(s.d.Dir, nil)
	if err != nil || len(pad.Buttons["sc.toml"]) != 2 {
		t.Fatalf("the saved file: %+v, %v", pad, err)
	}
	m = call(t, s, "deviceProfile", `{"device":"displaypad","profile":"profiles/sc.toml"}`)
	bs := m["buttons"].([]any)
	if len(bs) != 2 || bs[1].(map[string]any)["hold"] != true || bs[0].(map[string]any)["position"] != float64(7) {
		t.Fatalf("read back: %v", bs)
	}
	res = call(t, s, "saveDeviceProfile", save)
	if res["ok"] != false || res["changed"] != true {
		t.Fatalf("a save from an old version: %v", res)
	}
	m = call(t, s, "deviceProfile", `{"device":"displaypad","profile":"desktop"}`)
	if m["file"] != "devices/displaypad/profiles/desktop.toml" {
		t.Fatalf("desktop: %v", m)
	}
}

func TestGameProfileSaysWhoseDisplayPadButtons(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	if m := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`); m["displaypad"] != nil {
		t.Fatalf("without a DisplayPad loop: %v", m["displaypad"])
	}
	s, _ = padService(t)
	if m := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`); m["displaypad"] != "desktop-none" {
		t.Fatalf("without buttons, Desktop without them too: %v", m["displaypad"])
	}
	if m := call(t, s, "gameProfile", `{"id":""}`); m["displaypad"] != "desktop-none" {
		t.Fatalf("a new game profile, Desktop without buttons: %v", m["displaypad"])
	}
	saver := func(profile string) func(buttons string) {
		m := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"`+profile+`"}`)
		return func(buttons string) {
			t.Helper()
			res := call(t, s, "saveDeviceProfile", `{"device":"displaypad","profile":"`+profile+`","version":"`+m["version"].(string)+`","buttons":[`+buttons+`]}`)
			if res["ok"] != true {
				t.Fatalf("save: %v", res)
			}
			m["version"] = res["version"]
		}
	}
	saver("desktop")(`{"page":1,"position":0,"title":"Map","steps":[{"keys":["M"]}]}`)
	if m := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`); m["displaypad"] != "desktop" {
		t.Fatalf("without buttons: %v", m["displaypad"])
	}
	if m := call(t, s, "gameProfile", `{"id":""}`); m["displaypad"] != "desktop" {
		t.Fatalf("a new game profile: %v", m["displaypad"])
	}
	if m := call(t, s, "gameProfile", `{"id":"desktop"}`); m["displaypad"] != nil {
		t.Fatalf("Desktop: %v", m["displaypad"])
	}
	save := saver("profiles/sc.toml")
	save(`{"page":1,"position":7,"title":"Gear","steps":[{"keys":["N"]}]}`)
	if m := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`); m["displaypad"] != "own" {
		t.Fatalf("with one button: %v", m["displaypad"])
	}
	save(``)
	if m := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`); m["displaypad"] != "desktop" {
		t.Fatalf("with its buttons removed: %v", m["displaypad"])
	}
}

func TestPadButtonErrors(t *testing.T) {
	s, reloads := padService(t)
	m := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"desktop"}`)
	res := call(t, s, "saveDeviceProfile", `{"device":"displaypad","profile":"desktop","version":"`+m["version"].(string)+`","buttons":[
		{"page":1,"position":12,"steps":[{"keys":["N"]}]},
		{"page":1,"position":3,"steps":[{"keys":["NoSuchKey"]}]}]}`)
	errs, _ := res["errors"].([]any)
	if res["ok"] != false || len(errs) != 2 {
		t.Fatalf("answer %v", res)
	}
	if e := errs[0].(map[string]any); e["field"] != "position" || e["position"] != float64(12) {
		t.Errorf("first error %v", e)
	}
	if e := errs[1].(map[string]any); e["field"] != "action" || e["step"] != float64(0) {
		t.Errorf("second error %v", e)
	}
	if reloads.Load() != 0 {
		t.Fatal("a refused save reloaded")
	}
	if _, err := s.Handle(t.Context(), "deviceProfile", []byte(`{"device":"displaypad","profile":"profiles/none.toml"}`)); err == nil {
		t.Fatal("an unknown game profile was answered")
	}
}

func TestPadTitleThatDoesNotFit(t *testing.T) {
	s, reloads := padService(t)
	version := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"desktop"}`)["version"].(string)
	side := `{"device":"displaypad","profile":"desktop","version":"` + version + `","buttons":[
		{"page":1,"position":4,"title":"` + strings.Repeat("W", 40) + `\n85%","steps":[{"keys":["N"]}]}]}`
	for name, args := range map[string]string{"saveDeviceProfile": side, "saveDeviceProfiles": `{"sides":[` + side + `]}`} {
		res := call(t, s, name, args)
		errs, _ := res["errors"].([]any)
		if res["ok"] != false || len(errs) != 1 {
			t.Errorf("%s: %v", name, res)
			continue
		}
		want := map[string]any{"page": float64(1), "position": float64(4), "field": "title", "step": float64(-1), "message": tooLong}
		if !reflect.DeepEqual(errs[0], want) {
			t.Errorf("%s: %v, want %v", name, errs[0], want)
		}
	}
	if reloads.Load() != 0 {
		t.Error("a refused save reloaded")
	}
}

func TestSaveDisplayPad(t *testing.T) {
	s, reloads := padService(t)
	res := call(t, s, "saveDisplayPad", `{"brightness":35,"lockPicture":""}`)
	if res["ok"] != true || reloads.Load() != 1 {
		t.Fatalf("save: %v, %d reloads", res, reloads.Load())
	}
	p := call(t, s, "state", "")["displaypad"].(map[string]any)
	if p["brightness"] != float64(35) || p["lockPicture"] != "" || p["loadError"] != "" {
		t.Fatalf("state %v", p)
	}
	for _, part := range []string{`{"brightness":20}`, `{"lockPicture":""}`} {
		if res := call(t, s, "saveDisplayPad", part); res["ok"] != true {
			t.Errorf("%s: %v", part, res)
		}
	}
	if p := call(t, s, "state", "")["displaypad"].(map[string]any); p["brightness"] != float64(20) {
		t.Errorf("the brightness after a save of the lock picture alone: %v", p)
	}
	for _, bad := range []string{`{"brightness":101,"lockPicture":""}`, `{"brightness":-1}`, `{}`, `{"lockZoom":2}`} {
		if _, err := s.Handle(t.Context(), "saveDisplayPad", []byte(bad)); err == nil {
			t.Errorf("%s was saved", bad)
		}
	}
	res = call(t, s, "saveDisplayPad", `{"brightness":35,"lockPicture":"media/pictures/gone.png"}`)
	if res["ok"] != false || !strings.Contains(res["error"].(string), "gone.png") {
		t.Fatalf("a missing picture: %v", res)
	}
}

func TestRenderButtonForTheDisplayPad(t *testing.T) {
	s, _ := padService(t)
	m := call(t, s, "renderButton", `{"device":"displaypad","button":{"page":0,"position":4,"title":"Gear","color":"#00AAFF"}}`)
	data, ok := strings.CutPrefix(m["png"].(string), "data:image/png;base64,")
	if !ok {
		t.Fatalf("answer %v", m)
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 102 || b.Dy() != 102 {
		t.Fatalf("a DisplayPad picture of %v", b)
	}
}

func TestPadFileOfAFolderThatDoesNotLoad(t *testing.T) {
	s, _ := padService(t)
	s.d.Load = func(string) (*layout.Config, error) { return nil, os.ErrInvalid }
	for _, id := range []string{"desktop", "profiles/desktop.toml"} {
		if file, err := s.padFileOf(id); err != nil || file != "desktop.toml" {
			t.Errorf("%s: %q, %v", id, file, err)
		}
	}
	if file, err := s.padFileOf("profiles/sc.toml"); err == nil {
		t.Errorf("profiles/sc.toml: %q, want an error", file)
	}
}
