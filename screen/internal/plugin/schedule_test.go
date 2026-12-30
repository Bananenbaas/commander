// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

func TestPluginSchedule(t *testing.T) {
	now := time.Unix(2000000000, 0)
	on, game, fail := false, false, false
	calls := 0
	var next int64
	s := NewSchedule(func(ctx context.Context) error {
		if game {
			return ErrDeferred
		}
		calls++
		if fail {
			return errors.New("offline")
		}
		return nil
	})
	s.Load = func() (bool, int64, error) { return on, next, nil }
	s.Save = func(at int64) error { next = at; return nil }
	check := func(want time.Duration, count int) {
		t.Helper()
		if delay := s.tick(t.Context(), now); delay != want || calls != count {
			t.Fatal(delay, calls)
		}
	}
	check(24*time.Hour, 0)
	on, game = true, true
	check(time.Minute, 0)
	game, fail = false, true
	check(time.Hour, 1)
	now = now.Add(5 * time.Minute)
	check(55*time.Minute, 1)
	now = now.Add(55 * time.Minute)
	fail = false
	check(24*time.Hour, 2)
	now = now.Add(23 * time.Hour)
	check(time.Hour, 2)
	now = now.Add(time.Hour)
	check(24*time.Hour, 3)
}

func TestAllGamePrograms(t *testing.T) {
	cfg := &layout.Config{Games: []layout.Game{{Program: "one"}, {}, {Program: "two"}}}
	if GamesIdle(nil, nil) || GamesIdle(cfg, func([]string) (map[string]bool, error) { return nil, errors.New("unknown") }) {
		t.Fatal("unknown counted as idle")
	}
	for _, running := range []string{"one", "two", ""} {
		ok := GamesIdle(cfg, func(names []string) (map[string]bool, error) {
			if len(names) != 2 {
				t.Fatal(names)
			}
			return map[string]bool{"one": running == "one", "two": running == "two"}, nil
		})
		if ok != (running == "") {
			t.Fatal(running)
		}
	}
}

func TestAutomaticSerialAndFresh(t *testing.T) {
	m, _ := installedUpdate(t, true, true, "normal")
	source := m.o.UpdateSource
	lists := 0
	m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
		if url == pluginupdate.ListURL {
			lists++
		} else if lists != 2 {
			t.Fatal(lists)
		}
		return source(ctx, url)
	}
	duringDownload(m, func() {
		if err := m.RestorePlugin(t.Context(), "fake"); !errors.Is(err, ErrBusy) {
			t.Fatal(err)
		}
		if err := setOn(m, false, false); err != nil {
			t.Fatal(err)
		}
	})
	if err := m.AutoUpdate(t.Context(), idle, nil); err != nil || m.updateStore().Version("fake") != "v1.0.0" || info(m, "fake").On {
		t.Fatal(err)
	}
}

func TestDisableCancelsTheDownload(t *testing.T) {
	m, _ := installedUpdate(t, true, true, "normal")
	s := NewSchedule(func(ctx context.Context) error { return m.AutoUpdate(ctx, idle, nil) })
	s.Load = func() (bool, int64, error) { return true, 0, nil }
	s.Save = func(int64) error { t.Fatal("saved canceled check"); return nil }
	duringDownload(m, func() { s.Wake() })
	s.tick(t.Context(), time.Unix(2000000000, 0))
	if m.updateStore().Version("fake") != "v1.0.0" || !info(m, "fake").On {
		t.Fatal("changed the plugin")
	}
}

func TestQuitCancelsPluginCheck(t *testing.T) {
	m, _ := installedUpdate(t, true, true, "normal")
	started := make(chan struct{})
	m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	done := make(chan error, 1)
	go func() { done <- m.AutoUpdate(t.Context(), idle, nil) }()
	<-started
	m.Close()
	if err := <-done; err == nil || m.updateStore().Version("fake") != "v1.0.0" {
		t.Fatal(err)
	}
}

func TestAutomaticChecksFilesAgain(t *testing.T) {
	m, db := installedUpdate(t, true, true, "normal")
	before := db.get("fake")
	duringDownload(m, func() {
		if err := os.WriteFile(filepath.Join(pluginDir(m.o.Dir), "extra"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	})
	if err := m.AutoUpdate(t.Context(), idle, nil); err != nil || db.get("fake") != before || m.updateStore().Version("fake") != "v1.0.0" {
		t.Fatal(err)
	}
}
