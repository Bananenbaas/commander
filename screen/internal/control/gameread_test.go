// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"fmt"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestAGameProfileThatChangesAtEveryRead(t *testing.T) {
	s, _, _ := twoProfiles(t)
	handWritten(t, s, "sc.toml", "profile = 2\n")
	handWritten(t, s, "profiles/desktop.toml", "name = \"Desktop\"\n[devices]\nkb7 = 0\n")
	handWritten(t, s, "profiles/sc.toml", "name = \"SC\"\nprogram = \"sc.exe\"\n")
	call(t, s, "newProfile", "{}")
	load, n := s.d.Load, 0
	s.d.Load = func(dir string) (*layout.Config, error) {
		cfg, err := load(dir)
		n++
		handWritten(t, s, "profiles/sc.toml", fmt.Sprintf("name = \"SC %d\"\nprogram = \"sc.exe\"\n", n))
		return cfg, err
	}
	read := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`)
	s.d.Load = load
	saved := call(t, s, "saveGameProfile", fmt.Sprintf(`{"id":"profiles/sc.toml","version":%q,"name":"Mine","program":"sc.exe"}`, read["version"]))
	if saved["changed"] != true {
		t.Errorf("read %v, the save says %v", read, saved)
	}
}

func TestAGameProfileThatChangesWhileItIsRead(t *testing.T) {
	const older = "name = \"SC\"\nprogram = \"sc.exe\"\n[devices]\nkb7 = 2\n"
	for name, change := range map[string][2]string{
		"its name":                 {older, "name = \"Star\"\nprogram = \"sc.exe\"\n[devices]\nkb7 = 2\n"},
		"its short name":           {older, "name = \"SC\"\nshort_name = \"S\"\nprogram = \"sc.exe\"\n[devices]\nkb7 = 2\n"},
		"its program":              {older, "name = \"SC\"\nprogram = \"star.exe\"\n[devices]\nkb7 = 2\n"},
		"a program it didn't have": {"name = \"SC\"\n[devices]\nkb7 = 2\n", older},
		"its place on the KB7":     {older, "name = \"SC\"\nprogram = \"sc.exe\"\n"},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, _ := twoProfiles(t)
			handWritten(t, s, "sc.toml", "profile = 2\n")
			handWritten(t, s, "profiles/desktop.toml", "name = \"Desktop\"\n[devices]\nkb7 = 0\n")
			handWritten(t, s, "profiles/sc.toml", change[0])
			call(t, s, "newProfile", "{}")
			handWritten(t, s, "profiles/sc.toml", change[0])
			load, changed := s.d.Load, false
			s.d.Load = func(dir string) (*layout.Config, error) {
				cfg, err := load(dir)
				if !changed {
					changed = true
					handWritten(t, s, "profiles/sc.toml", change[1])
				}
				return cfg, err
			}
			first := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`)
			again := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`)
			for _, key := range []string{"version", "name", "shortName", "program", "kb7"} {
				if first[key] != again[key] {
					t.Errorf("%s = %v, and read again %v", key, first[key], again[key])
				}
			}
		})
	}
}
