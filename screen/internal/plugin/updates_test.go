// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

func packaged(t *testing.T, version, mode string) []byte {
	t.Helper()
	var b bytes.Buffer
	writer := zip.NewWriter(&b)
	add := func(name string, src io.Reader) {
		h := &zip.FileHeader{Name: "fake/" + name, Method: zip.Store}
		h.SetMode(0755)
		f, err := writer.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(f, src); err != nil {
			t.Fatal(err)
		}
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer exe.Close()
	if _, err := writer.Create("fake/data/"); err != nil {
		t.Fatal(err)
	}
	add("fake.exe", exe)
	add("plugin-release.json", strings.NewReader(fmt.Sprintf(`{"id":"fake","version":%q}`, version)))
	add("plugin.toml", strings.NewReader(fmt.Sprintf("program = \"fake.exe\"\nargs = [%q]\n", mode)))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func fakeUpdate(t *testing.T, on, consent bool, mode string) (*Manager, *memStore) {
	t.Helper()
	dir := fakeDir(t, "normal", on)
	live := pluginDir(dir)
	if err := os.Mkdir(filepath.Join(live, DataFolder), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(live, DataFolder, "save"), []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(live, "plugin-release.json"), []byte(`{"id":"fake","version":"v1.0.0"}`), 0600); err != nil {
		t.Fatal(err)
	}
	db := &memStore{}
	if consent {
		db.recs = map[string]string{"fake": fingerprintOf(t, dir)}
	}
	archive := packaged(t, "v1.1.0", mode)
	r := pluginupdate.Release{Version: "v1.1.0", Minimum: "v0.1.0", Zip: "game.zip", Date: "2026-12-28", SHA256: fmt.Sprintf("%x", sha256.Sum256(archive)), Size: int64(len(archive))}
	data, err := json.Marshal([]any{map[string]any{"id": "fake", "name": "Game", "repo": "https://github.com/org/game", "releases": []pluginupdate.Release{r}}})
	if err != nil {
		t.Fatal(err)
	}
	source := func(ctx context.Context, url string) (io.ReadCloser, error) {
		if url == pluginupdate.ListURL {
			return io.NopCloser(bytes.NewReader(data)), nil
		}
		return io.NopCloser(bytes.NewReader(archive)), nil
	}
	m := New(Options{Dir: dir, Version: "v0.3.0", UpdateSource: source, Consent: db, Logf: t.Logf})
	m.Start()
	t.Cleanup(m.Close)
	if err := m.CheckPluginUpdates(t.Context()); err != nil {
		t.Fatal(err)
	}
	if in := m.PluginUpdates().Plugins["fake"]; in.Available != "v1.1.0" {
		t.Fatal(in)
	}
	return m, db
}

func offerVersion(t *testing.T, m *Manager, versions ...string) {
	t.Helper()
	archives := map[string][]byte{}
	var releases []pluginupdate.Release
	for _, version := range versions {
		archives[version] = packaged(t, version, "normal")
		releases = append(releases, pluginupdate.Release{Version: version, Minimum: "v0.1.0", Zip: "game.zip", Date: "2026-12-29", Changes: []string{"New in " + version},
			SHA256: fmt.Sprintf("%x", sha256.Sum256(archives[version])), Size: int64(len(archives[version]))})
	}
	data, err := json.Marshal([]any{map[string]any{"id": "fake", "name": "Game", "repo": "https://github.com/org/game", "releases": releases}})
	if err != nil {
		t.Fatal(err)
	}
	m.o.UpdateSource = func(_ context.Context, url string) (io.ReadCloser, error) {
		for version, archive := range archives {
			if strings.Contains(url, "/"+version+"/") {
				return io.NopCloser(bytes.NewReader(archive)), nil
			}
		}
		return io.NopCloser(bytes.NewReader(data)), nil
	}
}

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("waited too long")
		}
	}
}

func dataKept(t *testing.T, m *Manager) {
	t.Helper()
	if got := read(t, filepath.Join(pluginDir(m.o.Dir), DataFolder, "save")); got != "mine" {
		t.Fatal(got)
	}
	if _, err := os.Lstat(filepath.Join(m.updateStore().Previous("fake"), DataFolder)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("data in backup: %v", err)
	}
}

func TestUpdateAndRestoreTwice(t *testing.T) {
	m, store := fakeUpdate(t, true, true, "normal")
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.2.0"); err == nil {
		t.Fatal("installed another release")
	}
	for i, v := range []string{"v1.1.0", "v1.0.0", "v1.1.0", "v1.0.0"} {
		var err error
		if i%2 == 0 {
			err = m.UpdatePlugin(t.Context(), "fake", v)
		} else {
			err = m.RestorePlugin(t.Context(), "fake")
		}
		if err != nil {
			t.Fatal(err)
		}
		got := m.PluginUpdates().Plugins["fake"]
		if got.Installed != v || (got.Previous == "") != (i%2 == 1) || !info(m, "fake").On || store.get("fake") != fingerprintOf(t, m.o.Dir) {
			t.Fatal(got)
		}
		dataKept(t, m)
	}
}

func TestAReleaseTakenOffTheList(t *testing.T) {
	m, store := fakeUpdate(t, true, true, "normal")
	before := store.get("fake")
	m.o.UpdateSource = func(_ context.Context, url string) (io.ReadCloser, error) {
		if url != pluginupdate.ListURL {
			t.Error("downloaded a release that was taken off the list")
		}
		return io.NopCloser(strings.NewReader(`[{"id":"fake","name":"Game","repo":"https://github.com/org/game"}]`)), nil
	}
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err == nil {
		t.Fatal("installed a release that was taken off the list")
	}
	if store.get("fake") != before || fingerprintOf(t, m.o.Dir) != before || !info(m, "fake").On {
		t.Fatal("changed the plugin")
	}
	dataKept(t, m)
}

func TestAnUnfinishedUpdateHoldsOnlyItsOwnPlugin(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	if err := os.MkdirAll(filepath.Join(dir, "backup"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "backup", "plugin-update.json"), []byte(`{"ID":"other","Step":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	m := New(Options{Dir: dir, Version: "v0.3.0", Consent: &memStore{recs: map[string]string{"fake": fingerprintOf(t, dir)}}, Logf: t.Logf})
	m.Start()
	t.Cleanup(m.Close)
	if !info(m, "fake").On || m.updates.broken != "other" {
		t.Fatal(info(m, "fake"), m.updates.broken)
	}
	if err := m.CheckPluginUpdates(t.Context()); err == nil {
		t.Fatal("updates while one is unfinished")
	}
	m.mu.Lock()
	m.updates.broken = "fake"
	held := m.onLocked("fake")
	m.mu.Unlock()
	if held {
		t.Fatal("started the plugin of the unfinished update")
	}
}

func TestUpdateWithoutHello(t *testing.T) {
	m, store := fakeUpdate(t, true, true, "nohello")
	before := store.get("fake")
	err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0")
	if err == nil || err.Error() != "Version 1.1.0 didn't start, so Commander put version 1.0.0 back." {
		t.Fatal(err)
	}
	if store.get("fake") != before || fingerprintOf(t, m.o.Dir) != before || !info(m, "fake").On {
		t.Fatal("lost old files or permission")
	}
	dataKept(t, m)
}

func TestUpdateWhileOff(t *testing.T) {
	for _, state := range []string{"allowed", "changed", "new"} {
		t.Run(state, func(t *testing.T) {
			m, store := fakeUpdate(t, false, state != "new", "normal")
			if state == "changed" {
				if err := os.WriteFile(filepath.Join(pluginDir(m.o.Dir), "extra"), []byte("edit"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
				t.Fatal(err)
			}
			notRunning(t, m)
			if (store.get("fake") != "") != (state == "allowed") {
				t.Fatal(store.get("fake"))
			}
			if state != "allowed" {
				q, err := m.SetOn("fake", true, "")
				if q == nil || err != nil {
					t.Fatalf("question %v: %v", q, err)
				}
			}
			dataKept(t, m)
		})
	}
}

func TestChangedRunningPluginStaysOffAfterTheUpdate(t *testing.T) {
	m, store := fakeUpdate(t, true, true, "normal")
	if err := os.WriteFile(filepath.Join(pluginDir(m.o.Dir), "extra"), []byte("edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if info(m, "fake").On || store.get("fake") != "" {
		t.Fatal("permission carried over after an edit")
	}
	notRunning(t, m)
	q, err := m.SetOn("fake", true, "")
	if err != nil || q == nil || !q.Changed {
		t.Fatalf("expected a new question: %v %v", q, err)
	}
}

func TestPluginChangedBeforeTheStartLeavesNoPermissionAfterTheUpdate(t *testing.T) {
	first, store := fakeUpdate(t, true, true, "normal")
	first.Close()
	if err := os.WriteFile(filepath.Join(pluginDir(first.o.Dir), "extra"), []byte("edit"), 0600); err != nil {
		t.Fatal(err)
	}
	m := New(first.o)
	m.Start()
	t.Cleanup(m.Close)
	for end := time.Now().Add(10 * time.Second); info(m, "fake").Status != StatusChanged; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("status %q", info(m, "fake").Status)
		}
	}
	if err := m.CheckPluginUpdates(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if got := store.get("fake"); info(m, "fake").On || got != "" {
		t.Fatalf("on %t, saved permission %q", info(m, "fake").On, got)
	}
	notRunning(t, m)
}

func TestCacheAndEditedBackup(t *testing.T) {
	m, store := fakeUpdate(t, false, true, "normal")
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	m.Close()
	next := New(Options{Dir: m.o.Dir, Version: m.o.Version, Consent: store, UpdateSource: func(context.Context, string) (io.ReadCloser, error) {
		t.Fatal("unexpected download")
		return nil, os.ErrNotExist
	}})
	next.Start()
	defer next.Close()
	got := next.PluginUpdates()
	if got.Checked == "" || !got.Plugins["fake"].Listed {
		t.Fatal(got)
	}
	if err := os.WriteFile(filepath.Join(next.updateStore().Previous("fake"), "extra"), []byte("edited backup"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := next.RestorePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	if store.get("fake") != "" {
		t.Fatal("approved an edited backup")
	}
}

func TestSecondUpdateAndClose(t *testing.T) {
	m, _ := fakeUpdate(t, false, true, "normal")
	entered := make(chan struct{})
	m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	done := make(chan error, 1)
	go func() { done <- m.UpdatePlugin(t.Context(), "fake", "v1.1.0") }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("no download")
	}
	if err := m.RestorePlugin(t.Context(), "fake"); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	if info := m.PluginUpdates().Plugins["fake"]; !info.Busy || info.Action != "update" {
		t.Fatal("expected busy")
	}
	m.Close()
	if err := <-done; err == nil {
		t.Fatal("installed on close")
	}
	if info := m.PluginUpdates().Plugins["fake"]; info.Busy || info.Error == "" || info.Action != "update" {
		t.Fatal(info)
	}
	dataKept(t, m)
}

func TestValidationOnlyRejectsBadContents(t *testing.T) {
	dir := fakeDir(t, "normal", false)
	r := replacement{version: "v1.1.0"}
	check := func() {
		t.Helper()
		for _, same := range []error{nil, os.ErrPermission} {
			err := r.validate("fake", pluginDir(dir), func() error { return same })
			if err == nil || errors.Is(err, pluginupdate.ErrRejected) != (same == nil) {
				t.Fatal(same, err)
			}
		}
	}
	put := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(pluginDir(dir), name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check()
	put("plugin-release.json", "bad")
	check()
	put("plugin-release.json", `{"id":"fake","version":"v1.1.0"}`)
	for _, manifest := range []string{"bad", `program = "gone.exe"`, `program = "a*b.exe"`, `program = "a\u0000b.exe"`, `program = "../fake.exe"`} {
		put(ManifestFile, manifest)
		check()
	}
}
