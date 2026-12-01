// SPDX-License-Identifier: GPL-2.0-or-later

package defaults

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// screen15 is report 0x0d as capture 59-swarm-screen-timeout-1 read it: 15
// minutes.
func screen15(t *testing.T) *proto.Table0d {
	t.Helper()
	s, err := proto.ParseTable0d([]byte{0x0d, 0x14, 0x0f, 0x08, 0x00, 0x0f, 0x64, 0x00, 0x01, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFactoryAndBuiltinHaveNoScreen(t *testing.T) {
	if Factory().Screen != nil || Builtin().Screen != nil {
		t.Error("the factory screen settings were never read, yet a snapshot has them")
	}
}

func TestSaveThenLoadTheScreen(t *testing.T) {
	dir := t.TempDir()
	s := Factory()
	s.Screen = screen15(t)
	if err := Save(dir, s, Info{Taken: t0, Version: "1", Kind: KindFactory}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(Dir(dir), "screen.bin"))
	if err != nil || !bytes.Equal(got, s.Screen.Bytes()) {
		t.Fatalf("screen.bin % x, %v", got, err)
	}
	loaded, _, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Screen == nil || !bytes.Equal(loaded.Screen.Bytes(), s.Screen.Bytes()) {
		t.Errorf("loaded screen %v", loaded.Screen)
	}
	// The screen settings do not count for the kind.
	if Kind(loaded) != KindFactory {
		t.Errorf("Kind = %s, want factory", Kind(loaded))
	}
}

// A snapshot taken before Commander read the screen settings has none.
func TestLoadWithoutTheScreen(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, Factory(), Info{Taken: t0, Version: "1", Kind: KindFactory}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(Dir(dir), "screen.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("screen.bin written for a snapshot without it (stat: %v)", err)
	}
	s, _, err := Load(dir)
	if err != nil || s.Screen != nil {
		t.Fatalf("Load = %v, %v, want no screen settings", s, err)
	}
}

func TestLoadRefusesADamagedScreen(t *testing.T) {
	dir := t.TempDir()
	s := Factory()
	s.Screen = screen15(t)
	if err := Save(dir, s, Info{Taken: t0, Version: "1", Kind: KindFactory}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(Dir(dir), "screen.bin"), []byte{0x0d, 0x14, 0x0f}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "screen.bin") {
		t.Errorf("err = %v, want one naming screen.bin", err)
	}
}

// Replace keeps the old screen.bin with the old snapshot, and a new snapshot
// without one does not take the old one over.
func TestReplaceKeepsTheOldScreen(t *testing.T) {
	dir := t.TempDir()
	s := Factory()
	s.Screen = screen15(t)
	if err := Save(dir, s, Info{Taken: t0, Version: "1", Kind: KindFactory}); err != nil {
		t.Fatal(err)
	}
	kept, err := Replace(dir, changed(t), Info{Taken: t0, Version: "2", Kind: KindFound})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(kept, "screen.bin")); err != nil || !bytes.Equal(got, s.Screen.Bytes()) {
		t.Errorf("kept screen.bin % x, %v", got, err)
	}
	loaded, _, err := Load(dir)
	if err != nil || loaded.Screen != nil {
		t.Errorf("Load after Replace = %v, %v, want no screen settings", loaded, err)
	}
}

// A screen.bin left behind without defaults.toml is not taken over by a
// snapshot without the screen settings.
func TestSaveRemovesALeftoverScreen(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(Dir(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(Dir(dir), "screen.bin"), screen15(t).Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Save(dir, Factory(), Info{Taken: t0, Version: "1", Kind: KindFactory}); err != nil {
		t.Fatal(err)
	}
	if s, _, err := Load(dir); err != nil || s.Screen != nil {
		t.Errorf("Load = %v, %v, want no screen settings", s, err)
	}
}
