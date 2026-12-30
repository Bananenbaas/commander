// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func again(t *testing.T, m *Manager) *Manager {
	t.Helper()
	m.Close()
	next := New(m.o)
	next.Start()
	t.Cleanup(next.Close)
	return next
}

func wantFiles(t *testing.T, when string, m *Manager, want string) {
	t.Helper()
	if got := m.PluginUpdates().Plugins["fake"].Files; got != want {
		t.Errorf("%s: the files are %q, want %q", when, got, want)
	}
}

func TestWhoInstalledTheFiles(t *testing.T) {
	m, store := fakeUpdate(t, false, false, "normal")
	wantFiles(t, "a folder with a listed name", m, FilesOther)
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, "after an update", m, FilesOurs)
	if err := m.RestorePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, "back to files Commander didn't install", m, FilesOther)
	if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	if err := m.InstallPlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, "after an installation", m, FilesOurs)

	m = again(t, m)
	wantFiles(t, "before Commander read the files", m, "")
	q, err := m.SetOn("fake", true, "")
	if err != nil || q == nil {
		t.Fatal(q, err)
	}
	wantFiles(t, "at the question", m, FilesOurs)
	if _, err := m.SetOn("fake", true, q.Files); err != nil {
		t.Fatal(err)
	}
	m = again(t, m)
	waitUntil(t, func() bool { return m.PluginUpdates().Plugins["fake"].Files == FilesOurs })

	if _, err := m.SetOn("fake", false, ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir(m.o.Dir), "extra.dll"), []byte("not ours"), 0600); err != nil {
		t.Fatal(err)
	}
	if q, err := m.SetOn("fake", true, ""); err != nil || q == nil {
		t.Fatal(q, err)
	}
	wantFiles(t, "after a change by hand", m, FilesOther)
	if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	addPlugin(t, m, "fake")
	wantFiles(t, "put there again by hand", m, FilesOther)
	if store.get("fake") != "" {
		t.Error("kept a permission")
	}
}

func TestBackToFilesCommanderInstalled(t *testing.T) {
	m, _ := fakeUpdate(t, false, false, "normal")
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	offerVersion(t, m, "v1.2.0")
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.2.0"); err != nil {
		t.Fatal(err)
	}
	if err := m.RestorePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, "back to an installed version", m, FilesOurs)
	if got := m.PluginUpdates().Plugins["fake"].Installed; got != "v1.1.0" {
		t.Fatal(got)
	}
}

func TestAfterGoingBack(t *testing.T) {
	m, _ := fakeUpdate(t, true, true, "normal")
	if got := m.PluginUpdates().Plugins["fake"]; got.WentBack || got.Previous != "" {
		t.Fatal(got)
	}
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if got := m.PluginUpdates().Plugins["fake"]; got.WentBack || got.Previous != "v1.0.0" || got.UpdatedFrom != "v1.0.0" {
		t.Fatal(got)
	}
	if err := m.RestorePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	want := func(when string, m *Manager, previous string) {
		t.Helper()
		got := m.PluginUpdates().Plugins["fake"]
		if !got.WentBack || got.UpdatedFrom != "v1.1.0" || got.Previous != previous || got.Installed != "v1.0.0" {
			t.Errorf("%s: %+v", when, got)
		}
		if previous == "" {
			if err := m.RestorePlugin(t.Context(), "fake"); err == nil || err.Error() != "Could not update. There's no previous version." {
				t.Error(when, err)
			}
		}
	}
	want("after going back", m, "")
	m = again(t, m)
	want("after a restart", m, "")
	choice := filepath.Join(m.o.Dir, "backup", "plugin-icons", "fake", "choice.json")
	for _, history := range []string{`{"From":"v1.1.0","Changed":false,"Keep":false}`, `{"From":"v1.1.0","Back":true}`} {
		if err := os.WriteFile(choice, []byte(history), 0600); err != nil {
			t.Fatal(err)
		}
		m.Refresh()
		want(history, m, "")
	}
}

func TestGoingBackByVersion(t *testing.T) {
	for _, c := range []struct {
		installed, previous, offer string
		back, want                 bool
	}{
		{"v1.1.0", "v1.0.0", "", false, true},
		{"v1.1.0", "v1.0.0", "v1.2.0", true, true},
		{"v1.0.0", "v1.1.0", "", true, false},
		{"v1.0.0", "v1.0.0", "", false, false},
		{"v1.1.0", "unknown", "", false, true},
		{"v1.1.0", "unknown", "", true, false},
		{"", "v1.0.0", "", false, true},
		{"", "v1.1.0", "", true, false},
		{"", "v1.1.0", "v1.1.0", false, false},
		{"v1.1.0", "", "", false, false},
	} {
		r := releaseInfo{installed: c.installed, previous: c.previous}
		r.history.Back = c.back
		if got := r.goesBack(c.offer); got != c.want {
			t.Errorf("%+v: %t", c, got)
		}
	}
	var old releaseInfo
	if err := json.Unmarshal([]byte(`{"From":"v1.0.0","Changed":true,"Keep":true}`), &old.history); err != nil {
		t.Fatal(err)
	}
	old.installed = "v1.1.0"
	if old.wentBack() || old.history.From != "v1.0.0" || !old.history.Changed || !old.history.Keep {
		t.Fatal(old)
	}
}

func TestANewerVersionJustCameOut(t *testing.T) {
	t.Run("update", func(t *testing.T) {
		const want = "Could not update. A newer version just came out. Select Update again to get it."
		m, _ := fakeUpdate(t, false, true, "normal")
		addPlugin(t, m, "other")
		offerVersion(t, m, "v1.2.0", "v1.1.0")
		err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0")
		got := m.PluginUpdates().Plugins["fake"]
		if err == nil || err.Error() != want || got.Error != want || got.Action != "update" || got.Installed != "v1.0.0" {
			t.Fatal(err, got)
		}
		if got.Available != "v1.2.0" || len(got.Changes) != 1 || got.Changes[0] != "New in v1.2.0" {
			t.Fatal("the card has the old offer:", got)
		}
		if err := m.RemovePlugin(t.Context(), "other"); err != nil {
			t.Fatal(err)
		}
		if got := m.PluginUpdates().Plugins["fake"].Error; got != "" {
			t.Fatal("still there after the next action:", got)
		}
		if err := m.UpdatePlugin(t.Context(), "fake", "v1.2.0"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("install", func(t *testing.T) {
		const want = "Could not install. A newer version just came out. Select Install again to get it."
		m, _ := fakeUpdate(t, false, true, "normal")
		if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
			t.Fatal(err)
		}
		addPlugin(t, m, "other")
		offerVersion(t, m, "v1.2.0", "v1.1.0")
		err := m.InstallPlugin(t.Context(), "fake", "v1.1.0")
		got := m.PluginUpdates().Available
		if err == nil || err.Error() != want || len(got) != 1 || got[0].Error != want || got[0].Version != "v1.2.0" {
			t.Fatal(err, got)
		}
		if err := m.RemovePlugin(t.Context(), "other"); err != nil {
			t.Fatal(err)
		}
		if got := m.PluginUpdates().Available; got[0].Error != "" {
			t.Fatal("still there after the next action:", got)
		}
	})
	t.Run("withdrawn for an older one", func(t *testing.T) {
		m, _ := fakeUpdate(t, false, true, "normal")
		offerVersion(t, m, "v1.0.5")
		if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err == nil || err.Error() != "Could not update. That version isn't on offer anymore." {
			t.Fatal(err)
		}
	})
}

func TestCheckedSinceTheStart(t *testing.T) {
	m, _ := fakeUpdate(t, false, false, "normal")
	if !m.PluginUpdates().CheckedNow {
		t.Error("a check that worked doesn't count")
	}
	m = again(t, m)
	if got := m.PluginUpdates(); got.CheckedNow || got.Checked == "" || got.Plugins["fake"].Available != "v1.1.0" {
		t.Error("from the saved list:", got)
	}
	source := m.o.UpdateSource
	m.o.UpdateSource = func(context.Context, string) (io.ReadCloser, error) { return nil, errors.New("offline") }
	if err := m.CheckPluginUpdates(t.Context()); err == nil || m.PluginUpdates().CheckedNow {
		t.Error("a check that failed counts", err)
	}
	m.o.UpdateSource = source
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil || !m.PluginUpdates().CheckedNow {
		t.Error("the list read for an update doesn't count", err)
	}
}

func TestSecondUpdateKeepsTheOriginalFiles(t *testing.T) {
	m, _ := fakeUpdate(t, false, false, "normal")
	if err := os.WriteFile(filepath.Join(pluginDir(m.o.Dir), "custom"), []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	original := fingerprintOf(t, m.o.Dir)
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	offerVersion(t, m, "v1.2.0")
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.2.0"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(m.o.Dir, "backup", "removed-plugins", "fake.2")
	if fp, err := Fingerprint(dir); err != nil || fp != original {
		t.Fatal(fp, err)
	}
	if err := m.RestorePlugin(t.Context(), "fake"); err != nil || m.updateStore().Version("fake") != "v1.1.0" {
		t.Fatal(err)
	}
}
