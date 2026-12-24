// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"os"
	"path"
	"reflect"
	"slices"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

// TestEveryModuleIsListed: each folder under internal/modules/ is a module
// of the list, and the list holds nothing else, so a module is put in or
// taken out in one place.
func TestEveryModuleIsListed(t *testing.T) {
	entries, err := os.ReadDir("../../internal/modules")
	if err != nil {
		t.Fatal(err)
	}
	var folders, listed []string
	for _, e := range entries {
		if e.IsDir() {
			folders = append(folders, e.Name())
		}
	}
	for _, m := range modules {
		listed = append(listed, path.Base(reflect.TypeOf(m).PkgPath()))
	}
	slices.Sort(listed)
	if !reflect.DeepEqual(folders, listed) {
		t.Errorf("folders under internal/modules %v, modules listed %v", folders, listed)
	}
	if _, err := module.NewRegistry(module.For(modules, module.PC{Board: "X570 AORUS MASTER"}), module.Settings{}, nil); err != nil {
		t.Errorf("the list: %v", err)
	}
}

// TestRegistryKeepsTheSettings: the switches and names of settings.toml
// reach the registry, and what is switched is saved there.
func TestRegistryKeepsTheSettings(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	r, err := newRegistry(module.PC{}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	if !r.On("displaypad") || r.Name("displaypad") != "DisplayPad" {
		t.Fatalf("without settings: on %v, name %q", r.On("displaypad"), r.Name("displaypad"))
	}
	if err := r.SetOn("displaypad", false, module.StopWait); err != nil {
		t.Fatal(err)
	}
	if err := r.Rename("displaypad", "Stream pad"); err != nil {
		t.Fatal(err)
	}
	r, err = newRegistry(module.PC{}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	if r.On("displaypad") || r.Name("displaypad") != "Stream pad" {
		t.Fatalf("read back: on %v, name %q", r.On("displaypad"), r.Name("displaypad"))
	}
}

func TestTheMotherboardIsOnlyThereOnItsBoard(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	for board, want := range map[string]bool{"X570 AORUS MASTER": true, "B550 AORUS MASTER": false, "": false} {
		r, err := newRegistry(module.PC{Board: board}, t.Logf)
		if err != nil {
			t.Fatal(err)
		}
		if r.Known("motherboard") != want {
			t.Errorf("on %q: there %v, want %v", board, !want, want)
		}
		if want && r.Name("motherboard") != board {
			t.Errorf("named %q", r.Name("motherboard"))
		}
	}
}
