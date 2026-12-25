// SPDX-License-Identifier: GPL-2.0-or-later

package apply_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

func TestFirstSaveLeavesOtherKB7ProfilesAlone(t *testing.T) {
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	desk := "profile = 0\nname = \"Desktop\"\n[[button]]\npage = 1\nposition = 3\ntitle = \"Mail\"\naction = [\"M\"]\n"
	sc := "profile = 1\nname = \"SC\"\n[[button]]\npage = 1\nposition = 4\ntitle = \"Gear\"\naction = [\"N\"]\n" +
		"[[button]]\npage = 1\nposition = 5\npicture = \"media/pictures/map.png\"\naction = [\"B\"]\n" +
		"[[light.layer]]\neffect = \"static\"\ncolor = \"#102030\"\n[stored_light]\nbrightness = 60\n"
	game := func(name, order, kb7 string) string {
		return "name = \"" + name + "\"\nprogram = \"" + name + ".exe\"\norder = " + order + "\n[devices]\nkb7 = " + kb7 + "\n"
	}
	for _, c := range []struct {
		name  string
		files map[string]string
		save  byte
		own   []byte
	}{
		{"two game profiles on one", map[string]string{
			"kb7-1.toml": desk, "kb7-2.toml": sc,
			"profiles/desktop.toml": "[devices]\nkb7 = 0\n",
			"profiles/sc.toml":      game("SC", "1", "1"),
			"profiles/elite.toml":   game("Elite", "2", "1"),
		}, 0, []byte{2, 3, 4}},
		{"without a layout for Desktop", map[string]string{
			"kb7-2.toml":          sc,
			"profiles/sc.toml":    game("SC", "1", "1"),
			"profiles/elite.toml": game("Elite", "2", "1"),
		}, 1, []byte{0, 2, 3, 4}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			c.files["media/pictures/map.png"] = picture.String()
			for rel, data := range c.files {
				path := filepath.Join(dir, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			f := apply.NewFake(t)
			for _, p := range c.own {
				apply.FakeOwn(f, p, "MY OWN", color.NRGBA{R: 10 * p, G: 200, B: 7, A: 255})
			}
			l := &ledger.Ledger{}
			applyNow := func() {
				t.Helper()
				cfg, err := layout.Load(dir)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := apply.Apply(context.Background(), f, cfg, l, false, func(string) bool { return false }, nil); err != nil {
					t.Fatalf("Apply: %v", err)
				}
			}
			applyNow()
			before := map[byte][]byte{}
			for _, p := range c.own {
				before[p] = apply.FakeProfile(f, p)
			}
			shared := apply.FakeShown(f, 1)

			rel, data, err := store.LayoutFile(dir, c.save)
			if err != nil {
				t.Fatal(err)
			}
			file, err := layout.DecodeFile(data)
			if err != nil {
				t.Fatal(err)
			}
			base := store.ButtonsVersion(rel, file)
			file.Buttons[0].Title = "Changed"
			res, err := store.SaveButtons(dir, c.save, base, file.Buttons)
			if err != nil {
				t.Fatal(err)
			}
			if res.Change != store.Apply {
				t.Errorf("the save asks for %v, want an Apply", res.Change)
			}
			applyNow()
			for _, p := range c.own {
				if !bytes.Equal(apply.FakeProfile(f, p), before[p]) {
					t.Errorf("KB7 profile %d is not as it was: its name is now %q", p, apply.FakeNames(f)[p])
				}
			}

			data, err = store.GameData(dir, "profiles/elite.toml", true)
			if err != nil {
				t.Fatal(err)
			}
			two := byte(2)
			if _, _, err := store.SaveGame(dir, "profiles/elite.toml", store.Version(data), store.GameEdit{Name: "Elite", Program: "Elite.exe", KB7: &two}); err != nil {
				t.Fatal(err)
			}
			applyNow()
			if got := apply.FakeNames(f)[2]; got != "Elite" {
				t.Errorf("KB7 profile 2 is called %q after Put on, want Elite", got)
			}
			if !bytes.Equal(apply.FakeShown(f, 2), shared) {
				t.Error("Elite does not show the buttons, pictures and lighting it shared before")
			}
		})
	}
}
