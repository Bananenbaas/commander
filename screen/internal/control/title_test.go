// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestTitleFieldsThroughTheWindow(t *testing.T) {
	x, y := 0.25, 0.75
	fb := layout.FileButton{Page: 1, Position: 0, Title: "T", TitleX: &x, TitleY: &y, TitleSize: "small", Font: "media/fonts/a.ttf", Action: []string{"A"}}
	b, err := fromFile(fb)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(b)
	for _, want := range []string{`"titleX":0.25`, `"titleY":0.75`, `"titleSize":"small"`, `"font":"media/fonts/a.ttf"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("json lacks %s: %s", want, raw)
		}
	}
	back, err := toFile(b)
	if err != nil || !reflect.DeepEqual(back, fb) {
		t.Errorf("toFile: %+v, %v", back, err)
	}
	plain, _ := fromFile(layout.FileButton{Page: 1, Action: []string{"A"}})
	raw, _ = json.Marshal(plain)
	if !strings.Contains(string(raw), `"titleX":null,"titleY":null,"titleSize":"","font":""`) {
		t.Errorf("json without the fields: %s", raw)
	}
}

func TestSaveTitlePlaceApplies(t *testing.T) {
	s, dir, c := buttonDeps(t)
	p := profileCall(t, s)
	m := call(t, s, "saveDeviceProfile", saveArgs(t, p, p["version"].(string), func(b []any) {
		btn := b[0].(map[string]any)
		btn["titleX"], btn["titleY"], btn["titleSize"], btn["font"] = 0.5, 0.25, "large", "Orbitron"
	}))
	if m["ok"] != true || m["change"] != "apply" || c.apply != 1 {
		t.Fatalf("save: %v %+v", m, *c)
	}
	data, err := os.ReadFile(filepath.Join(dir, deskRel))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"title_x = 0.5\n", "title_y = 0.25\n", `title_size = "large"`, `font = "Orbitron"`} {
		if !strings.Contains(strings.ReplaceAll(string(data), "\r", ""), want) {
			t.Errorf("file lacks %q:\n%s", want, data)
		}
	}
	p = profileCall(t, s)
	m = call(t, s, "saveDeviceProfile", saveArgs(t, p, p["version"].(string), func(b []any) {
		b[0].(map[string]any)["titleX"] = 1.5
	}))
	errs, _ := m["errors"].([]any)
	if m["ok"] != false || len(errs) != 1 || errs[0].(map[string]any)["field"] != "title" {
		t.Fatalf("out of the picture: %v", m)
	}
}

func TestImportFontCall(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	font, err := os.ReadFile(filepath.Join("..", "picture", "fonts", "Rajdhani-SemiBold.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "My Font.ttf")
	if err := os.WriteFile(src, font, 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"path": src})
	if m := call(t, s, "importFont", string(args)); m["path"] != "media/fonts/my-font.ttf" {
		t.Fatalf("answer: %v", m)
	}
	if _, err := os.Stat(filepath.Join(dir, "media", "fonts", "my-font.ttf")); err != nil {
		t.Error(err)
	}
	bad := filepath.Join(t.TempDir(), "bad.ttf")
	if err := os.WriteFile(bad, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ = json.Marshal(map[string]string{"path": bad})
	_, err = s.Handle(context.Background(), "importFont", args)
	if err == nil || err.Error() != "importFont: Could not use this font file." {
		t.Errorf("a text file: %v", err)
	}
}

func TestRenderButtonWithABadFont(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	if err := os.MkdirAll(filepath.Join(dir, "media", "fonts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "media", "fonts", "bad.ttf"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, device := range []string{"", `"device":"displaypad",`} {
		_, err := s.Handle(context.Background(), "renderButton", json.RawMessage(`{`+device+`"button":{"page":1,"position":0,"title":"Gear","color":"#FF0000","font":"media/fonts/bad.ttf"}}`))
		if err == nil || !strings.HasSuffix(err.Error(), "Could not use this font file.") {
			t.Errorf("%s: %v", device, err)
		}
	}
	m := call(t, s, "renderButton", `{"button":{"page":1,"position":0,"title":"Gear","color":"#FF0000","titleX":0.5,"titleY":0.5,"titleSize":"small","font":"Share Tech Mono"}}`)
	if img := decodeDataURL(t, m["png"]); img.Bounds().Dx() != 142 {
		t.Errorf("size %v", img.Bounds())
	}
}

func TestANameAndAValueThroughTheWindow(t *testing.T) {
	const title = "Speed\n163 m/s"
	s, dir, _ := buttonDeps(t)
	p := profileCall(t, s)
	m := call(t, s, "saveDeviceProfile", saveArgs(t, p, p["version"].(string), func(b []any) { b[0].(map[string]any)["title"] = title }))
	if m["ok"] != true {
		t.Fatalf("save: %v", m)
	}
	if got := profileCall(t, s)["buttons"].([]any)[0].(map[string]any)["title"]; got != title {
		t.Errorf("the title came back as %q", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, deskRel))
	if err != nil || !strings.Contains(string(data), `title = "Speed\n163 m/s"`) {
		t.Errorf("%v, the file:\n%s", err, data)
	}
	draw := func(device, title string) any {
		args, _ := json.Marshal(map[string]any{"device": device, "button": map[string]any{"page": 1, "position": 0, "title": title}})
		return call(t, s, "renderButton", string(args))["png"]
	}
	for _, device := range []string{"kb7", "displaypad"} {
		if two := draw(device, title); two == draw(device, "Speed163 m/s") || two == draw(device, "Speed 163 m/s") {
			t.Errorf("%s draws the name and the value on one line", device)
		}
		if draw(device, "Speed\n") != draw(device, "Speed") {
			t.Errorf("%s doesn't draw a name without a value as a title", device)
		}
	}
	args, _ := json.Marshal(map[string]any{"button": map[string]any{"page": 1, "position": 0, "title": strings.Repeat("W", 40) + "\n85%"}})
	if _, err := s.Handle(context.Background(), "renderButton", args); err == nil {
		t.Error("a name that doesn't fit was drawn")
	}
}
