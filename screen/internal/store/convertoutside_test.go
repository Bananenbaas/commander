// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestAConversionThatStoppedStaysInTheFolder(t *testing.T) {
	const theirs = "name = \"Theirs\"\n"
	data := base64.StdEncoding.EncodeToString([]byte(theirs))
	for name, r := range map[string]record{
		"a file to put":     {Files: []recordFile{{From: "games/a.toml", Old: Version(nil), To: "../new.toml", New: Version([]byte(theirs)), Data: data}}},
		"a file to replace": {Files: []recordFile{{From: "games/a.toml", Old: Version(nil), To: "../mine.toml", New: Version([]byte(theirs)), Data: data}}},
		"a file to remove":  {Placed: true, Remove: []string{"../mine.toml", "games/a.toml"}, Files: []recordFile{{From: "../mine.toml", Old: Version([]byte("mine"))}}},
		"a folder":          {Placed: true, Folders: []string{"../empty"}},
		"a copy":            {Copy: "../copy", Files: []recordFile{{From: "../mine.toml", Old: Version([]byte("mine")), To: "profiles/a.toml", New: Version([]byte("mine"))}}},
	} {
		t.Run(name, func(t *testing.T) {
			withoutWaiting(t)
			root := t.TempDir()
			dir := filepath.Join(root, "Commander")
			mustPut(t, dir, "profiles/b.toml", "name = \"B\"\nprogram = \"b.exe\"\n")
			mustPut(t, root, "mine.toml", "mine")
			if err := os.Mkdir(filepath.Join(root, "empty"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := newConversion(newWriter(dir), t.Logf).writeRecord(&r); err != nil {
				t.Fatal(err)
			}
			if err := Convert(dir, t.Logf); err != nil {
				t.Fatal(err)
			}
			if got := textOf(t, root, "mine.toml"); got != "mine" {
				t.Errorf("mine.toml is now %q", got)
			}
			if _, err := os.Stat(filepath.Join(root, "empty")); err != nil {
				t.Error(err)
			}
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 3 {
				t.Errorf("beside the folder are %v, %v", entries, err)
			}
			if !fileThere(dir, "profiles/b.toml") || fileThere(dir, startedFile) {
				t.Errorf("the conversion is not finished: %v", keys(snapshot(t, dir)))
			}
		})
	}
}
