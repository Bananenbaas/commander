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

	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

const busyWords = "Commander is still working on another plugin. Try again when it's done."

func duringDownload(m *Manager, do func()) {
	source := m.o.UpdateSource
	m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
		if url != pluginupdate.ListURL {
			do()
		}
		return source(ctx, url)
	}
}

func addPlugin(t *testing.T, m *Manager, id string) {
	t.Helper()
	dir := filepath.Join(m.o.Dir, Folder, id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte("program = \"x.exe\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m.Refresh()
}

func TestSwitchingWhileOneDownloads(t *testing.T) {
	m, _ := fakeUpdate(t, true, true, "normal")
	addPlugin(t, m, "other")
	duringDownload(m, func() {
		if m.PluginUpdates().Holding {
			t.Error("the switches are held during the download")
		}
		for _, id := range []string{"other", "fake"} {
			if _, err := m.SetOn(id, false, ""); err != nil {
				t.Error(id, err)
			}
		}
	})
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if in := info(m, "fake"); in.On || in.Installed != "v1.1.0" || !in.Asked {
		t.Fatalf("switched off during the download: %+v", in)
	}
	notRunning(t, m)
}

func TestSwitchingDuringTheExchange(t *testing.T) {
	m, _ := fakeUpdate(t, true, true, "normal")
	addPlugin(t, m, "other")
	logf, asked := m.o.Logf, false
	m.o.Logf = func(format string, args ...any) {
		logf(format, args...)
		if !strings.Contains(format, "waiting for hello") {
			return
		}
		asked = true
		if !m.PluginUpdates().Holding {
			t.Error("the window can't see that the switches are held")
		}
		for _, id := range []string{"other", "fake"} {
			if _, err := m.SetOn(id, false, ""); !errors.Is(err, ErrBusy) || err.Error() != busyWords {
				t.Error(id, err)
			}
		}
		for lead, err := range map[string]error{
			"Could not update. ":  m.UpdatePlugin(t.Context(), "fake", "v1.1.0"),
			"Could not install. ": m.InstallPlugin(t.Context(), "third", "v1.1.0"),
			"Could not remove. ":  m.RemovePlugin(t.Context(), "other"),
		} {
			if !errors.Is(err, ErrBusy) || err.Error() != lead+busyWords {
				t.Error(lead, err)
			}
		}
	}
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil || !asked {
		t.Fatal(err, asked)
	}
	if m.PluginUpdates().Holding {
		t.Fatal("still held")
	}
}

func TestUpdateWaitsForASwitch(t *testing.T) {
	m, _ := fakeUpdate(t, false, false, "normal")
	entered, goOn, asked := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	duringDownload(m, func() {
		beforeOpen = func() {
			beforeOpen = nil
			close(entered)
			<-goOn
		}
		go func() {
			_, err := m.SetOn("fake", true, "")
			asked <- err
		}()
		<-entered
	})
	logf := m.o.Logf
	m.o.Logf = func(format string, args ...any) {
		logf(format, args...)
		if strings.Contains(format, "checked the manifest") {
			close(goOn)
		}
	}
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := <-asked; err != nil {
		t.Fatal(err)
	}
}

func TestChangesDuringTheDownload(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(*testing.T, *Manager)
		kept string
	}{
		{"removed", func(t *testing.T, m *Manager) {
			if err := os.RemoveAll(pluginDir(m.o.Dir)); err != nil {
				t.Error(err)
			}
			m.Refresh()
		}, ""},
		{"another version", func(t *testing.T, m *Manager) {
			if err := os.WriteFile(filepath.Join(pluginDir(m.o.Dir), "plugin-release.json"), []byte(`{"id":"fake","version":"v1.3.0"}`), 0600); err != nil {
				t.Error(err)
			}
			m.Refresh()
		}, "v1.3.0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, _ := fakeUpdate(t, false, true, "normal")
			duringDownload(m, func() { c.do(t, m) })
			err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0")
			if err == nil || !strings.HasPrefix(err.Error(), failedUpdate) {
				t.Fatal(err)
			}
			if got := m.updateStore().Version("fake"); got != c.kept || m.updateStore().HasPrevious("fake") {
				t.Fatal("updated all the same:", got)
			}
		})
	}
}

func TestInstallFindsAFolderAfterTheDownload(t *testing.T) {
	m, _ := fakeUpdate(t, false, false, "normal")
	if err := m.RemovePlugin(t.Context(), "fake"); err != nil {
		t.Fatal(err)
	}
	duringDownload(m, func() { addPlugin(t, m, "fake") })
	if err := m.InstallPlugin(t.Context(), "fake", "v1.1.0"); err == nil || !strings.HasPrefix(err.Error(), "Could not install. ") {
		t.Fatal(err)
	}
	if m.updateStore().Version("fake") != "" || len(m.List()) != 1 {
		t.Fatal("installed over the folder that came in the meantime")
	}
}

func TestIconChoiceOfAPluginThatIsGone(t *testing.T) {
	m, _ := fakeUpdate(t, false, false, "normal")
	if err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	choice := filepath.Join(m.o.Dir, "backup", "plugin-icons", "fake", "choice.json")
	if err := os.WriteFile(choice, []byte(`{"From":"v1.0.0","Changed":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	gone := false
	m.o.OnChange = func() {
		if !gone {
			gone = true
			if err := os.RemoveAll(pluginDir(m.o.Dir)); err != nil {
				t.Error(err)
			}
			m.Refresh()
		}
	}
	if err := m.PluginIcons("fake", true); err != nil {
		t.Fatal(err)
	}
	if len(m.List()) != 0 {
		t.Fatal(m.List())
	}
}
