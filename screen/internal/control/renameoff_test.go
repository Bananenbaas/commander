// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestARenameWhileTheDevicesAreOff(t *testing.T) {
	const pad = "devices/displaypad/profiles/"
	dir := writeFolder(t)
	rewrite(t, dir)
	const names = "action = [\"game Star Citizen\"]\n"
	for rel, data := range map[string]string{
		deskRel:           "[[button]]\npage = 1\nposition = 0\n" + names,
		pad + "sc.toml":   "[[button]]\nposition = 0\n" + names,
		pad + "home.toml": "[[button]]\nposition = \"zero\"\n" + names,
	} {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, _, asked := kb7Service(t, dir, "kb7", "displaypad")
	var lines []string
	s.d.Logf = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	m := call(t, s, "saveGameProfile", argsOf(t, map[string]any{
		"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml"), "name": "Squadron", "program": "StarCitizen.exe", "kb7": 1,
	}))
	if m["ok"] != true {
		t.Fatalf("answer %v", m)
	}
	if asked.apply.Load() != 0 || asked.reload.Load() != 1 || asked.pad.Load() != 0 {
		t.Errorf("%d uploads, %d reloads, and %d reloads of the DisplayPad, want 0, 1, and 0", asked.apply.Load(), asked.reload.Load(), asked.pad.Load())
	}
	for rel, want := range map[string]string{deskRel: "game Squadron", pad + "sc.toml": "game Squadron", pad + "home.toml": "game Star Citizen"} {
		if data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))); err != nil || !strings.Contains(string(data), want) {
			t.Errorf("%s has no %q: %v\n%s", rel, want, err, data)
		}
	}
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "a file of a device that is off was left alone while a game profile was renamed: "+pad+"home.toml: ") || strings.Contains(lines[0], "\n") {
		t.Errorf("log = %q", lines)
	}
}
