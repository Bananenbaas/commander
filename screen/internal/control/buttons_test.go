// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/bridge"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

type counts struct{ reload, apply int }

func buttonDeps(t *testing.T) (*Service, string, *counts) {
	t.Helper()
	dir := writeFolder(t)
	rewrite(t, dir)
	c := &counts{}
	d := (&fake{}).deps(dir)
	d.Reload = func() { c.reload++ }
	d.Apply = func() { c.apply++ }
	return newService(t, d), dir, c
}

func profileCall(t *testing.T, s *Service) map[string]any {
	t.Helper()
	return call(t, s, "deviceProfile", `{"device":"kb7","profile":0}`)
}

func saveArgs(t *testing.T, p map[string]any, version string, edit func(b []any)) string {
	t.Helper()
	b := p["buttons"].([]any)
	if edit != nil {
		edit(b)
	}
	out, err := json.Marshal(map[string]any{"device": "kb7", "profile": 0, "version": version, "buttons": b})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestDeviceProfile(t *testing.T) {
	s, _, _ := buttonDeps(t)
	m := profileCall(t, s)
	if m["device"] != "kb7" || m["profile"] != float64(0) || m["pictureSlots"] != float64(15) || m["picturesUsed"] != float64(2) {
		t.Errorf("head: %v", m)
	}
	if v, _ := m["version"].(string); len(v) != 16 {
		t.Errorf("version %q", m["version"])
	}
	if st, ok := m["states"].([]any); !ok || len(st) != 0 {
		t.Errorf("states %v", m["states"])
	}
	bs := m["buttons"].([]any)
	if len(bs) != 2 {
		t.Fatalf("buttons: %v", bs)
	}
	b := bs[0].(map[string]any)
	if b["title"] != "Browser" || b["symbol"] != "" || b["picture"] != "" || b["hold"] != false || b["confirmMs"] != float64(0) {
		t.Errorf("button: %v", b)
	}
	if !reflect.DeepEqual(b["steps"], []any{map[string]any{"keys": []any{"A"}}}) {
		t.Errorf("steps: %v", b["steps"])
	}
}

func TestDeviceProfileErrors(t *testing.T) {
	s, _, _ := buttonDeps(t)
	for _, args := range []string{`{"device":"mouse","profile":0}`, `{"device":"kb7","profile":3}`, `{"device":"kb7","profile":9}`} {
		if _, err := s.Handle(context.Background(), "deviceProfile", json.RawMessage(args)); err == nil {
			t.Errorf("%s: no error", args)
		}
	}
	if _, err := s.Handle(context.Background(), "deviceProfile", json.RawMessage(`{"device":"mouse","profile":0}`)); err == nil || !strings.Contains(err.Error(), "unknown device") {
		t.Errorf("device error: %v", err)
	}
}

func TestSaveTitleAppliesStepReloads(t *testing.T) {
	s, dir, c := buttonDeps(t)
	p := profileCall(t, s)
	v := p["version"].(string)

	m := call(t, s, "saveDeviceProfile", saveArgs(t, p, v, func(b []any) { b[0].(map[string]any)["title"] = "Web" }))
	if m["ok"] != true || m["change"] != "apply" || c.apply != 1 || c.reload != 0 {
		t.Fatalf("title: %v %+v", m, *c)
	}
	if m["version"] == v || m["migrated"] != false {
		t.Errorf("answer: %v", m)
	}
	if b, ok := m["backups"].([]any); !ok || len(b) != 0 {
		t.Errorf("backups (the file is Commander's own): %v", m["backups"])
	}
	data, err := os.ReadFile(filepath.Join(dir, deskRel))
	if err != nil || !strings.Contains(string(data), `title = "Web"`) {
		t.Errorf("file: %v\n%s", err, data)
	}

	p = profileCall(t, s)
	if p["version"] != m["version"] {
		t.Errorf("version after save %v, answer %v", p["version"], m["version"])
	}
	m = call(t, s, "saveDeviceProfile", saveArgs(t, p, p["version"].(string), func(b []any) {
		b[1].(map[string]any)["steps"] = []any{map[string]any{"keys": []any{"LCtrl", "C"}}}
	}))
	if m["ok"] != true || m["change"] != "reload" || c.apply != 1 || c.reload != 1 {
		t.Fatalf("step: %v %+v", m, *c)
	}
}

func TestSaveStale(t *testing.T) {
	s, dir, c := buttonDeps(t)
	p := profileCall(t, s)
	f := filepath.Join(dir, deskRel)
	data, _ := os.ReadFile(f)
	if err := os.WriteFile(f, append(data, "\n[[button]]\npage = 3\nposition = 0\naction = [\"A\"]\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	m := call(t, s, "saveDeviceProfile", saveArgs(t, p, p["version"].(string), nil))
	if m["ok"] != false || m["changed"] != true || m["error"] != "This profile was changed outside Commander since you opened it." {
		t.Errorf("answer: %v", m)
	}
	if c.apply+c.reload != 0 {
		t.Errorf("called %+v", *c)
	}
}

func TestSaveBadColor(t *testing.T) {
	s, dir, c := buttonDeps(t)
	p := profileCall(t, s)
	before, _ := os.ReadFile(filepath.Join(dir, deskRel))
	m := call(t, s, "saveDeviceProfile", saveArgs(t, p, p["version"].(string), func(b []any) { b[1].(map[string]any)["color"] = "red" }))
	errs, _ := m["errors"].([]any)
	if m["ok"] != false || len(errs) != 1 {
		t.Fatalf("answer: %v", m)
	}
	e := errs[0].(map[string]any)
	if e["field"] != "color" || e["page"] != float64(1) || e["position"] != float64(1) || e["step"] != float64(-1) || e["message"] == "" {
		t.Errorf("error: %v", e)
	}
	after, _ := os.ReadFile(filepath.Join(dir, deskRel))
	if !bytes.Equal(before, after) || c.apply+c.reload != 0 {
		t.Error("a refused save changed something")
	}
}

func TestSaveBadStep(t *testing.T) {
	s, _, _ := buttonDeps(t)
	p := profileCall(t, s)
	m := call(t, s, "saveDeviceProfile", saveArgs(t, p, p["version"].(string), func(b []any) {
		b[0].(map[string]any)["steps"] = []any{
			map[string]any{"keys": []any{"A"}},
			map[string]any{"waitMs": 0},
		}
	}))
	errs, _ := m["errors"].([]any)
	if m["ok"] != false || len(errs) != 1 {
		t.Fatalf("answer: %v", m)
	}
	e := errs[0].(map[string]any)
	if e["field"] != "action" || e["step"] != float64(1) || e["page"] != float64(1) || e["position"] != float64(0) {
		t.Errorf("error: %v", e)
	}
}

func TestSaveWithoutCallbacks(t *testing.T) {
	dir := writeFolder(t)
	s := newService(t, (&fake{}).deps(dir))
	p := profileCall(t, s)
	m := call(t, s, "saveDeviceProfile", saveArgs(t, p, p["version"].(string), func(b []any) { b[0].(map[string]any)["title"] = "Web" }))
	if m["ok"] != true {
		t.Errorf("answer: %v", m)
	}
}

func TestRenderButton(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	m := call(t, s, "renderButton", `{"button":{"page":1,"position":0,"title":"Gear","label":"","color":"#FF0000","symbol":"","picture":"","steps":[],"hold":false,"confirmMs":0,"state":""}}`)
	img := decodeDataURL(t, m["png"])
	if b := img.Bounds(); b.Dx() != picture.W || b.Dy() != picture.H || picture.W != 142 || picture.H != 148 {
		t.Errorf("size %v", b)
	}

	if err := os.MkdirAll(filepath.Join(dir, "media", "pictures"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := pngFile(t, 8, 8)
	if err := os.WriteFile(filepath.Join(dir, "media", "pictures", "x.png"), src, 0o600); err != nil {
		t.Fatal(err)
	}
	m = call(t, s, "renderButton", `{"button":{"page":1,"position":0,"title":"","label":"","color":"","symbol":"","picture":"media/pictures/x.png","steps":[],"hold":false,"confirmMs":0,"state":""}}`)
	if b := decodeDataURL(t, m["png"]).Bounds(); b.Dx() != 142 || b.Dy() != 148 {
		t.Errorf("picture size %v", b)
	}
	_, err := s.Handle(context.Background(), "renderButton", json.RawMessage(`{"button":{"page":1,"position":0,"title":"","label":"","color":"","symbol":"media/symbols/none.png","picture":"","steps":[],"hold":false,"confirmMs":0,"state":""}}`))
	if err == nil || !strings.Contains(err.Error(), "none.png is missing.") {
		t.Errorf("missing symbol: %v", err)
	}
	_, err = s.Handle(context.Background(), "renderButton", json.RawMessage(`{"button":{"page":1,"position":0,"title":"","label":"","color":"nope","symbol":"","picture":"","steps":[],"hold":false,"confirmMs":0,"state":""}}`))
	if err == nil || !strings.Contains(err.Error(), "color") {
		t.Errorf("bad color: %v", err)
	}
}

func TestRenderButtonLarge(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	if err := os.MkdirAll(filepath.Join(dir, "media", "pictures"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "media", "pictures", "x.png"), pngFile(t, 8, 8), 0o600); err != nil {
		t.Fatal(err)
	}
	for device, want := range map[string]image.Point{"kb7": {X: 568, Y: 592}, "displaypad": {X: 408, Y: 408}} {
		for _, look := range []string{`"title":"Gear"`, `"picture":"media/pictures/x.png"`} {
			args := `{"device":"` + device + `","button":{"page":1,"position":0,` + look + `}`
			small, large := call(t, s, "renderButton", args+`}`), call(t, s, "renderButton", args+`,"large":true}`)
			if got := decodeDataURL(t, large["png"]).Bounds().Size(); got != want {
				t.Errorf("%s with %s: %v, want %v", device, look, got, want)
			}
			if !reflect.DeepEqual(small["picture"], large["picture"]) {
				t.Errorf("%s with %s: the frame is %v, and %v for the small picture", device, look, large["picture"], small["picture"])
			}
		}
	}
}

func TestRenderButtonLargeFitsInOneLine(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	if err := os.MkdirAll(filepath.Join(dir, "media", "pictures"), 0o755); err != nil {
		t.Fatal(err)
	}
	noise := image.NewNRGBA(image.Rect(0, 0, 1200, 1200))
	rand.New(rand.NewSource(1)).Read(noise.Pix)
	for _, name := range []string{"partly clear", "opaque"} {
		if name == "opaque" {
			for i := 3; i < len(noise.Pix); i += 4 {
				noise.Pix[i] = 0xFF
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, noise); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "media", "pictures", "noise.png"), buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, device := range []string{"kb7", "displaypad"} {
			for _, zoom := range []string{"1", "3"} {
				out, err := s.Handle(context.Background(), "renderButton", json.RawMessage(
					`{"device":"`+device+`","large":true,"button":{"page":1,"position":0,"picture":"media/pictures/noise.png","pictureZoom":`+zoom+`}}`))
				if err != nil {
					t.Fatal(err)
				}
				result, err := json.Marshal(out)
				if err != nil {
					t.Fatal(err)
				}
				line, err := json.Marshal(bridge.Message{ID: math.MaxInt64, Result: result})
				if err != nil {
					t.Fatal(err)
				}
				if len(line) > bridge.MaxLine {
					t.Errorf("%s, %s, zoom %s: %d bytes, and a line takes %d", device, name, zoom, len(line), bridge.MaxLine)
				}
				got := decodeDataURL(t, out.(map[string]any)["png"]).Bounds().Size()
				if device == "kb7" && (got.X <= 2*picture.W || got.X*picture.H != got.Y*picture.W) {
					t.Errorf("%s, zoom %s: %v is not a sharp picture in the shape of a button", name, zoom, got)
				}
			}
		}
	}
}

func decodeDataURL(t *testing.T, v any) image.Image {
	t.Helper()
	str, _ := v.(string)
	rest, ok := strings.CutPrefix(str, "data:image/png;base64,")
	if !ok {
		t.Fatalf("not a PNG data URL: %.40q", str)
	}
	raw, err := base64.StdEncoding.DecodeString(rest)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestImportPictureCall(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	src := filepath.Join(t.TempDir(), "Landing.png")
	if err := os.WriteFile(src, pngFile(t, 4, 4), 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"path": src, "kind": "picture"})
	m := call(t, s, "importPicture", string(args))
	if m["path"] != "media/pictures/landing.png" {
		t.Fatalf("answer: %v", m)
	}
	if m = call(t, s, "importPicture", string(args)); m["path"] != "media/pictures/landing.png" {
		t.Errorf("same bytes: %v", m)
	}
	if e, _ := os.ReadDir(filepath.Join(dir, "media", "pictures")); len(e) != 1 {
		t.Errorf("media/pictures/ holds %d files", len(e))
	}
	txt := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(txt, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ = json.Marshal(map[string]string{"path": txt, "kind": "picture"})
	if _, err := s.Handle(context.Background(), "importPicture", args); err == nil {
		t.Error("a text file was imported")
	}
}

func TestPictureTextJSON(t *testing.T) {
	var b buttonJSON
	if err := json.Unmarshal([]byte(`{"page":1,"picture":"p.png","pictureText":true}`), &b); err != nil {
		t.Fatal(err)
	}
	f, err := toFile(b)
	if err != nil || !f.PictureText {
		t.Fatalf("file %+v, %v", f, err)
	}
	back, err := fromFile(layout.PadButtonOf(f).File())
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(back)
	if err != nil || !strings.Contains(string(data), `"pictureText":true`) {
		t.Fatalf("%s, %v", data, err)
	}
}

func TestButtonRoundTrip(t *testing.T) {
	fb := layout.FileButton{
		Page: 2, Position: 5, Title: "T", Label: "L", Color: "#00AAFF80", Symbol: "media/symbols/s.png",
		Action: []string{"LCtrl+A", "wait 600ms", `run "C:\Program Files\x.exe" -a`, "open https://example.com"},
		State:  "caps", Confirm: "hold 700ms",
	}
	b, err := fromFile(fb)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Steps) != 4 || b.ConfirmMs != 700 || b.Hold {
		t.Fatalf("fromFile: %+v", b)
	}
	if !reflect.DeepEqual(b.Steps[0].Keys, []string{"LCtrl", "A"}) || *b.Steps[1].WaitMs != 600 ||
		*b.Steps[2].Run != `C:\Program Files\x.exe` || !reflect.DeepEqual(b.Steps[2].Args, []string{"-a"}) ||
		*b.Steps[3].Open != "https://example.com" {
		t.Errorf("steps: %+v", b.Steps)
	}
	back, err := toFile(b)
	if err != nil || !reflect.DeepEqual(back, fb) {
		t.Errorf("toFile: %+v, %v\nwant %+v", back, err, fb)
	}

	hold, err := fromFile(layout.FileButton{Page: 1, Action: []string{"LShift"}, Mode: "hold", Color: "#aabbcc"})
	if err != nil || !hold.Hold || hold.Color != "#AABBCC" {
		t.Errorf("hold: %+v, %v", hold, err)
	}
	if fb, err = toFile(hold); err != nil || fb.Mode != "hold" || fb.Confirm != "" {
		t.Errorf("hold back: %+v, %v", fb, err)
	}

	empty, _ := fromFile(layout.FileButton{Page: 1, Action: nil, State: "x"})
	raw, _ := json.Marshal(empty)
	if !strings.Contains(string(raw), `"steps":[]`) {
		t.Errorf("json: %s", raw)
	}
	run := ""
	raw, _ = json.Marshal(stepJSON{Run: &run})
	if string(raw) != `{"args":[],"run":""}` {
		t.Errorf("run step: %s", raw)
	}
}

func TestPluginButtonRoundTrip(t *testing.T) {
	fb := layout.FileButton{
		Page: 1, Position: 2, Plugin: "sc", PluginValue: "shields", PluginText: new("S {value}"),
		Action: []string{"plugin sc gear"},
	}
	b, err := fromFile(fb)
	if err != nil {
		t.Fatal(err)
	}
	if b.Plugin != "sc" || b.PluginValue != "shields" || b.PluginText != "S {value}" || len(b.Steps) != 1 || *b.Steps[0].Plugin != "sc" || b.Steps[0].Action != "gear" {
		t.Fatalf("fromFile: %+v", b)
	}
	raw, _ := json.Marshal(b.Steps[0])
	if string(raw) != `{"action":"gear","plugin":"sc"}` {
		t.Errorf("plugin step: %s", raw)
	}
	back, err := toFile(b)
	if err != nil || !reflect.DeepEqual(back, fb) {
		t.Errorf("toFile: %+v, %v\nwant %+v", back, err, fb)
	}
}

func TestPluginTextInTheWindow(t *testing.T) {
	for name, c := range map[string]struct {
		plugin string
		file   *string
		window string
		back   *string
	}{
		"no text":          {"sc", new(""), "{value}", nil},
		"a text":           {"sc", new("Gear {value}"), "Gear {value}", new("Gear {value}")},
		"nothing is said":  {"sc", nil, "{value}", new("{value}")},
		"without a plugin": {"", nil, "", nil},
	} {
		fb := layout.FileButton{Page: 1, Plugin: c.plugin, PluginText: c.file}
		if c.plugin != "" {
			fb.PluginValue = "gear"
		}
		b, err := fromFile(fb)
		if err != nil || b.PluginText != c.window || b.HideTitle != (name == "no text") {
			t.Errorf("%s: the window has %q, %v, want %q", name, b.PluginText, err, c.window)
		}
		back, err := toFile(b)
		if err != nil || !reflect.DeepEqual(back.PluginText, c.back) {
			t.Errorf("%s: saved as %+v, %v", name, back, err)
		}
	}
}

func TestSavingAValueWithoutItsText(t *testing.T) {
	s, _ := padService(t)
	seen := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"desktop"}`)
	button := func(position int, text string) string {
		return fmt.Sprintf(`{"page":1,"position":%d,"title":"","color":"#FF0000","steps":[],"plugin":"sc","pluginValue":"gear","pluginText":%q}`, position, text)
	}
	saved := call(t, s, "saveDeviceProfile", fmt.Sprintf(`{"device":"displaypad","profile":"desktop","version":%q,"buttons":[%s,%s]}`, seen["version"], button(0, ""), button(1, "{value}")))
	if saved["ok"] != true {
		t.Fatalf("saved: %v", saved)
	}
	data, err := os.ReadFile(filepath.Join(s.d.Dir, "devices", "displaypad", "profiles", "desktop.toml"))
	if err != nil || strings.Count(string(data), "hide_title = true\n") != 1 || strings.Contains(string(data), "plugin_text = \"\"") || strings.Count(string(data), "plugin_text = \"{value}\"\n") != 1 {
		t.Fatalf("the file: %v\n%s", err, data)
	}
	again := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"desktop"}`)["buttons"].([]any)
	if got := again[0].(map[string]any); got["pluginText"] != "{value}" || got["hideTitle"] != true {
		t.Errorf("opened again with %v", got)
	}
	if got := again[1].(map[string]any)["pluginText"]; got != "{value}" {
		t.Errorf("the other one opened again with %q", got)
	}
}

func TestGameStepRoundTrip(t *testing.T) {
	fb := layout.FileButton{Page: 1, Position: 4, Action: []string{"game Star Citizen", "LCtrl+A"}}
	b, err := fromFile(fb)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Steps) != 2 || b.Steps[0].Game == nil || *b.Steps[0].Game != "Star Citizen" {
		t.Fatalf("fromFile: %+v", b)
	}
	raw, _ := json.Marshal(b.Steps[0])
	if string(raw) != `{"game":"Star Citizen"}` {
		t.Errorf("game step: %s", raw)
	}
	back, err := toFile(b)
	if err != nil || !reflect.DeepEqual(back, fb) {
		t.Errorf("toFile: %+v, %v\nwant %+v", back, err, fb)
	}
	var sent buttonJSON
	if err := json.Unmarshal([]byte(`{"page":1,"position":0,"steps":[{"game":"Desktop"}]}`), &sent); err != nil {
		t.Fatal(err)
	}
	if fb, err := toFile(sent); err != nil || !reflect.DeepEqual(fb.Action, []string{"game Desktop"}) {
		t.Errorf("from the window: %+v, %v", fb, err)
	}
	empty := ""
	_, err = toFile(buttonJSON{Steps: []stepJSON{{}, {Game: &empty}}})
	if fe, ok := err.(*layout.FieldError); !ok || fe.Field != "action" {
		t.Errorf("an empty step: %v", err)
	}
	_, err = toFile(buttonJSON{Steps: []stepJSON{{Game: &empty}}})
	if fe, ok := err.(*layout.FieldError); !ok || fe.Field != "action" || fe.Step != 0 {
		t.Errorf("a game step without a name: %v", err)
	}
}

func TestToFileBadStep(t *testing.T) {
	_, err := toFile(buttonJSON{Steps: []stepJSON{{Keys: []string{"Nope"}}}})
	fe, ok := err.(*layout.FieldError)
	if !ok || fe.Field != "action" || fe.Step != 0 {
		t.Errorf("error: %v", err)
	}
	if _, err = toFile(buttonJSON{Steps: []stepJSON{{}}}); err == nil {
		t.Error("an empty step was accepted")
	}
}

func pngFile(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const richProfile = `
profile = 0

[light]
fps = 30

[[light.layer]]
effect = "state"
name = "gear"
toggle = "N"
start = "on"
keys = ["N"]
color = "#30E070"

[[button]]
page = 1
position = 0
title = "Gear"
label = "GEAR"
color = "#30e070"
symbol = "media/symbols/star.png"
action = ["N", "wait 200ms"]
state = "gear"
confirm = "hold 700ms"

[[button]]
page = 1
position = 1
title = "Boost"
action = ["LShift"]
mode = "hold"

[[button]]
page = 1
position = 2
title = "Lights"
state = "gear"
`

func TestSaveUnchanged(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "media", "symbols"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "media", "symbols", "star.png"), pngFile(t, 8, 8), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rich.toml"), []byte(richProfile), 0o600); err != nil {
		t.Fatal(err)
	}
	rewrite(t, dir)
	c := &counts{}
	d := (&fake{}).deps(dir)
	d.Reload = func() { c.reload++ }
	d.Apply = func() { c.apply++ }
	s := newService(t, d)

	p := profileCall(t, s)
	if !reflect.DeepEqual(p["states"], []any{"gear"}) {
		t.Errorf("states: %v", p["states"])
	}
	m := call(t, s, "saveDeviceProfile", saveArgs(t, p, p["version"].(string), nil))
	if m["ok"] != true || m["change"] != "none" || c.apply+c.reload != 0 {
		t.Fatalf("answer: %v %+v", m, *c)
	}
	again := profileCall(t, s)
	if !reflect.DeepEqual(again["buttons"], p["buttons"]) || again["version"] != m["version"] {
		t.Errorf("buttons changed by a save:\n%v\n%v", p["buttons"], again["buttons"])
	}
}

func TestSaveFailureAfterWriteReloads(t *testing.T) {
	s, _, c := buttonDeps(t)
	p := profileCall(t, s)
	v := p["version"].(string)
	orig := saveButtons
	t.Cleanup(func() { saveButtons = orig })

	saveButtons = func(string, byte, string, []layout.FileButton) (store.Result, error) {
		return store.Result{Written: true}, errors.New("disk full")
	}
	m := call(t, s, "saveDeviceProfile", saveArgs(t, p, v, nil))
	if m["ok"] != false || m["error"] != "disk full" || c.reload != 1 {
		t.Fatalf("after a partial write: %v reload=%d", m, c.reload)
	}

	saveButtons = func(string, byte, string, []layout.FileButton) (store.Result, error) {
		return store.Result{}, errors.New("disk full")
	}
	call(t, s, "saveDeviceProfile", saveArgs(t, p, v, nil))
	saveButtons = func(string, byte, string, []layout.FileButton) (store.Result, error) {
		return store.Result{}, store.ErrChanged
	}
	call(t, s, "saveDeviceProfile", saveArgs(t, p, v, nil))
	if c.reload != 1 {
		t.Errorf("reload = %d, want it unchanged by failures that wrote nothing", c.reload)
	}
}
