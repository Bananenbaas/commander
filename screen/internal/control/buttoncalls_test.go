// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/symbols"
)

func pngOf(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func putSymbol(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	rel := "media/symbols/" + name
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return rel
}

func TestSymbolsCall(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	mic, _ := symbols.Data("mic")
	before := snapshotDir(t, dir)
	m := call(t, s, "symbols", "")
	list, _ := m["symbols"].([]any)
	if len(m) != 3 || len(list) != 14 || !reflect.DeepEqual(m["of"], map[string]any{}) || !reflect.DeepEqual(m["files"], map[string]any{}) {
		t.Fatalf("symbols: %.300v", m)
	}
	for i, known := range symbols.All() {
		got := list[i].(map[string]any)
		if len(got) != 3 || got["id"] != known.ID || got["name"] != known.Name {
			t.Errorf("symbol %d: %.100v, want %v", i, got, known)
		}
		if b := decodeDataURL(t, got["png"]).Bounds(); b.Dx() != iconSide || b.Dy() != iconSide {
			t.Errorf("%s is %v", known.ID, b.Size())
		}
	}
	if after := snapshotDir(t, dir); !reflect.DeepEqual(before, after) {
		t.Error("asking for the symbols changed the folder")
	}

	renamed := putSymbol(t, dir, "voice.png", mic)
	own := putSymbol(t, dir, "mic.png", pngOf(t, 40, 20, color.NRGBA{R: 255, A: 255}))
	broken := putSymbol(t, dir, "broken.png", []byte("no picture"))
	args, _ := json.Marshal(map[string]any{"used": []string{renamed, own, broken, "media/symbols/gone.png", own, "", "media"}})
	m = call(t, s, "symbols", string(args))
	if want := map[string]any{renamed: "mic"}; !reflect.DeepEqual(m["of"], want) {
		t.Errorf("of %v, want %v", m["of"], want)
	}
	files := m["files"].(map[string]any)
	if len(files) != 2 {
		t.Fatalf("pictures of %d files, want those of %s and %s", len(files), renamed, own)
	}
	for _, path := range []string{renamed, own} {
		if b := decodeDataURL(t, files[path]).Bounds(); b.Dx() != iconSide || b.Dy() != iconSide {
			t.Errorf("%s is %v", path, b.Size())
		}
	}
	many, _ := json.Marshal(map[string]any{"used": make([]string, maxUsed+1)})
	for _, args := range []string{string(many), `{"used":"mic"}`} {
		if _, err := s.Handle(context.Background(), "symbols", json.RawMessage(args)); err == nil || !strings.HasPrefix(err.Error(), "symbols: bad arguments") {
			t.Errorf("%.40s: %v", args, err)
		}
	}
}

func TestUseSymbolCall(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	use := func(id string) any {
		t.Helper()
		return call(t, s, "useSymbol", `{"id":"`+id+`"}`)["path"]
	}
	if got := use("mic"); got != "media/symbols/mic.png" {
		t.Fatalf("path %v", got)
	}
	want, _ := symbols.Data("mic")
	if data, err := os.ReadFile(filepath.Join(dir, "media", "symbols", "mic.png")); err != nil || !bytes.Equal(data, want) {
		t.Errorf("the file is not the symbol: %v", err)
	}
	after := snapshotDir(t, dir)
	if got := use("mic"); got != "media/symbols/mic.png" || !reflect.DeepEqual(after, snapshotDir(t, dir)) {
		t.Errorf("a second time: %v, or another file came", got)
	}
	putSymbol(t, dir, "star.png", pngOf(t, 8, 8, color.NRGBA{A: 255}))
	for range 2 {
		if got := use("star"); got != "media/symbols/star-2.png" {
			t.Errorf("beside a file of the user's own: %v", got)
		}
	}
	for _, args := range []string{`{"id":"nothing"}`, `{"id":"../mic"}`, `{}`, `[]`} {
		if _, err := s.Handle(context.Background(), "useSymbol", json.RawMessage(args)); err == nil || !strings.HasPrefix(err.Error(), "useSymbol: ") {
			t.Errorf("%s: %v", args, err)
		}
	}
}

func TestASymbolOnAButtonNeedsNoNewKeyInTheFile(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	path := call(t, s, "useSymbol", `{"id":"lock"}`)["path"]
	p := profileCall(t, s)
	m := call(t, s, "saveDeviceProfile", saveArgs(t, p, p["version"].(string), func(b []any) { b[1].(map[string]any)["symbol"] = path }))
	if m["ok"] != true {
		t.Fatalf("save: %v", m)
	}
	data, err := os.ReadFile(filepath.Join(dir, deskRel))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "lock"); n != 1 || !strings.Contains(string(data), `symbol = "media/symbols/lock.png"`) {
		t.Errorf("the file names the symbol %d times:\n%s", n, data)
	}
}

func TestFitTitleCall(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	before := snapshotDir(t, dir)
	fit := func(args string) any {
		t.Helper()
		return call(t, s, "fitTitle", args)["title"]
	}
	for args, want := range map[string]string{
		`{"title":"Microsoft Flight","titleSize":"","font":""}`: "Microsoft Flight",
		`{"title":"Fuel"}`: "Fuel",
		`{"title":""}`:     "",
	} {
		if got := fit(args); got != want {
			t.Errorf("%s: %q, want %q", args, got, want)
		}
	}
	wide, small := fit(`{"title":"Microsoft Flight","font":"Orbitron"}`).(string), fit(`{"title":"Microsoft Flight","titleSize":"small","font":"Orbitron"}`).(string)
	if !strings.HasPrefix("Microsoft Flight", wide) || len(wide) >= len(small) || wide == "" {
		t.Errorf("in Orbitron %q, smaller %q", wide, small)
	}
	if after := snapshotDir(t, dir); !reflect.DeepEqual(before, after) {
		t.Error("measuring a title changed the folder")
	}
	for _, args := range []string{`{"title":"A","font":"media/fonts/gone.ttf"}`, `{"title":"A","titleSize":"huge"}`, `[]`} {
		if _, err := s.Handle(context.Background(), "fitTitle", json.RawMessage(args)); err == nil || !strings.HasPrefix(err.Error(), "fitTitle: ") {
			t.Errorf("%s: %v", args, err)
		}
	}
}

func TestFitTheNameOfAnAction(t *testing.T) {
	s, _, _ := buttonDeps(t)
	for args, want := range map[string]map[string]any{
		`{"name":true,"title":"Refuel"}`:                                                        {"title": "Refuel", "titleSize": ""},
		`{"name":true,"title":"Activate docking module 1"}`:                                     {"title": "Activate docking module 1", "titleSize": "small"},
		`{"name":true,"title":"Activate docking module 1","titleSize":"medium"}`:                {"title": "Activate\ndocking module 1", "titleSize": "medium"},
		`{"name":true,"title":"Cargo winch: lift or lower the load"}`:                           {"title": "Cargo winch\nlift or lower the load", "titleSize": ""},
		`{"name":true,"title":"Cargo winch: lift or lower the load","titleX":0.5,"titleY":0.5}`: {"title": "Cargo winch\nlift or lower the load", "titleSize": "small"},
		`{"title":"Activate docking module 1"}`:                                                 {"title": "Activate docking mod", "titleSize": ""},
	} {
		if got := call(t, s, "fitTitle", args); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, want %q", args, got, want)
		}
	}
	if _, err := s.Handle(context.Background(), "fitTitle", json.RawMessage(`{"name":true,"title":"A","font":"media/fonts/gone.ttf"}`)); err == nil || !strings.HasPrefix(err.Error(), "fitTitle: ") {
		t.Errorf("a font that is gone: %v", err)
	}
}
