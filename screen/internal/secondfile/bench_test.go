// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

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
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

const (
	ownTag  = "v0.5.0"
	nextTag = "v0.6.0"
	ownName = "commander-devices-0.5.0.exe"
	newName = "commander-devices-0.6.0.exe"
	oldName = "commander-devices-0.4.0.exe"
	ownData = "MZ the program of 0.5.0"
	newData = "MZ the program of 0.6.0"

	downloads = "/Bananenbaas/commander/releases/download/"
	ownPath   = downloads + ownTag + "/" + ownName
	newPath   = downloads + nextTag + "/" + newName
)

func TestMain(m *testing.M) {
	if os.Getenv(stopAtEnv) != "" {
		os.Exit(stopped())
	}
	home, err := os.MkdirTemp("", "secondfile-*")
	if err != nil {
		log.Fatal(err)
	}
	os.Setenv("APPDATA", home)
	os.Setenv("LOCALAPPDATA", home)
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

type answer = func(w http.ResponseWriter, r *http.Request)

type github struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
	files map[string]answer
}

func newGithub() *github {
	g := &github{files: map[string]answer{}}
	g.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.asked = append(g.asked, r.Host+r.URL.Path)
		answer := g.files[r.URL.Path]
		g.mu.Unlock()
		if answer == nil {
			http.NotFound(w, r)
			return
		}
		answer(w, r)
	}))
	g.Config.ErrorLog = log.New(io.Discard, "", 0)
	g.StartTLS()
	return g
}

func (g *github) put(path, content string) {
	g.files[path] = func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, content) }
}

func (g *github) requests() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.asked)
}

func (g *github) client() *http.Client {
	pool := x509.NewCertPool()
	pool.AddCert(g.Certificate())
	return &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig:   &tls.Config{RootCAs: pool, ServerName: "example.com"},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, g.Listener.Addr().String())
		},
	}}
}

type lines struct {
	mu  sync.Mutex
	all []string
}

func (l *lines) add(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.all = append(l.all, fmt.Sprintf(format, args...))
}

func (l *lines) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.all, "\n")
}

type bench struct {
	*File
	dir    string
	github *github
	client *update.Client
	log    *lines
	locked sync.Mutex

	refused error
}

var numbered = regexp.MustCompile(`(\.(?:new|old))-\d+$`)

func refuses(h *ownfiles.Held, to string) error {
	return &os.LinkError{Op: "rename", Old: h.Path(), New: to, Err: os.ErrPermission}
}

func (b *bench) afterPromotion(do func()) {
	b.promote = func(h *ownfiles.Held, to string) error {
		err := h.MoveToFree(to)
		h.Close()
		do()
		return err
	}
}

func built(version, content string) string {
	sum := sha256.Sum256([]byte(content))
	return version + ":" + hex.EncodeToString(sum[:])
}

func (b *bench) start(version, text string) *File {
	b.client = &update.Client{HTTP: b.github.client(), UserAgent: "Commander/" + version, Logf: b.log.add}
	f := New(Options{
		Exe: filepath.Join(b.dir, "commander.exe"), Version: version, Built: text,
		Client: b.client, Logf: b.log.add,
		Lock: func() (func(), error) {
			if b.refused != nil {
				return nil, b.refused
			}
			if !b.locked.TryLock() {
				return nil, ErrBusy
			}
			return b.locked.Unlock, nil
		},
	})
	f.pause, f.patience = time.Millisecond, 100*time.Millisecond
	return f
}

func (b *bench) startOwn() *File  { return b.start(ownTag, built("0.5.0", ownData)) }
func (b *bench) startNext() *File { return b.start(nextTag, built("0.6.0", newData)) }

func newBench(t *testing.T) *bench {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	b := &bench{dir: t.TempDir(), github: newGithub(), log: &lines{}}
	t.Cleanup(b.github.Close)
	b.github.put(ownPath, ownData)
	b.github.put(newPath, newData)
	b.File = b.startOwn()
	return b
}

func (b *bench) at(name string) string { return filepath.Join(b.dir, name) }

func (b *bench) write(t *testing.T, name, content string) string {
	t.Helper()
	if err := os.WriteFile(b.at(name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return b.at(name)
}

func (b *bench) holds(t *testing.T, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	entries, err := os.ReadDir(b.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(b.at(e.Name()))
		if err != nil {
			data = []byte("unreadable")
		}
		got[numbered.ReplaceAllString(e.Name(), "$1-n")] = string(data)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the folder holds %q, want %q", got, want)
	}
}

func note(t *testing.T, paths ...string) {
	t.Helper()
	var notes []appdata.DevicesFile
	for _, path := range paths {
		n := appdata.DevicesFile{Path: path}
		if !isDownload(filepath.Base(path)) {
			n.Sum, _ = ownfiles.SumOf(path)
		}
		notes = append(notes, n)
	}
	if err := appdata.ChangeDevicesFiles(func([]appdata.DevicesFile) []appdata.DevicesFile { return notes }); err != nil {
		t.Fatal(err)
	}
}

func notedPaths() (paths []string, err error) {
	notes, err := appdata.LoadDevicesFiles()
	for _, n := range notes {
		paths = append(paths, n.Path)
	}
	return paths, err
}

func noted(t *testing.T, want ...string) {
	t.Helper()
	if got, err := notedPaths(); err != nil || !slices.Equal(got, want) {
		t.Errorf("noted %q, %v, want %q", got, err, want)
	}
}

func breakSettings(t *testing.T) {
	t.Helper()
	dir := filepath.Join(os.Getenv("APPDATA"), "Commander")
	if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, "settings.toml"), []byte("= ="), 0o644)); err != nil {
		t.Fatal(err)
	}
}
