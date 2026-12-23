// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func convertFiles(t *testing.T, profiles, kb7, pictures string) map[string]string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(img, image.Rect(8, 8, 40, 56), image.NewUniform(color.NRGBA{R: 200, G: 40, B: 10, A: 0xFF}), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		profiles + "/desktop.toml":     "name = \"Desktop\"\n[devices]\nkb7 = 0\n",
		profiles + "/sc.toml":          "name = \"SC\"\nprogram = \"StarCitizen.exe\"\norder = 1\n[devices]\nkb7 = 1\n",
		kb7 + "/profiles/desktop.toml": "[[button]]\npage = 1\nposition = 0\ntitle = \"Mail\"\naction = [\"M\"]\n",
		kb7 + "/profiles/sc.toml":      "[[button]]\npage = 1\nposition = 4\npicture = \"" + pictures + "/gear.png\"\naction = [\"N\"]\n",
		pictures + "/gear.png":         buf.String(),
	}
}

func convertFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func convertTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == runlock.FileName {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func holdFolder(t *testing.T, dir string) {
	t.Helper()
	release, err := runlock.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { release() })
}

func TestPreviewConvertsAnOldFolder(t *testing.T) {
	previews := func(dir string) (pictures map[string]string, log string) {
		out := t.TempDir()
		var stdout, stderr bytes.Buffer
		if code := realMain([]string{"preview", dir, "--out", out}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr.String())
		}
		return convertTree(t, out), stderr.String()
	}
	want, log := previews(convertFolder(t, convertFiles(t, "profiles", "devices/kb7", "media/pictures")))
	if len(want) != 4 || log != "" {
		t.Fatalf("a new folder gives %d pictures and the log %q", len(want), log)
	}
	old := convertFolder(t, convertFiles(t, "games", "kb7", "pictures"))
	got, log := previews(old)
	if !maps.Equal(got, want) {
		t.Error("the pictures of the old folder differ from those of the new one")
	}
	if !strings.Contains(log, "configuration folder: converted to the new layout, 5 files") {
		t.Errorf("stderr says %q", log)
	}
	tree := convertTree(t, old)
	for rel := range tree {
		if strings.HasPrefix(rel, "games/") || strings.HasPrefix(rel, "kb7/") || strings.HasPrefix(rel, "pictures/") {
			t.Errorf("%s is still there", rel)
		}
	}

	holdFolder(t, old)
	if got, log = previews(old); !maps.Equal(got, want) || log != "" {
		t.Errorf("a preview while Commander runs gives %d pictures and the log %q", len(got), log)
	}
	if !maps.Equal(convertTree(t, old), tree) {
		t.Error("a second preview changed the folder")
	}
}

func TestCommandsRefuseAnOldFolderInUse(t *testing.T) {
	files := convertFiles(t, "games", "kb7", "pictures")
	dir := convertFolder(t, files)
	holdFolder(t, dir)
	for _, c := range []command{
		{name: "preview"}, {name: "light-preview", profile: 1}, {name: "apply"}, {name: "apply", full: true},
		{name: "restore"}, {name: "defaults"}, {name: "factory-reset", yes: true}, {name: "clear-launchers"},
	} {
		c.config = dir
		var stdout, stderr bytes.Buffer
		if err := execute(c, &stdout, &stderr); !errors.Is(err, supervisor.ErrFolderRuns) {
			t.Errorf("%s = %v, want %v", c.name, err, supervisor.ErrFolderRuns)
		}
		if !maps.Equal(convertTree(t, dir), files) {
			t.Fatalf("%s changed the folder", c.name)
		}
	}
}

func TestCommandsThatDoNotConvert(t *testing.T) {
	files := convertFiles(t, "games", "kb7", "pictures")
	dir := convertFolder(t, files)
	for _, c := range []command{{name: "background"}, {name: "stop"}, {name: "reload"}, {name: "factory-reset"}} {
		c.config = dir
		var stdout, stderr bytes.Buffer
		err := execute(c, &stdout, &stderr)
		if c.name == "background" && err == nil {
			t.Error("background took a folder for a picture")
		}
		if c.name == "factory-reset" && !errors.Is(err, errResetNeedsYes) {
			t.Errorf("factory-reset without --yes = %v", err)
		}
		if !maps.Equal(convertTree(t, dir), files) {
			t.Fatalf("%s changed the folder", c.name)
		}
	}
}
