// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/plugin"
)

func TestPluginUpdateCalls(t *testing.T) {
	dir := writeFolder(t)
	folder := filepath.Join(dir, plugin.Folder, "clock")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "plugin-release.json"), []byte(`{"id":"clock","version":"v1.0.0"}`), 0600); err != nil {
		t.Fatal(err)
	}
	source := func(ctx context.Context, url string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(`[{"id":"clock","name":"Clock","repo":"https://github.com/org/clock"}]`)), nil
	}
	m := plugin.New(plugin.Options{Dir: dir, Version: "v0.3.0", UpdateSource: source})
	m.Start()
	t.Cleanup(m.Close)
	d := (&fake{}).deps(dir)
	d.Plugins = m
	svc := newService(t, d)
	first := call(t, svc, "pluginUpdates", "")
	if first["checked"] != "" {
		t.Fatal(first)
	}
	checked := call(t, svc, "checkPluginUpdates", "")
	game := checked["plugins"].(map[string]any)["clock"].(map[string]any)
	if checked["checked"] == "" || game["listed"] != true || game["installed"] != "v1.0.0" || game["available"] != "" {
		t.Fatal(checked)
	}
	state := call(t, svc, "state", "")["plugins"].([]any)[0].(map[string]any)
	if state["listed"] != true || state["installed"] != "v1.0.0" {
		t.Fatal(state)
	}
	for call, args := range map[string]string{
		"updatePlugin":  `{"id":"clock","version":"v1.1.0"}`,
		"restorePlugin": `{"id":"clock"}`,
		"pluginIcons":   `{"id":"clock","use":false}`,
	} {
		if _, err := svc.Handle(t.Context(), call, []byte(args)); err == nil || !strings.HasPrefix(err.Error(), "Could not update. ") {
			t.Fatalf("%s: %v", call, err)
		}
	}
}
