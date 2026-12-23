// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/picture"
)

// TestCropFieldsRoundTrip: picture_zoom, picture_x and picture_y are
// written, read back and loaded; a picture without them is Fit, centered.
func TestCropFieldsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "p.png", "a picture")
	f := &File{Profile: 0, Buttons: []FileButton{
		{Page: 1, Position: 0, Picture: "p.png", PictureZoom: fptr(2.5), PictureX: fptr(0.25), PictureY: fptr(1), Action: []string{"A"}},
		{Page: 1, Position: 1, Picture: "p.png", PictureZoom: fptr(3), Action: []string{"B"}},
		{Page: 1, Position: 2, Picture: "p.png", Action: []string{"C"}},
	}}
	data, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"picture_zoom = 2.5\n", "picture_x = 0.25\n", "picture_y = 1.0\n", "picture_zoom = 3.0\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("encoded file lacks %q:\n%s", want, text)
		}
	}
	if n := strings.Count(text, "picture_x"); n != 1 {
		t.Errorf("picture_x written %d times, want only for the button that has it", n)
	}
	back, err := DecodeFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, f) {
		t.Fatalf("decoded %+v\nwant %+v", back.Buttons, f.Buttons)
	}
	write(t, dir, "a.toml", text)
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	bs := c.Profiles[0].Buttons
	want := []picture.Crop{
		{Zoom: 2.5, At: picture.Place{X: 0.25, Y: 1, Set: true}},
		{Zoom: 3},
		{},
	}
	for i, w := range want {
		if bs[i].Crop != w {
			t.Errorf("button %d: crop %+v, want %+v", i, bs[i].Crop, w)
		}
	}
	// The DisplayPad's buttons carry them both ways.
	pb := PadButtonOf(f.Buttons[0])
	if pb.PictureZoom != f.Buttons[0].PictureZoom || pb.PictureX != f.Buttons[0].PictureX || pb.PictureY != f.Buttons[0].PictureY {
		t.Fatalf("PadButtonOf: %+v", pb)
	}
	if got := pb.File(); !reflect.DeepEqual(got, f.Buttons[0]) {
		t.Fatalf("File: %+v", got)
	}
	pf := &PadFile{Buttons: []PadButton{pb}}
	pdata, err := pf.Encode()
	if err != nil {
		t.Fatal(err)
	}
	pdir := padFolder(t, map[string]string{"devices/displaypad/profiles/desktop.toml": strings.ReplaceAll(string(pdata), `"p.png"`, `"media/pictures/p.png"`), "media/pictures/p.png": "a picture"})
	pad, err := LoadPad(pdir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := pad.Buttons["desktop.toml"][0].Crop; got != want[0] {
		t.Errorf("DisplayPad button crop %+v, want %+v", got, want[0])
	}
}

// TestCropFieldsRefused: a zoom below Fit or above the largest, a point
// outside the picture, one coordinate alone and a crop without a picture.
func TestCropFieldsRefused(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "p.png", "a picture")
	pic := "picture = \"p.png\"\n"
	cases := []struct{ extra, want string }{
		{pic + "picture_zoom = 0.5\n", "picture_zoom must be 1 to 64, got 0.5"},
		{pic + "picture_zoom = 0\n", "picture_zoom must be 1 to 64, got 0"},
		{pic + "picture_zoom = 64.5\n", "picture_zoom must be 1 to 64, got 64.5"},
		{pic + "picture_zoom = nan\n", "picture_zoom must be 1 to 64"},
		{pic + "picture_x = 1.5\npicture_y = 0.5\n", "picture_x must be 0 to 1, got 1.5"},
		{pic + "picture_x = 0.5\npicture_y = -0.1\n", "picture_y must be 0 to 1, got -0.1"},
		{pic + "picture_x = 0.5\n", "picture_x and picture_y go together"},
		{pic + "picture_y = 0.5\n", "picture_x and picture_y go together"},
		{"picture_zoom = 2\n", "picture_zoom, picture_x and picture_y need a picture"},
		{"picture_x = 0.5\npicture_y = 0.5\n", "need a picture"},
	}
	for _, c := range cases {
		write(t, dir, "a.toml", btn(c.extra))
		_, err := Load(dir)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: err = %v, want %q", c.extra, err, c.want)
			continue
		}
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != "picture" {
			t.Errorf("%q: field error %+v, want field picture", c.extra, fe)
		}
	}
	// The edges of the ranges are taken.
	write(t, dir, "a.toml", btn(pic+"picture_zoom = 1\npicture_x = 0\npicture_y = 1\n"))
	if _, err := Load(dir); err != nil {
		t.Errorf("zoom 1 at (0, 1): %v", err)
	}
	write(t, dir, "a.toml", btn(pic+"picture_zoom = 64\n"))
	if _, err := Load(dir); err != nil {
		t.Errorf("zoom 64: %v", err)
	}
	// The editor's checks say the same.
	bad := FileButton{Page: 1, Position: 0, Picture: "p.png", PictureZoom: fptr(0.9), Action: []string{"A"}}
	if err := CheckButton(dir, bad, nil); err == nil {
		t.Error("CheckButton takes picture_zoom = 0.9")
	}
	if _, err := PreviewButton(dir, bad); err == nil {
		t.Error("PreviewButton takes picture_zoom = 0.9")
	}
	if err := CheckPadButton(dir, PadButtonOf(bad)); err == nil {
		t.Error("CheckPadButton takes picture_zoom = 0.9")
	}
}

// TestLockCrop: the lock picture's crop in devices/displaypad/settings.toml,
// its checks, and that it belongs there only.
func TestLockCrop(t *testing.T) {
	ok := padFolder(t, map[string]string{
		"devices/displaypad/settings.toml": "lock_picture = \"media/pictures/lock.png\"\nlock_picture_zoom = 2.0\nlock_picture_x = 0.5\nlock_picture_y = 0.0\n",
		"media/pictures/lock.png":          "a picture",
	})
	pad, err := LoadPad(ok, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := (picture.Crop{Zoom: 2, At: picture.Place{X: 0.5, Y: 0, Set: true}}); pad.LockCrop != want {
		t.Errorf("lock crop %+v, want %+v", pad.LockCrop, want)
	}
	plain := padFolder(t, map[string]string{
		"devices/displaypad/settings.toml": "lock_picture = \"media/pictures/lock.png\"\n",
		"media/pictures/lock.png":          "a picture",
	})
	if pad, err := LoadPad(plain, nil); err != nil || pad.LockCrop != (picture.Crop{}) {
		t.Errorf("without a crop: %+v, %v", pad, err)
	}
	for extra, want := range map[string]string{
		"lock_picture_zoom = 0.5\n":                          "lock_picture_zoom must be 1 to 64, got 0.5",
		"lock_picture_zoom = 65.0\n":                         "lock_picture_zoom must be 1 to 64, got 65",
		"lock_picture_x = 2.0\nlock_picture_y = 0.5\n":       "lock_picture_x must be 0 to 1, got 2",
		"lock_picture_x = 0.5\n":                             "lock_picture_x and lock_picture_y go together",
		"lock_picture_y = 0.5\n":                             "lock_picture_x and lock_picture_y go together",
		"brightness = 50\nlock_picture_zoom = 2.0\n#nopic\n": "need a lock picture",
	} {
		settings := "lock_picture = \"media/pictures/lock.png\"\n" + extra
		if strings.HasSuffix(extra, "#nopic\n") {
			settings = extra
		}
		dir := padFolder(t, map[string]string{"devices/displaypad/settings.toml": settings, "media/pictures/lock.png": "a picture"})
		if _, err := LoadPad(dir, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", extra, err, want)
		}
	}
	other := padFolder(t, map[string]string{"devices/displaypad/profiles/desktop.toml": "lock_picture_zoom = 2.0\n"})
	if _, err := LoadPad(other, nil); err == nil || !strings.Contains(err.Error(), "belong in devices/displaypad/settings.toml") {
		t.Errorf("a crop in another file: %v", err)
	}
}
