// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

func TestGameProfileSaysWhoseLighting(t *testing.T) {
	const lit = `"lighting":{"effect":"off"}}`
	uses := func(s *Service, id, want string) {
		t.Helper()
		var rows any
		if want != "" {
			rows = []any{map[string]any{"id": "everest", "uses": want}}
		}
		if got := call(t, s, "gameProfile", argsOf(t, map[string]any{"id": id}))["lighting"]; !reflect.DeepEqual(got, rows) {
			t.Errorf("%q: %v, want %v", id, got, rows)
		}
	}
	uses(newService(t, (&fake{}).deps(writeFolder(t))), "profiles/sc.toml", "")

	dir := writeFolder(t)
	s, reg, _ := everestService(t, dir, "", &atomic.Bool{})
	const game = "profiles/sc.toml"
	uses(s, game, "desktop-none")
	uses(s, "", "desktop-none")
	uses(s, "desktop", "own")
	call(t, s, "saveEverest", `{"profile":"desktop",`+lit)
	uses(s, game, "desktop")
	uses(s, "", "desktop")
	uses(s, "desktop", "own")
	call(t, s, "saveEverest", `{"profile":"`+game+`",`+lit)
	uses(s, game, "own")
	call(t, s, "saveEverest", `{"profile":"desktop","lighting":null}`)
	uses(s, game, "own")
	call(t, s, "saveEverest", `{"profile":"`+game+`","lighting":null}`)
	uses(s, game, "desktop-none")

	if err := os.WriteFile(filepath.Join(dir, "devices", "everest", "profiles", "sc.toml"), []byte("[lighting"), 0o600); err != nil {
		t.Fatal(err)
	}
	uses(s, game, "")
	if err := reg.SetOn("everest", false, module.StopWait); err != nil {
		t.Fatal(err)
	}
	uses(s, "desktop", "")
}

func TestLightingOfAGameInAnOlderFolder(t *testing.T) {
	dir := filesFolder(t, map[string]string{
		"kb7-0.toml": "profile = 0\n",
		"kb7-1.toml": "profile = 1\nswitch_when_running = 'Elite.exe'\n",
	})
	s, _, _ := everestService(t, dir, "Elite.exe", &atomic.Bool{})
	game := func() string {
		return call(t, s, "state", "")["games"].([]any)[0].(map[string]any)["id"].(string)
	}
	row := func() any {
		return call(t, s, "gameProfile", argsOf(t, map[string]any{"id": game()}))["lighting"].([]any)[0].(map[string]any)["uses"]
	}
	if got := row(); got != "desktop-none" {
		t.Errorf("without lighting: %v", got)
	}
	call(t, s, "saveEverest", argsOf(t, map[string]any{"profile": game(), "lighting": map[string]any{"effect": "off"}}))
	if got := row(); got != "own" {
		t.Errorf("with lighting of its own: %v", got)
	}
}
