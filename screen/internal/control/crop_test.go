// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func cropPicture(t *testing.T, dir, rel string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 200, 100))); err != nil {
		t.Fatal(err)
	}
}

func TestCropFieldsThroughTheWindow(t *testing.T) {
	z, x, y := 2.5, 0.25, 0.75
	fb := layout.FileButton{Page: 1, Position: 0, Picture: "media/pictures/p.png", PictureZoom: &z, PictureX: &x, PictureY: &y, Action: []string{"A"}}
	b, err := fromFile(fb)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(b)
	if !strings.Contains(string(raw), `"pictureZoom":2.5,"pictureX":0.25,"pictureY":0.75`) {
		t.Errorf("json: %s", raw)
	}
	back, err := toFile(b)
	if err != nil || !reflect.DeepEqual(back, fb) {
		t.Errorf("toFile: %+v, %v", back, err)
	}
	plain, _ := fromFile(layout.FileButton{Page: 1, Action: []string{"A"}})
	raw, _ = json.Marshal(plain)
	if !strings.Contains(string(raw), `"pictureZoom":null,"pictureX":null,"pictureY":null`) {
		t.Errorf("json without the fields: %s", raw)
	}
}

func TestRenderButtonGivesThePictureFrame(t *testing.T) {
	s, _ := padService(t)
	cropPicture(t, s.d.Dir, "media/pictures/p.png")
	for _, c := range []struct {
		device string
		space  float64
	}{{"", 0}, {`"device":"displaypad",`, 76}} {
		m := call(t, s, "renderButton", `{`+c.device+`"button":{"page":1,"position":0,"picture":"media/pictures/p.png","pictureZoom":2}}`)
		f, ok := m["picture"].(map[string]any)
		if !ok {
			t.Fatalf("%s: no frame: %v", c.device, m)
		}
		w, h := 142.0, 148.0
		if c.space > 0 {
			w, h = c.space, c.space
		}
		if f["w"] != 200.0 || f["h"] != 100.0 || f["spaceW"] != w || f["spaceH"] != h {
			t.Errorf("%s: frame %v", c.device, f)
		}
		if fill := f["fill"].(float64); fill < 1.9 || fill > 2.2 || f["max"] != 4*fill {
			t.Errorf("%s: zooms %v", c.device, f)
		}
		decodeDataURL(t, m["png"])
	}
	if m := call(t, s, "renderButton", `{"button":{"page":1,"position":0,"title":"T"}}`); m["picture"] != nil {
		t.Errorf("a button without a picture has a frame: %v", m["picture"])
	}
	_, err := s.Handle(t.Context(), "renderButton", json.RawMessage(`{"button":{"page":1,"position":0,"picture":"media/pictures/p.png","pictureZoom":0.5}}`))
	if err == nil || !strings.Contains(err.Error(), "picture: picture_zoom must be 1 to 64") {
		t.Errorf("zoom 0.5: %v", err)
	}
}

func TestRenderLockPicture(t *testing.T) {
	s, _ := padService(t)
	cropPicture(t, s.d.Dir, "media/pictures/lock.png")
	m := call(t, s, "renderLockPicture", `{"picture":"media/pictures/lock.png","zoom":2,"x":0.5,"y":0}`)
	if img := decodeDataURL(t, m["png"]); img.Bounds().Dx() != 800 || img.Bounds().Dy() != 240 {
		t.Errorf("size %v", img.Bounds())
	}
	if f := m["picture"].(map[string]any); f["spaceW"] != 800.0 || f["spaceH"] != 240.0 || f["w"] != 200.0 {
		t.Errorf("frame %v", f)
	}
	call(t, s, "renderLockPicture", `{"picture":"media/pictures/lock.png"}`)
	for _, bad := range []string{
		`{"picture":"media/pictures/lock.png","zoom":65}`,
		`{"picture":"media/pictures/lock.png","x":0.5}`,
		`{"picture":"media/pictures/lock.png","x":1.5,"y":0.5}`,
		`{"picture":"../lock.png"}`,
		`{"picture":""}`,
		`{"picture":"media/pictures/gone.png"}`,
	} {
		if _, err := s.Handle(t.Context(), "renderLockPicture", []byte(bad)); err == nil {
			t.Errorf("%s was drawn", bad)
		}
	}
}

func TestABrokenLockPictureIsExplainedInPlainWords(t *testing.T) {
	s, _ := padService(t)
	dir := filepath.Join(s.d.Dir, "media", "pictures")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"broken.png": []byte("no picture"), "huge.png": make([]byte, picture.MaxFileSize+1)} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, why := range map[string]string{
		"broken.png": "The picture can't be read. Choose another one.",
		"huge.png":   "That file is larger than 20 MB.",
		"gone.png":   "gone.png is missing. Put the file back or choose another one.",
	} {
		_, err := s.Handle(t.Context(), "renderLockPicture", []byte(`{"picture":"media/pictures/`+name+`"}`))
		if err == nil || err.Error() != "renderLockPicture: "+why {
			t.Errorf("%s: %v, want %s", name, err, why)
		}
	}
}

func TestRenderLockPictureOfTheOldForm(t *testing.T) {
	for _, there := range []string{"media/pictures/old.png", "displaypad/old.png"} {
		s, _ := padService(t)
		cropPicture(t, s.d.Dir, there)
		m := call(t, s, "renderLockPicture", `{"picture":"displaypad/old.png"}`)
		if img := decodeDataURL(t, m["png"]); img.Bounds().Dx() != 800 || img.Bounds().Dy() != 240 {
			t.Errorf("%s: size %v", there, img.Bounds())
		}
	}
}

func TestSaveDisplayPadLockCrop(t *testing.T) {
	s, _ := padService(t)
	cropPicture(t, s.d.Dir, "media/pictures/lock.png")
	res := call(t, s, "saveDisplayPad", `{"brightness":35,"lockPicture":"media/pictures/lock.png","lockZoom":3,"lockX":0.25,"lockY":0.5}`)
	if res["ok"] != true {
		t.Fatalf("save: %v", res)
	}
	data, err := os.ReadFile(filepath.Join(s.d.Dir, "devices", "displaypad", "settings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"lock_picture_zoom = 3.0\n", "lock_picture_x = 0.25\n", "lock_picture_y = 0.5\n"} {
		if !strings.Contains(strings.ReplaceAll(string(data), "\r", ""), want) {
			t.Errorf("file lacks %q:\n%s", want, data)
		}
	}
	p := call(t, s, "state", "")["displaypad"].(map[string]any)
	if p["lockZoom"] != 3.0 || p["lockX"] != 0.25 || p["lockY"] != 0.5 {
		t.Errorf("state %v", p)
	}
	res = call(t, s, "saveDisplayPad", `{"brightness":35,"lockPicture":"media/pictures/lock.png","lockZoom":0.5}`)
	if res["ok"] != false || !strings.Contains(res["error"].(string), "lock_picture_zoom must be 1 to 64") {
		t.Errorf("zoom 0.5: %v", res)
	}
	call(t, s, "saveDisplayPad", `{"brightness":35,"lockPicture":"media/pictures/lock.png"}`)
	p = call(t, s, "state", "")["displaypad"].(map[string]any)
	if p["lockZoom"] != nil || p["lockX"] != nil || p["lockY"] != nil {
		t.Errorf("state without a crop %v", p)
	}
}
