// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"strings"
	"testing"
)

func TestEverestProfileFiles(t *testing.T) {
	const rel = "devices/everest/profiles/sc.toml"
	const data = "[lighting]\neffect = 'off'\n"
	dir := scFolder(t, map[string]string{rel: data})
	copyID, _, err := DuplicateGame(dir, "profiles/sc.toml", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir)["devices/everest/"+copyID]; got != data {
		t.Errorf("copy: %q", got)
	}
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{}); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir); got["backup/deleted/sc/"+rel] != data || got[rel] != "" {
		t.Fatal("lighting was not kept with the profile")
	}
	if _, _, err := LoadKept(dir, "sc", false); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir)[rel]; got != data {
		t.Errorf("restored: %q", got)
	}
	if _, err := SaveEverest(dir, "../sc", nil); err == nil {
		t.Fatal("accepted a path")
	}
	res, err := SaveEverest(dir, "profiles/sc.toml", nil)
	if err != nil || len(res.Backups) == 0 || snapshot(t, dir)[rel] != "" {
		t.Fatalf("remove: %+v %v", res, err)
	}
	if !strings.HasPrefix(res.Backups[0], "backup/changed/") {
		t.Fatal(res.Backups)
	}
}
