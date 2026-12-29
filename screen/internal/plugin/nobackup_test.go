// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func linkFolder(t *testing.T, target, path string) {
	t.Helper()
	err := os.Symlink(target, path)
	if err != nil && runtime.GOOS == "windows" {
		err = exec.Command("cmd", "/c", "mklink", "/J", path, target).Run()
	}
	if err != nil {
		t.Skipf("NOT TESTED: this account can't make a link to a folder: %v", err)
	}
}

func TestPluginsRunWithoutTheBackupFolder(t *testing.T) {
	const want = "Commander can't open its backup folder, so it can't install, update, or remove plugins. The reason is in the log."
	for _, c := range []struct {
		name, reason string
		make         func(*testing.T, string)
	}{
		{"link", "backup is a link or not a folder", func(t *testing.T, path string) { linkFolder(t, t.TempDir(), path) }},
		{"file", "backup is a link or not a folder", func(t *testing.T, path string) {
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
		}},
		{"damaged journal", "unexpected end of JSON input", func(t *testing.T, path string) {
			if err := os.MkdirAll(path, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(path, "plugin-update.json"), []byte("{"), 0600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := fakeDir(t, "normal", true)
			c.make(t, filepath.Join(dir, "backup"))
			good, _ := fakeUpdate(t, false, false, "normal")
			began := time.Now()
			lg := &logs{}
			m := New(Options{Dir: dir, Version: "v0.3.0", UpdateSource: good.o.UpdateSource, Logf: lg.logf, Consent: &memStore{recs: map[string]string{"fake": fingerprintOf(t, dir)}}})
			m.Start()
			t.Cleanup(m.Close)
			if took := time.Since(began); c.name != "damaged journal" && took > 2*time.Second {
				t.Error("the start waited", took)
			}
			waitFor(t, "running", lg, func() bool { return info(m, "fake").Status == StatusRunning })
			if in := info(m, "fake"); in.Unfinished || !in.On {
				t.Errorf("%+v", in)
			}
			if !strings.Contains(lg.String(), c.reason) {
				t.Errorf("no reason in the log: %s", lg)
			}
			if err := m.CheckPluginUpdates(t.Context()); err != nil {
				t.Error("the check:", err)
			}
			if got := m.PluginUpdates().Plugins["fake"].Available; got != "v1.1.0" {
				t.Error("the offer:", got)
			}
			for action, err := range map[string]error{
				"update":  m.UpdatePlugin(t.Context(), "fake", "v1.1.0"),
				"restore": m.RestorePlugin(t.Context(), "fake"),
				"remove":  m.RemovePlugin(t.Context(), "fake"),
				"install": m.InstallPlugin(t.Context(), "other", "v1.1.0"),
			} {
				if err == nil || err.Error() != want {
					t.Error(action, err)
				}
			}
			for _, on := range []bool{false, true} {
				if _, err := m.SetOn("fake", on, ""); err != nil {
					t.Error("the switch:", err)
				}
			}
			waitFor(t, "running again", lg, func() bool { return info(m, "fake").Status == StatusRunning })
		})
	}
}
