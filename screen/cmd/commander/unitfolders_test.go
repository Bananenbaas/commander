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
	writeTree(t, dir, map[string]string{"devices/my-notes/a.toml": "x", "devices/kb7-backup/settings.toml": "[screen]\noff_after = 12\n", "devices/everest-old/settings.toml": "[dock]\nclock = 3\n"})
	if has, err := hasSettings(dir); err != nil || has {
		t.Errorf("a folder of someone else: %v, %v", has, err)
	}
	writeTree(t, dir, map[string]string{dataSettings: "[device]\n"})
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
	writeTree(t, to, map[string]string{dataSettings: "[device]\n"})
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
		"leftovers-1/": "", "leftovers-1/devices/": "", "leftovers-1/devices/acme-comet/": "", "leftovers-1/" + dataSettings: "[device]\n",
	}
	if got := readTree(t, to); !reflect.DeepEqual(got, want) {
		t.Errorf("the folder holds %v, want %v", got, want)
	}
}

func TestLeftoverLightingDoesNotCountForTheCopiedProfiles(t *testing.T) {
	for _, id := range []string{"acme-comet", "everest"} {
		of := func(name string) string { return "devices/" + id + "/" + name }
		for name, settings := range map[string]string{"with its settings": "[device]\n", "without": ""} {
			cur, to := t.TempDir(), t.TempDir()
			writeTree(t, cur, map[string]string{"profiles/desktop.toml": "a", "profiles/sc.toml": "sc", of("settings.toml"): "[device]\nnew = 1\n"})
			left := map[string]string{
				of("profiles/desktop.toml"): "old Desktop", of("profiles/sc.toml"): "old sc",
				"profiles/elite.toml": "elite", of("profiles/elite.toml"): "elite's", of("notes.txt"): "mine",
				"devices/my.notes/profiles/sc.toml": "someone else's",
			}
			if settings != "" {
				left[of("settings.toml")] = settings
			}
			f := &changeFake{}
			leaveBehind(t, f, to, left)
			before := readTree(t, to)
			undo, err := f.change(cur, false).prepare(to)
			if err != nil {
				t.Fatal(err)
			}
			got := readTree(t, to)
			for _, rel := range []string{"desktop.toml", "sc.toml"} {
				rel = of("profiles/" + rel)
				if _, there := got[rel]; there || got["leftovers-1/"+rel] != left[rel] {
					t.Errorf("%s, %s: %s counts for a copied game profile", id, name, rel)
				}
			}
			for _, rel := range []string{"profiles/elite.toml", of("profiles/elite.toml"), of("notes.txt"), "devices/my.notes/profiles/sc.toml"} {
				if got[rel] != left[rel] {
					t.Errorf("%s, %s: %s didn't stay", id, name, rel)
				}
			}
			if err := undo(); err != nil {
				t.Fatal(err)
			}
			if got := readTree(t, to); !reflect.DeepEqual(got, before) {
				t.Errorf("%s, %s: the undo left %v, want %v", id, name, got, before)
			}
		}
	}
}
