// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/secondfile"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

const (
	oldTag, newTag         = "v0.5.0", "v0.6.0"
	oldSecond, newSecond   = "commander-devices-0.5.0.exe", "commander-devices-0.6.0.exe"
	oldProgram, newProgram = "MZ the program of 0.5.0", "MZ the program of 0.6.0"

	releaseAddress = "/Bananenbaas/commander/releases/download/" + newTag + "/"
)

func sumOf(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

type pretendGithub struct {
	mu     sync.Mutex
	asked  []string
	files  map[string]string
	before func(w http.ResponseWriter, r *http.Request, name string)
	half   func()
	client *update.Client
}

func newPretendGithub(logf func(string, ...any)) (*pretendGithub, func()) {
	g := &pretendGithub{files: map[string]string{update.ExeAsset: "new", newSecond: newProgram}}
	g.files[update.SumsAsset] = sumOf("new") + "  " + update.ExeAsset + "\n" + sumOf(newProgram) + "  " + newSecond + "\n"
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, releaseAddress)
		g.mu.Lock()
		g.asked = append(g.asked, name)
		content, isThere := g.files[name]
		g.mu.Unlock()
		if g.before != nil {
			g.before(w, r, name)
		}
		if !isThere {
			http.NotFound(w, r)
			return
		}
		if g.half != nil {
			fmt.Fprint(w, content[:2])
			w.(http.Flusher).Flush()
			g.half()
			content = content[2:]
		}
		fmt.Fprint(w, content)
	}))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	g.client = &update.Client{Logf: logf, HTTP: &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig:   &tls.Config{RootCAs: pool, ServerName: "example.com"},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, srv.Listener.Addr().String())
		},
	}}}
	return g, srv.Close
}

func (g *pretendGithub) requests() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.asked)
}

func (g *pretendGithub) release() update.Release {
	rel := update.Release{Tag: newTag, Page: "https://github.com/Bananenbaas/commander/releases/tag/" + newTag}
	for _, name := range []string{update.ExeAsset, update.SumsAsset, newSecond} {
		rel.Assets = append(rel.Assets, update.Asset{Name: name, URL: "https://github.com" + releaseAddress + name})
	}
	return rel
}

func beCommander(t *testing.T, tag, built string) {
	t.Helper()
	v, d := version, devices
	version, devices = tag, built
	t.Cleanup(func() { version, devices = v, d })
}

func updaterWithSecond(t *testing.T) (*updater, *fakeUI, *pretendGithub) {
	t.Helper()
	useSettings(t)
	beCommander(t, oldTag, "0.5.0:"+sumOf(oldProgram))
	u, f := newTestUpdater(t, oldTag, nil, nil)
	g, end := newPretendGithub(u.logf)
	t.Cleanup(end)
	u.download = g.client.Download
	newSecondFile(u.exe, g.client, u, u.logf)
	write(t, beside(u.exe, oldSecond), oldProgram)
	return u, f, g
}

func TestAnUpdateBringsTheSecondFile(t *testing.T) {
	u, f, g := updaterWithSecond(t)
	restart, err := u.install(context.Background(), g.release())
	if err != nil || restart == nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	if read(t, u.exe) != "new" || read(t, beside(u.exe, newSecond)) != newProgram || read(t, beside(u.exe, oldSecond)) != oldProgram {
		t.Error("the files aren't in place")
	}
	if want := []string{update.SumsAsset, update.ExeAsset, newSecond}; !slices.Equal(g.requests(), want) {
		t.Errorf("asked for %q, want %q", g.requests(), want)
	}
	if n := f.notified(); len(n) != 0 {
		t.Errorf("notified %v", n)
	}
	u.start = starts(func(string, []string) error { return os.ErrPermission })
	if err := restart(); err == nil {
		t.Error("a start that fails was not told")
	}
	if read(t, u.exe) != "old" || read(t, beside(u.exe, oldSecond)) != oldProgram {
		t.Error("the old Commander lost a file when the update was undone")
	}
}

func TestNoFaultOfTheSecondFileStopsAnUpdate(t *testing.T) {
	onlyCommander := sumOf("new") + "  " + update.ExeAsset + "\n"
	for name, c := range map[string]struct {
		put    func(t *testing.T, u *updater, g *pretendGithub)
		second string
	}{
		"no line": {put: func(_ *testing.T, _ *updater, g *pretendGithub) { g.files[update.SumsAsset] = onlyCommander }},
		"two lines": {put: func(_ *testing.T, _ *updater, g *pretendGithub) {
			g.files[update.SumsAsset] += sumOf("x") + "  " + oldSecond + "\n"
		}},
		"a bad version": {put: func(_ *testing.T, _ *updater, g *pretendGithub) {
			g.files[update.SumsAsset] = onlyCommander + sumOf("x") + "  commander-devices-9.exe\n"
		}},
		"its own name": {put: func(_ *testing.T, _ *updater, g *pretendGithub) {
			g.files[update.SumsAsset] = onlyCommander + sumOf("x") + "  " + oldSecond + "\n"
		}},
		"not on GitHub":   {put: func(_ *testing.T, _ *updater, g *pretendGithub) { delete(g.files, newSecond) }},
		"another content": {put: func(_ *testing.T, _ *updater, g *pretendGithub) { g.files[newSecond] = "evil" }},
		"too large": {put: func(_ *testing.T, _ *updater, g *pretendGithub) {
			g.files[newSecond] = strings.Repeat("x", update.MaxSecondSize+1)
		}},
		"a connection that breaks": {put: func(_ *testing.T, _ *updater, g *pretendGithub) {
			g.before = func(w http.ResponseWriter, _ *http.Request, name string) {
				if name == newSecond {
					fmt.Fprint(w, "MZ")
					w.(http.Flusher).Flush()
					panic(http.ErrAbortHandler)
				}
			}
		}},
		"settings that can't be read": {put: func(t *testing.T, _ *updater, _ *pretendGithub) {
			dir := filepath.Join(os.Getenv("APPDATA"), "Commander")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(dir, "settings.toml"), "= =")
		}},
		"the file there already": {put: func(t *testing.T, u *updater, _ *pretendGithub) { write(t, beside(u.exe, newSecond), newProgram) }, second: newProgram},
	} {
		t.Run(name, func(t *testing.T) {
			u, f, g := updaterWithSecond(t)
			c.put(t, u, g)
			restart, err := u.install(context.Background(), g.release())
			if err != nil || restart == nil {
				t.Fatalf("install = %v, %v", restart != nil, err)
			}
			if n := f.notified(); len(n) != 0 {
				t.Errorf("notified %v", n)
			}
			if read(t, u.exe) != "new" || read(t, beside(u.exe, oldSecond)) != oldProgram {
				t.Error("the swap or the own file is wrong")
			}
			got, _ := os.ReadFile(beside(u.exe, newSecond))
			if string(got) != c.second || exists(beside(u.exe, newSecond)+".new") {
				t.Errorf("the new second file holds %q, and .new exists: %v", got, exists(beside(u.exe, newSecond)+".new"))
			}
			if !strings.Contains(strings.Join(f.logs, "\n"), "commander-devices") && !strings.Contains(strings.Join(f.logs, "\n"), "second file") {
				t.Errorf("nothing about it in the log: %q", f.logs)
			}
		})
	}
}

func TestQuittingDuringTheSecondFileCancelsTheUpdate(t *testing.T) {
	u, _, g := updaterWithSecond(t)
	ctx, cancel := context.WithCancel(context.Background())
	g.before = func(w http.ResponseWriter, r *http.Request, name string) {
		if name == newSecond {
			fmt.Fprint(w, "MZ")
			w.(http.Flusher).Flush()
			cancel()
			<-r.Context().Done()
		}
	}
	if restart, err := u.install(ctx, g.release()); err == nil || restart != nil {
		t.Fatalf("install = %v, %v", restart != nil, err)
	}
	entries, _ := os.ReadDir(filepath.Dir(u.exe))
	if len(entries) != 2 || read(t, u.exe) != "old" || read(t, beside(u.exe, oldSecond)) != oldProgram {
		t.Errorf("the folder holds %v", entries)
	}
}

func TestADownloadThatFailsAsksForNoSecondFile(t *testing.T) {
	u, _, g := updaterWithSecond(t)
	g.files[update.ExeAsset] = "evil"
	if _, err := u.install(context.Background(), g.release()); err == nil {
		t.Fatal("installed")
	}
	if slices.Contains(g.requests(), newSecond) {
		t.Errorf("asked for %q", g.requests())
	}
}

func TestFetchAndUpdateShareOneLock(t *testing.T) {
	u, _, g := updaterWithSecond(t)
	second := newSecondFile(u.exe, g.client, u, u.logf)
	if err := os.Remove(beside(u.exe, oldSecond)); err != nil {
		t.Fatal(err)
	}
	if !u.begin() {
		t.Fatal("busy")
	}
	if got := second.Fetch(t.Context()); got != secondfile.Busy {
		t.Errorf("Fetch during an update = %q", got)
	}
	u.end()
	g.before = func(http.ResponseWriter, *http.Request, string) {
		if err := u.windowCheck(context.Background()); err != errUpdateBusy {
			t.Errorf("a check during Fetch = %v", err)
		}
	}
	if got := second.Fetch(t.Context()); got != secondfile.Failed {
		t.Errorf("Fetch = %q", got)
	}
	if !u.begin() {
		t.Error("the updater stays busy after Fetch")
	}
}

func TestAnotherSessionKeepsTheSecondFileAsItIs(t *testing.T) {
	u, _, g := updaterWithSecond(t)
	second := newSecondFile(u.exe, g.client, u, u.logf)
	unlock, err := ownfiles.Lock(filepath.Dir(u.exe), 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := second.Fetch(t.Context()); got != secondfile.Fetched {
		t.Errorf("Fetch with the file there = %q", got)
	}
	if err := os.Remove(beside(u.exe, oldSecond)); err != nil {
		t.Fatal(err)
	}
	if got := second.Fetch(t.Context()); got != secondfile.Busy || len(g.requests()) != 0 {
		t.Errorf("Fetch = %q, and asked for %q", got, g.requests())
	}
	if _, err := u.install(t.Context(), g.release()); !errors.Is(err, ownfiles.ErrLocked) || err.Error() != busyText {
		t.Errorf("install = %v", err)
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	if _, err := u.install(t.Context(), g.release()); err != nil {
		t.Errorf("install after it = %v", err)
	}
}

func TestTheUpdateNotesTheSecondFile(t *testing.T) {
	u, _, g := updaterWithSecond(t)
	if _, err := u.install(context.Background(), g.release()); err != nil {
		t.Fatal(err)
	}
	if got, err := appdata.LoadDevicesFiles(); err != nil || !slices.Equal(got, []appdata.DevicesFile{{Path: beside(u.exe, newSecond), Sum: sumOf(newProgram)}}) {
		t.Errorf("noted %q, %v", got, err)
	}
}
