// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFailedUndoHoldsThePlugin(t *testing.T) {
	for _, step := range []string{"first", "without the plugin folder"} {
		t.Run(step, func(t *testing.T) {
			m, _ := fakeUpdate(t, true, true, "nohello")
			logf := m.o.Logf
			undoing := false
			block := func(name string) {
				if err := os.MkdirAll(filepath.Join(m.o.Dir, "backup", ".plugin-update", name), 0700); err != nil {
					t.Error(err)
				}
			}
			m.o.Logf = func(format string, args ...any) {
				logf(format, args...)
				if strings.Contains(format, "rolling back") {
					undoing = true
					if step == "first" {
						block("icons")
					}
				} else if undoing && step != "first" && strings.Contains(format, "moving") && args[0] == "plugins/fake" {
					block("outgoing/data")
				}
			}
			err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0")
			if err == nil || err.Error() != unfinished {
				t.Error("the update:", err)
			}
			m.Refresh()
			if len(m.List()) != 1 {
				t.Fatal("the plugin is gone from the list")
			}
			in := info(m, "fake")
			if in.On || !in.Unfinished || in.Status != unfinished || m.PluginUpdates().Plugins["fake"].Error != unfinished {
				t.Errorf("%+v", in)
			}
			if _, err := m.SetOn("fake", true, ""); err == nil || err.Error() != unfinished {
				t.Error("the switch:", err)
			}
			for action, err := range map[string]error{
				"update": m.UpdatePlugin(t.Context(), "fake", "v1.1.0"),
				"remove": m.RemovePlugin(t.Context(), "fake"),
			} {
				if err == nil || !strings.HasSuffix(err.Error(), unfinished) {
					t.Error(action, err)
				}
			}
		})
	}
}
