// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

const dataSettings = "devices/acme-comet/settings.toml"

func TestADeviceThatComesAsDataIsASetting(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"devices/my-notes/a.toml": "x"})
	if has, err := hasSettings(dir); err != nil || has {
		t.Errorf("a folder of someone else: %v, %v", has, err)
	}
	writeTree(t, dir, map[string]string{dataSettings: "x"})
	if has, err := hasSettings(dir); err != nil || !has {
		t.Errorf("a device's settings: %v, %v", has, err)
	}
	old := fileSet{}
	old.add(filepath.FromSlash(dataSettings))
	if has, err := ownSettings(dir, old); err != nil || has {
		t.Errorf("only a leftover: %v, %v", has, err)
	}
}

func TestALeftoverOfADeviceIsMovedAside(t *testing.T) {
	cur, to := t.TempDir(), t.TempDir()
	writeTree(t, cur, map[string]string{"profiles/desktop.toml": "a"})
	writeTree(t, to, map[string]string{dataSettings: "old"})
	f := &changeFake{}
	left := fileSet{}
	left.add(filepath.FromSlash(dataSettings))
	if err := f.leftovers().remember(to, left); err != nil {
		t.Fatal(err)
	}
	if _, err := f.change(cur, false).prepare(to); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"profiles/": "", "profiles/desktop.toml": "a", "devices/": "", "devices/acme-comet/": "",
		"leftovers-1/": "", "leftovers-1/devices/": "", "leftovers-1/devices/acme-comet/": "", "leftovers-1/" + dataSettings: "old",
	}
	if got := readTree(t, to); !reflect.DeepEqual(got, want) {
		t.Errorf("the folder holds %v, want %v", got, want)
	}
}
