// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func fptr(v float64) *float64 { return &v }

// fontFile copies a built-in font's file into dir/media/fonts as name.
func fontFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "picture", "fonts", "Rajdhani-SemiBold.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "media", "fonts"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "media", "fonts", name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestTitleFieldsRoundTrip: title_x, title_y, title_size and font are
// written, read back and loaded; a button without them stays without them.
func TestTitleFieldsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	abs := fontFile(t, dir, "mine.ttf")
	f := &File{Profile: 0, Buttons: []FileButton{
		{Page: 1, Position: 0, Title: "A", TitleX: fptr(0.25), TitleY: fptr(1), TitleSize: "large", Font: "media/fonts/mine.ttf", Action: []string{"A"}},
		{Page: 1, Position: 1, Title: "B", TitleSize: "small", Font: "Orbitron", Action: []string{"B"}},
		{Page: 1, Position: 2, Title: "C", Action: []string{"C"}},
	}}
	data, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"title_x = 0.25\n", "title_y = 1.0\n", "title_size = \"large\"\n", "font = \"media/fonts/mine.ttf\"\n", "font = \"Orbitron\"\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("encoded file lacks %q:\n%s", want, text)
		}
	}
	if n := strings.Count(text, "title_x"); n != 1 {
		t.Errorf("title_x written %d times, want only for the button that has it", n)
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
	if got := bs[0]; got.TitleAt != (picture.Place{X: 0.25, Y: 1, Set: true}) || got.TitleSize != "large" || got.Font != abs {
		t.Errorf("button 0: at %+v size %q font %q", got.TitleAt, got.TitleSize, got.Font)
	}
	if got := bs[1]; got.TitleAt.Set || got.TitleSize != "small" || got.Font != "Orbitron" {
		t.Errorf("button 1: at %+v size %q font %q", got.TitleAt, got.TitleSize, got.Font)
	}
	if got := bs[2]; got.TitleAt.Set || got.TitleSize != "" || got.Font != "" {
		t.Errorf("button 2: at %+v size %q font %q", got.TitleAt, got.TitleSize, got.Font)
	}
	st := bs[0].Style(nil)
	if st.TitleAt != bs[0].TitleAt || st.TitleSize != "large" || st.Font != abs || st.Title != "A" {
		t.Errorf("Style: %+v", st)
	}
	// Whole numbers read as fractions too.
	dir2 := folder(t, map[string]string{"a.toml": btn("title_x = 0\ntitle_y = 1\n")})
	if c, err := Load(dir2); err != nil {
		t.Errorf("whole numbers: %v", err)
	} else if at := c.Profiles[0].Buttons[0].TitleAt; at != (picture.Place{X: 0, Y: 1, Set: true}) {
		t.Errorf("whole numbers: %+v", at)
	}
}

// TestTitleFieldsRefused: places outside the picture, one coordinate
// alone, unknown sizes and fonts that are not there or not fonts.
func TestTitleFieldsRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "media", "fonts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "media", "fonts", "bad.ttf"), []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		extra, field, want string
	}{
		{"title_x = 1.5\ntitle_y = 0.5\n", "title", "title_x must be 0 to 1, got 1.5"},
		{"title_x = 0.5\ntitle_y = -0.1\n", "title", "title_y must be 0 to 1, got -0.1"},
		{"title_x = nan\ntitle_y = 0.5\n", "title", "title_x must be 0 to 1"},
		{"title_x = 0.5\n", "title", "title_x and title_y go together"},
		{"title_y = 0.5\n", "title", "title_x and title_y go together"},
		{"title_size = \"huge\"\n", "title", `title_size must be "small", "medium" or "large", got "huge"`},
		{"title_size = \"Large\"\n", "title", "title_size must be"},
		{"font = \"media/fonts/missing.ttf\"\n", "font", `font file "media/fonts/missing.ttf" does not exist`},
		{"font = \"media/fonts/bad.ttf\"\n", "font", "Could not use this font file."},
		{"font = \"orbitron\"\n", "font", `font file "orbitron" does not exist`},
	}
	for _, c := range cases {
		write(t, dir, "a.toml", btn(c.extra))
		_, err := Load(dir)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: err = %v, want %q", c.extra, err, c.want)
			continue
		}
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != c.field {
			t.Errorf("%q: field error %+v, want field %q", c.extra, fe, c.field)
		}
	}
	// The editor's checks say the same.
	bad := FileButton{Page: 1, Position: 0, TitleX: fptr(2), TitleY: fptr(0), Action: []string{"A"}}
	if err := CheckButton(dir, bad, nil); err == nil {
		t.Error("CheckButton takes title_x = 2")
	}
	if _, err := PreviewButton(dir, bad); err == nil {
		t.Error("PreviewButton takes title_x = 2")
	}
	if err := CheckPadButton(dir, PadButtonOf(bad)); err == nil {
		t.Error("CheckPadButton takes title_x = 2")
	}
}

// TestPadTitleFields: the DisplayPad's buttons carry the same fields, both
// ways, and an existing button without them keeps the default place.
func TestPadTitleFields(t *testing.T) {
	fb := FileButton{Page: 1, Position: 3, Title: "T", TitleX: fptr(0.5), TitleY: fptr(0.5), TitleSize: "small", Font: "Share Tech Mono", Action: []string{"A"}}
	pb := PadButtonOf(fb)
	if pb.TitleX != fb.TitleX || pb.TitleY != fb.TitleY || pb.TitleSize != "small" || pb.Font != "Share Tech Mono" {
		t.Fatalf("PadButtonOf: %+v", pb)
	}
	if back := pb.File(); !reflect.DeepEqual(back, fb) {
		t.Fatalf("File: %+v", back)
	}
	f := &PadFile{Buttons: []PadButton{pb, {Position: 4, Title: "Old", Action: []string{"B"}}}}
	data, err := f.Encode()
	if err != nil {
		t.Fatal(err)
	}
	dir := padFolder(t, map[string]string{"devices/displaypad/profiles/desktop.toml": string(data)})
	pad, err := LoadPad(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	bs := pad.Buttons["desktop.toml"]
	if len(bs) != 2 || bs[0].TitleAt != (picture.Place{X: 0.5, Y: 0.5, Set: true}) || bs[0].TitleSize != "small" || bs[0].Font != "Share Tech Mono" {
		t.Fatalf("loaded %+v", bs)
	}
	if bs[1].TitleAt.Set || bs[1].TitleSize != "" || bs[1].Font != "" {
		t.Errorf("a button without the fields: %+v", bs[1])
	}
	bad := padFolder(t, map[string]string{"devices/displaypad/profiles/desktop.toml": "[[button]]\nposition = 0\naction = [\"A\"]\ntitle_x = 3.0\ntitle_y = 0.0\n"})
	if _, err := LoadPad(bad, nil); err == nil || !strings.Contains(err.Error(), "title_x must be 0 to 1") {
		t.Errorf("LoadPad: err = %v", err)
	}
}
