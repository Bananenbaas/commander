// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestARenameThatStopsRenamesNothing(t *testing.T) {
	const toSC = "[[button]]\nposition = 3\naction = [\"game Star Citizen\"]\n"
	dir := func(t *testing.T) string {
		return wholeFolder(t, map[string]string{
			"devices/kb7/profiles/desktop.toml":        "[[button]]\npage = 1\nposition = 3\naction = [\"game Star Citizen\"]\n",
			"devices/kb7/profiles/elite.toml":          "[[button]]\npage = 1\nposition = 3\naction = [\"game Star Citizen\"]\n",
			"devices/displaypad/profiles/desktop.toml": toSC,
			"devices/displaypad/profiles/elite.toml":   toSC,
		})
	}
	for stop := 1; ; stop++ {
		dir := dir(t)
		before := snapshot(t, dir)
		failed := failWrites(t, stop)
		_, res, err := SaveGame(dir, starCitizen, fileVersion(t, dir, starCitizen), GameEdit{Name: "Star", ShortName: "SC", Program: "sc.exe", KB7: kb7(1)})
		if !failed() {
			if err != nil || stop != 11 {
				t.Fatalf("after %d writes: %v", stop-1, err)
			}
			for rel, data := range snapshot(t, dir) {
				if !strings.HasPrefix(rel, "backup/") && strings.Contains(data, "game Star Citizen") {
					t.Errorf("%s still names Star Citizen", rel)
				}
			}
			return
		}
		if !errors.Is(err, errStopped) || res.Written {
			t.Errorf("stop %d: %+v, %v", stop, res, err)
		}
		if got := withoutBackups(snapshot(t, dir)); !reflect.DeepEqual(got, before) {
			t.Errorf("stop %d: the folder has %v, had %v", stop, got, before)
		}
	}
}
