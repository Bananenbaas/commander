// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

func TestFreshInstallAndOldPermission(t *testing.T) {
	m, store := fakeUpdate(t, false, false, "normal")
	if err := os.RemoveAll(pluginDir(m.o.Dir)); err != nil {
		t.Fatal(err)
	}
	m.Refresh()
	for _, version := range []string{"", "v1.0.0", "v1.2.0"} {
		if err := m.InstallPlugin(t.Context(), "fake", version); err == nil {
			t.Fatal("accepted", version)
		}
	}
	if err := m.InstallPlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	fp := fingerprintOf(t, m.o.Dir)
	if !m.PluginUpdates().Plugins["fake"].Fresh || info(m, "fake").On {
		t.Fatal(m.PluginUpdates())
	}
	if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	if err := store.Save("fake", fp); err != nil {
		t.Fatal(err)
	}
	if err := SaveSettings(m.o.Dir, map[string]Entry{"fake": {On: true}}); err != nil {
		t.Fatal(err)
	}
	m.Close()
	next := New(m.o)
	next.Start()
	defer next.Close()
	if err := next.InstallPlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if info(next, "fake").On || store.get("fake") != "" {
		t.Fatal("installed with an old yes")
	}
	q, err := next.SetOn("fake", true, "")
	if err != nil || q == nil || q.Files != fp || q.Changed {
		t.Fatal(q, err)
	}
	if _, err := next.SetOn("fake", true, q.Files); err != nil {
		t.Fatal(err)
	}
	if _, err := next.SetOn("fake", false, ""); err != nil || next.PluginUpdates().Plugins["fake"].Fresh {
		t.Fatal(next.PluginUpdates(), err)
	}
}

func TestRemovalAfterUpdateAndReinstall(t *testing.T) {
	m, store := fakeUpdate(t, true, true, "normal")
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
			t.Fatal(err)
		}
		if len(m.List()) != 0 || m.updateStore().HasPrevious("fake") || store.get("fake") != "" || store.get(backupConsent+"fake") != "" {
			t.Fatal(m.List())
		}
		saved := filepath.Join(m.o.Dir, "backup", "removed-plugins", "fake", DataFolder, "save")
		if read(t, saved) != "mine" {
			t.Fatal("lost the data")
		}
		if m.Fill(button("{value}")).Title != "fake is off." || len(m.Signals()) != 0 {
			t.Fatal("the missing plugin still supplies values")
		}
		if err := m.Action(action.Plugin{Plugin: "fake", Action: "set"}, true, nil); !errors.Is(err, ErrUnknown) {
			t.Fatal(err)
		}
		if i == 0 {
			if err := m.InstallPlugin(t.Context(), "fake", "v1.1.0"); err != nil {
				t.Fatal(err)
			}
			dataKept(t, m)
			if p := m.PluginUpdates().Plugins["fake"]; p.Previous != "" || p.NewIcons || info(m, "fake").On {
				t.Fatal(p)
			}
		}
	}
}

func TestRemoveUnlistedAndRunning(t *testing.T) {
	m, lg := start(t, fakeDir(t, "normal", true), Options{})
	waitFor(t, "running", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	m.mu.Lock()
	run := m.plugins["fake"].latest
	m.mu.Unlock()
	if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-run.done:
	default:
		t.Fatal("removed before the end")
	}
	if len(m.List()) != 0 || len(m.PluginUpdates().Available) != 0 {
		t.Fatal(m.PluginUpdates())
	}
}

func TestInstallChecksTheDownload(t *testing.T) {
	m, _ := fakeUpdate(t, false, false, "normal")
	if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	source := m.o.UpdateSource
	var checked bool
	m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
		if url == pluginupdate.ListURL {
			checked = true
			return source(ctx, url)
		}
		if !checked {
			t.Fatal("downloaded before checking")
		}
		body, err := source(ctx, url)
		if err != nil {
			return nil, err
		}
		defer body.Close()
		b, err := io.ReadAll(body)
		b[len(b)-1] ^= 1
		return io.NopCloser(strings.NewReader(string(b))), err
	}
	err := m.InstallPlugin(t.Context(), "fake", "v1.1.0")
	a := m.PluginUpdates().Available
	if err == nil || !checked || len(m.List()) != 0 || len(a) != 1 || a[0].Error != err.Error() || !strings.HasPrefix(err.Error(), "Could not install. ") {
		t.Fatal(err, a)
	}
}

func TestInstallAndRemoveShareTheGate(t *testing.T) {
	m, _ := fakeUpdate(t, false, false, "normal")
	if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	wait := make(chan struct{})
	m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
		close(wait)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	done := make(chan error, 1)
	go func() { done <- m.InstallPlugin(t.Context(), "fake", "v1.1.0") }()
	<-wait
	if a := m.PluginUpdates().Available; len(a) != 1 || !a[0].Busy {
		t.Fatal(a)
	}
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); !errors.Is(err, errBusy) {
		t.Fatal(err)
	}
	if err := m.RemovePlugin(t.Context(), "fake"); err == nil {
		t.Fatal("remove during install")
	}
	m.Close()
	if err := <-done; err == nil || len(m.List()) != 0 {
		t.Fatal(err)
	}
}

func TestRemovalWithALink(t *testing.T) {
	m, db := fakeUpdate(t, false, true, "normal")
	before := db.get("fake")
	target := t.TempDir()
	path := filepath.Join(pluginDir(m.o.Dir), "elsewhere")
	if err := os.Symlink(target, path); err != nil {
		t.Skip(err)
	}
	err := m.RemovePlugin(t.Context(), "fake")
	state := m.PluginUpdates().Plugins["fake"]
	if err == nil || state.Error != err.Error() || state.Busy || state.Action != "remove" || db.get("fake") != before {
		t.Fatal(err, state)
	}
	dataKept(t, m)
}

func TestAvailableByName(t *testing.T) {
	m, _ := fakeUpdate(t, false, false, "normal")
	m.mu.Lock()
	list := m.updates.catalog.Entries
	e := list["fake"]
	e.Name = "Alpha"
	list["FAKE"] = e
	list["empty"] = pluginupdate.Entry{Name: "Empty"}
	list["alpha"] = e
	e.Name = "Zulu"
	e.Releases = append([]pluginupdate.Release{}, e.Releases...)
	e.Releases[0].Minimum = "v9.0.0"
	list["zulu"] = e
	m.mu.Unlock()
	got := m.PluginUpdates().Available
	if len(got) != 2 || got[0].ID != "alpha" || got[0].Version != "v1.1.0" || got[1].ID != "zulu" || !got[1].NeedsCommander {
		t.Fatal(got)
	}
}
