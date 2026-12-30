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
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); !errors.Is(err, ErrBusy) {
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
	linkFolder(t, t.TempDir(), filepath.Join(pluginDir(m.o.Dir), "elsewhere"))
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

func TestRecoveryReadsSettingsAgain(t *testing.T) {
	for _, retry := range []bool{false, true} {
		dir := fakeDir(t, "normal", false)
		s := New(Options{Dir: dir}).updateStore()
		x, err := s.BeginRemoval("fake")
		if err != nil {
			t.Fatal(err)
		}
		if err := x.Apply(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, Folder, SettingsFile)
		if err := os.WriteFile(path, []byte("["), 0600); err != nil {
			t.Fatal(err)
		}
		other := Entry{On: true, Seen: "files"}
		m := New(Options{Dir: dir, Consent: &memStore{}, Logf: func(format string, args ...any) {
			if retry && strings.Contains(format, "cannot be read") {
				if err := SaveSettings(dir, map[string]Entry{"fake": {}, "other": other}); err != nil {
					t.Fatal(err)
				}
			}
		}})
		m.Start()
		m.Close()
		journal := filepath.Join(dir, "backup", "plugin-update.json")
		if !retry {
			if read(t, path) != "[" || m.updates.broken != "fake" {
				t.Error("overwrote unreadable settings or released the plugin")
			}
			if _, err := os.Stat(journal); err != nil {
				t.Error(err)
			}
			continue
		}
		got, err := LoadSettings(dir)
		if err != nil || len(got) != 1 || got["other"] != other {
			t.Errorf("after retry: %v, %v", got, err)
		}
		if _, err := os.Stat(journal); !errors.Is(err, os.ErrNotExist) {
			t.Error("journal after retry", err)
		}
	}
}

func TestUnfinishedRemovalStopsTheSwitch(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "running", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	path := filepath.Join(dir, Folder, SettingsFile)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	err := m.RemovePlugin(t.Context(), "fake")
	in := info(m, "fake")
	if err == nil || in.On || !in.Unfinished || in.Status != unfinished || m.PluginUpdates().Plugins["fake"].Error != err.Error() {
		t.Errorf("after removal: %+v, %v", in, err)
	}
	if _, err := m.SetOn("fake", true, ""); err == nil || err.Error() != unfinished {
		t.Errorf("switch: %v", err)
	}
}

func TestWithdrawnInstallError(t *testing.T) {
	m, _ := fakeUpdate(t, false, false, "normal")
	if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	source := m.o.UpdateSource
	for _, list := range []string{"[]", `[{"id":"fake","name":"Game","repo":"https://github.com/org/game"}]`} {
		m.o.UpdateSource = func(context.Context, string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(list)), nil
		}
		err := m.InstallPlugin(t.Context(), "fake", "v1.1.0")
		got := m.PluginUpdates().Available
		if err == nil || len(got) != 1 || got[0].Name != "Game" || got[0].Error != err.Error() || got[0].Version != "" {
			t.Fatalf("withdrawn: %v, %v", got, err)
		}
		m.o.UpdateSource = source
		if err := m.CheckPluginUpdates(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := m.PluginUpdates().Available; len(got) != 1 || got[0].Error != "" {
			t.Fatal(got)
		}
	}
}

func TestUnfinishedInstallStopsTheSwitch(t *testing.T) {
	m, _ := fakeUpdate(t, false, false, "normal")
	if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(m.o.Dir, Folder, SettingsFile)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	err := m.InstallPlugin(t.Context(), "fake", "v1.1.0")
	in := info(m, "fake")
	if err == nil || in.On || !in.Unfinished || in.Status != unfinished {
		t.Fatalf("after installation: %+v, %v", in, err)
	}
	if _, err := m.SetOn("fake", true, ""); err == nil || err.Error() != unfinished {
		t.Errorf("switch: %v", err)
	}
}

func TestRemovalKeepsOnlyChangedOrUntrackedCopies(t *testing.T) {
	m, _ := installedUpdate(t, false, false, "normal")
	if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(m.o.Dir, "backup", "removed-plugins", "fake")
	for _, changed := range []bool{false, true} {
		if err := m.InstallPlugin(t.Context(), "fake", "v1.1.0"); err != nil {
			t.Fatal(err)
		}
		if changed {
			if err := os.WriteFile(filepath.Join(saved, "extra"), []byte("mine"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
			t.Fatal(err)
		}
		if !changed {
			if _, err := os.Stat(saved + ".2"); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("kept an unchanged installation", err)
			}
		} else if read(t, filepath.Join(saved+".2", "extra")) != "mine" {
			t.Fatal("lost the changed copy")
		}
	}
}
