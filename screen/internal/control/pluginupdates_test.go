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

func TestPluginCheckEvents(t *testing.T) {
	dir := t.TempDir()
	var svc *Service
	source := func(ctx context.Context, url string) (io.ReadCloser, error) {
		waitState(t, svc, `"checking":true`)
		return nil, context.Canceled
	}
	m := plugin.New(plugin.Options{Dir: dir, UpdateSource: source, OnChange: func() { svc.PluginsChanged() }})
	d := (&fake{}).deps(dir)
	d.Plugins = m
	svc = newService(t, d)
	m.Start()
	t.Cleanup(m.Close)
	svc.SetState(running)
	if err := m.CheckPluginUpdates(t.Context()); err == nil {
		t.Fatal("the check succeeded")
	}
	waitState(t, svc, `"checkError":"Could not check for plugin updates. Try again later."`)
}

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
	initial := call(t, svc, "state", "")["pluginUpdates"].(map[string]any)
	if first["checked"] != "" || initial["checked"] != "" {
		t.Fatal(first)
	}
	checked := call(t, svc, "checkPluginUpdates", "")
	game := checked["plugins"].(map[string]any)["clock"].(map[string]any)
	if checked["checked"] == "" || game["listed"] != true || game["installed"] != "v1.0.0" || game["available"] != "" {
		t.Fatal(checked)
	}
	snapshot := call(t, svc, "state", "")
	if snapshot["pluginUpdates"].(map[string]any)["checked"] != checked["checked"] {
		t.Fatal(snapshot["pluginUpdates"])
	}
	state := snapshot["plugins"].([]any)[0].(map[string]any)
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

func TestCallsForNewAndRemovedPlugins(t *testing.T) {
	dir := writeFolder(t)
	path := filepath.Join(dir, plugin.Folder, "local")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	source := func(context.Context, string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("[]")), nil
	}
	m := plugin.New(plugin.Options{Dir: dir, Version: "v0.3.0", UpdateSource: source})
	m.Start()
	t.Cleanup(m.Close)
	d := (&fake{}).deps(dir)
	d.Plugins = m
	svc := newService(t, d)
	svc.SetState(running)
	result := call(t, svc, "removePlugin", `{"id":"local"}`)
	if len(result["installed"].([]any)) != 0 || len(result["available"].([]any)) != 0 {
		t.Fatal(result)
	}
	for name, prefix := range map[string]string{"installPlugin": "Could not install. ", "removePlugin": "Could not remove. "} {
		if _, err := svc.Handle(t.Context(), name, []byte(`{"id":"local","version":"v1.0.0"}`)); err == nil || !strings.HasPrefix(err.Error(), prefix) {
			t.Fatal(name, err)
		}
	}
}

func TestPluginUpdateOutlivesTheWindow(t *testing.T) {
	dir := writeFolder(t)
	stopping, quit := context.WithCancel(t.Context())
	defer quit()
	asked, answer := make(chan context.Context, 1), make(chan struct{})
	source := func(ctx context.Context, _ string) (io.ReadCloser, error) {
		asked <- ctx
		select {
		case <-answer:
			return io.NopCloser(strings.NewReader("[]")), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	m := plugin.New(plugin.Options{Dir: dir, Version: "v0.3.0", UpdateSource: source})
	m.Start()
	t.Cleanup(m.Close)
	d := (&fake{}).deps(dir)
	d.Plugins = m
	d.Stopping = stopping
	svc := newService(t, d)
	check := func(ctx context.Context) <-chan error {
		done := make(chan error, 1)
		go func() {
			_, err := svc.Handle(ctx, "checkPluginUpdates", nil)
			done <- err
		}()
		return done
	}

	window, closeWindow := context.WithCancel(t.Context())
	done := check(window)
	ctx := <-asked
	closeWindow()
	if ctx.Err() != nil {
		t.Error("closing the window canceled the check")
	}
	if state := call(t, svc, "state", "")["pluginUpdates"].(map[string]any); state["checking"] != true {
		t.Error("the next window doesn't show the check", state)
	}
	close(answer)
	if err := <-done; err != nil {
		t.Error(err)
	}

	answer = make(chan struct{})
	done = check(t.Context())
	<-asked
	quit()
	if err := <-done; err == nil {
		t.Error("quitting didn't cancel the check")
	}
}
