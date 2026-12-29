// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestSaveEverestDock(t *testing.T) {
	const rel = "devices/everest/settings.toml"
	dir := scFolder(t, nil)
	d := layout.EverestDockDefault()
	d.Menus.Volume = false
	if _, err := SaveEverestDock(dir, d); err != nil {
		t.Fatal(err)
	}
	if got, err := layout.LoadEverestDock(dir); err != nil || *got != d {
		t.Fatal(got, err)
	}
	d.Clock = "analog"
	if res, err := SaveEverestDock(dir, d); err != nil || len(res.Backups) != 0 {
		t.Fatal(res, err)
	}
	before := snapshot(t, dir)[rel]
	bad := d
	bad.ScreenOffAfter = 4
	if _, err := SaveEverestDock(dir, bad); err == nil || snapshot(t, dir)[rel] != before {
		t.Fatal("saved a wrong number", err)
	}
	dir = scFolder(t, map[string]string{rel: "# mine\n" + before})
	res, err := SaveEverestDock(dir, d)
	if err != nil || len(res.Backups) != 1 || !strings.HasPrefix(res.Backups[0], "backup/changed/") {
		t.Fatal(res, err)
	}
	dir = scFolder(t, map[string]string{rel: "[dock]\nclock = 3\n"})
	var damaged *DamagedError
	if _, err := SaveEverestDock(dir, d); !errors.As(err, &damaged) || snapshot(t, dir)[rel] != "[dock]\nclock = 3\n" {
		t.Fatal(err)
	}
}
