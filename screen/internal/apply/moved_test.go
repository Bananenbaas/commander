// SPDX-License-Identifier: GPL-2.0-or-later

package apply_test

import (
	"bytes"
	"context"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

type movedKB7 struct {
	t   *testing.T
	dir string
	kb  apply.Keyboard
	l   *ledger.Ledger
	on  int
}

func movedFolder(t *testing.T) *movedKB7 {
	t.Helper()
	files := map[string]string{}
	for i, name := range []string{"desktop", "sc", "elite"} {
		program := ""
		if i > 0 {
			program = fmt.Sprintf("program = %q\norder = %d\n", name+".exe", i)
		}
		files["profiles/"+name+".toml"] = fmt.Sprintf("name = %q\n%s[devices]\nkb7 = %d\n", name, program, i)
		files["devices/kb7/profiles/"+name+".toml"] = fmt.Sprintf(
			"[[light.layer]]\neffect = \"static\"\ncolor = \"#10%02d30\"\n[stored_light]\nbrightness = %d\n[[button]]\npage = 1\nposition = %d\ntitle = %q\naction = [\"M\"]\n[[button]]\npage = 2\nposition = 0\ntitle = \"Shared\"\naction = [\"N\"]\n",
			20+i, 50+i, 3+i, name)
	}
	m := &movedKB7{t: t, dir: t.TempDir(), kb: apply.NewFake(t), l: &ledger.Ledger{}, on: apply.NoProfile}
	for rel, data := range files {
		path := filepath.Join(m.dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for p := range byte(5) {
		apply.FakeOwn(m.kb, p, fmt.Sprintf("DEFAULT %02d", p+1), color.NRGBA{R: 10 * p, G: 200, B: 7, A: 255})
	}
	m.apply()
	return m
}

func (m *movedKB7) apply() (writes []string) {
	m.t.Helper()
	cfg, err := layout.Load(m.dir)
	if err != nil {
		m.t.Fatal(err)
	}
	before := len(apply.FakeCalls(m.kb))
	rep, err := apply.ApplyOn(context.Background(), m.kb, cfg, m.l, false, func(string) bool { return false }, nil, m.on)
	if err != nil {
		m.t.Fatalf("Apply: %v", err)
	}
	m.on = rep.On
	for _, c := range apply.FakeCalls(m.kb)[before:] {
		if strings.HasPrefix(c, "write") || strings.HasPrefix(c, "upload") || strings.HasPrefix(c, "type") {
			writes = append(writes, c)
		}
	}
	return writes
}

func (m *movedKB7) move(to map[string]byte) []string {
	m.t.Helper()
	cfg, err := layout.Load(m.dir)
	if err != nil {
		m.t.Fatal(err)
	}
	res, err := store.MoveProfiles(m.dir, store.PlacesVersion(cfg), 5, to)
	if err != nil {
		m.t.Fatal(err)
	}
	if res.Change != store.Apply {
		m.t.Errorf("the move asks for %v, want an Apply", res.Change)
	}
	return m.apply()
}

func (m *movedKB7) shown(p byte) []byte { return apply.FakeShown(m.kb, p) }

func TestAMoveOntoAFreePlaceWritesOnlyTheTwoPlaces(t *testing.T) {
	m := movedFolder(t)
	elite, own := m.shown(2), apply.FakeProfile(m.kb, 4)
	stay := [][]byte{apply.FakeProfile(m.kb, 0), apply.FakeProfile(m.kb, 1)}

	writes := m.move(map[string]byte{"profiles/elite.toml": 3})
	want := []string{"write29 2", "write25 2", "write29 3", "write25 3", "write11 3", "write11 2", "write16"}
	if !slices.Equal(writes, want) {
		t.Errorf("written %q, want %q", writes, want)
	}
	if got := apply.FakeNames(m.kb); got != [5]string{"desktop", "sc", "DEFAULT 03", "elite", "DEFAULT 05"} {
		t.Errorf("names %q", got)
	}
	if !bytes.Equal(m.shown(3), elite) {
		t.Error("the profile doesn't show the same buttons, pictures and lighting on its new place")
	}
	for p, was := range map[byte][]byte{0: stay[0], 1: stay[1], 4: own} {
		if !bytes.Equal(apply.FakeProfile(m.kb, p), was) {
			t.Errorf("profile %d on the keyboard changed", p+1)
		}
	}
	if again := m.apply(); len(again) != 0 {
		t.Errorf("the next Apply wrote %q", again)
	}
}

func TestAProfileWithoutLightingDoesNotTakeOverThatOfAnother(t *testing.T) {
	m := movedFolder(t)
	plain := "name = \"Plain\"\nprogram = \"plain.exe\"\norder = 3\n[devices]\nkb7 = 3\n"
	for rel, data := range map[string]string{"profiles/plain.toml": plain, "devices/kb7/profiles/plain.toml": "[[button]]\npage = 1\nposition = 0\ntitle = \"Plain\"\naction = [\"P\"]\n"} {
		if err := os.WriteFile(filepath.Join(m.dir, filepath.FromSlash(rel)), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m.apply()
	own := bytes.Clone(apply.FakeLights(m.kb, 3))

	writes := m.move(map[string]byte{"profiles/sc.toml": 3, "profiles/plain.toml": 1})
	if !slices.Contains(writes, "write11 1") || !slices.Contains(writes, "write11 3") {
		t.Errorf("written %q, want the lighting of both places", writes)
	}
	d, _, err := defaults.Resolve(m.dir, !m.l.Untouched())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(apply.FakeLights(m.kb, 1), d.Lights[1].Bytes()) {
		t.Error("the place of the profile without lighting doesn't have its default lighting")
	}
	if bytes.Equal(apply.FakeLights(m.kb, 3), own) {
		t.Error("the profile with lighting didn't bring it along")
	}
	if again := m.apply(); len(again) != 0 {
		t.Errorf("the next Apply wrote %q", again)
	}
}

func TestTwoProfilesThatChangePlacesWriteOnlyTheirPlaces(t *testing.T) {
	m := movedFolder(t)
	desk, elite := m.shown(0), m.shown(2)
	stays := apply.FakeProfile(m.kb, 1)

	writes := m.move(map[string]byte{"desktop": 2, "profiles/elite.toml": 0})
	want := []string{"write29 0", "write25 0", "write29 2", "write25 2", "write29 0", "write25 0", "write29 2", "write25 2", "write11 0", "write11 2", "write16"}
	if !slices.Equal(writes, want) {
		t.Errorf("written %q, want %q", writes, want)
	}
	if got := apply.FakeNames(m.kb); got != [5]string{"elite", "sc", "desktop", "DEFAULT 04", "DEFAULT 05"} {
		t.Errorf("names %q", got)
	}
	if !bytes.Equal(m.shown(0), elite) || !bytes.Equal(m.shown(2), desk) {
		t.Error("the two profiles don't show the same on each other's place")
	}
	if !bytes.Equal(apply.FakeProfile(m.kb, 1), stays) {
		t.Error("the profile that stayed changed on the keyboard")
	}
	if m.on != 2 {
		t.Errorf("the keyboard is on place %d, want the default profile's new place 2", m.on)
	}
	if again := m.apply(); len(again) != 0 {
		t.Errorf("the next Apply wrote %q", again)
	}
}
