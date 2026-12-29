// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

func TestCanceledUpdateIsNotAFailedStart(t *testing.T) {
	const want = "Could not update. The update was canceled."
	for _, at := range []string{"list", "download", "hello"} {
		t.Run(at, func(t *testing.T) {
			m, store := fakeUpdate(t, true, true, "waits")
			before := store.get("fake")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			logf, source := m.o.Logf, m.o.UpdateSource
			m.o.Logf = func(format string, args ...any) {
				logf(format, args...)
				if at == "hello" && strings.Contains(format, "waiting for hello") {
					cancel()
				}
			}
			m.o.UpdateSource = func(ctx context.Context, url string) (io.ReadCloser, error) {
				if (url == pluginupdate.ListURL) == (at == "list") && at != "hello" {
					cancel()
					<-ctx.Done()
					return nil, ctx.Err()
				}
				return source(ctx, url)
			}
			err := m.UpdatePlugin(ctx, "fake", "v1.1.0")
			got := m.PluginUpdates().Plugins["fake"]
			if err == nil || err.Error() != want || got.Error != want || got.Installed != "v1.0.0" {
				t.Fatal(err, got)
			}
			if store.get("fake") != before || fingerprintOf(t, m.o.Dir) != before || !info(m, "fake").On {
				t.Fatal("lost the old files or the permission")
			}
			dataKept(t, m)
		})
	}
}

func TestUpdateThatNeverSaysHello(t *testing.T) {
	m, store := fakeUpdate(t, true, true, "waits")
	before := store.get("fake")
	m.o.HelloWait = 300 * time.Millisecond
	began := time.Now()
	err := m.UpdatePlugin(t.Context(), "fake", "v1.1.0")
	if err == nil || err.Error() != "Version 1.1.0 didn't start, so Commander put version 1.0.0 back." {
		t.Fatal(err)
	}
	if took := time.Since(began); took > HelloWait/2 {
		t.Error("waited", took)
	}
	if store.get("fake") != before || fingerprintOf(t, m.o.Dir) != before || !info(m, "fake").On {
		t.Fatal("lost the old files or the permission")
	}
	dataKept(t, m)
	if o := New(Options{}).o; o.HelloWait != 20*time.Second {
		t.Fatal(o.HelloWait)
	}
}
