// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// memStore is a ConsentStore in memory. Its errors, when set, are what
// Load, Save and TakeOver fail with.
type memStore struct {
	mu        sync.Mutex
	recs      map[string]string
	takenOver bool
	takeOvers int // take-overs that recorded something

	loadErr, saveErr, takeOverErr error
}

func (s *memStore) Load() (map[string]string, int, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != nil {
		return nil, 0, false, s.loadErr
	}
	out := maps.Clone(s.recs)
	if out == nil {
		out = map[string]string{}
	}
	return out, 0, s.takenOver, nil
}

func (s *memStore) Save(id, fp string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveErr != nil {
		return s.saveErr
	}
	if s.recs == nil {
		s.recs = map[string]string{}
	}
	s.recs[id] = fp
	return nil
}

func (s *memStore) TakeOver(allowed map[string]string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.takeOverErr != nil {
		return false, s.takeOverErr
	}
	if s.takenOver {
		return false, nil
	}
	s.takenOver = true
	s.takeOvers++
	if s.recs == nil {
		s.recs = map[string]string{}
	}
	maps.Copy(s.recs, allowed)
	return true, nil
}

func (s *memStore) get(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recs[id]
}

func (s *memStore) state() (takenOver bool, takeOvers int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.takenOver, s.takeOvers
}

func pluginDir(dir string) string { return filepath.Join(dir, Folder, "fake") }

func fingerprintOf(t *testing.T, dir string) string {
	t.Helper()
	fp, err := Fingerprint(pluginDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	return fp
}

// notRunning fails the test when the Manager started a runner for fake.
func notRunning(t *testing.T, m *Manager) {
	t.Helper()
	m.mu.Lock()
	run := m.plugins["fake"].run
	m.mu.Unlock()
	if run != nil {
		t.Fatal("fake was started")
	}
}

func settingsText(t *testing.T, dir string) string {
	t.Helper()
	return read(t, filepath.Join(dir, Folder, SettingsFile))
}

// A plugin switched on with the yes of an older Commander is allowed with
// the files it has at the first start, keeps running, and its yes leaves
// the settings file; a later start takes nothing over again.
func TestTakeOverOnce(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	want := fingerprintOf(t, dir)
	store := &memStore{}
	m, lg := start(t, dir, Options{Consent: store})
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	if over, n := store.state(); !over || n != 1 || store.get("fake") != want {
		t.Fatalf("store: taken over %v, %d times, record %q, want %q", over, n, store.get("fake"), want)
	}
	if in := info(m, "fake"); !in.On || !in.Asked {
		t.Errorf("info %+v", in)
	}
	if s := settingsText(t, dir); strings.Contains(s, "asked") || !strings.Contains(s, "on = true") {
		t.Errorf("settings file after the take-over:\n%s", s)
	}
	m.Close()
	m2, lg2 := start(t, dir, Options{Consent: store})
	waitFor(t, "the second start", lg2, func() bool { return info(m2, "fake").Status == StatusRunning })
	if _, n := store.state(); n != 1 {
		t.Errorf("taken over %d times", n)
	}
}

// After the take-over, a yes that only the settings file holds, as in a
// configuration folder copied from someone else, counts for nothing: the
// plugin does not start, asks again, and the yes leaves the file.
func TestCopiedYesCountsForNothing(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	store := &memStore{takenOver: true}
	m, lg := start(t, dir, Options{Consent: store})
	notRunning(t, m)
	if in := info(m, "fake"); in.On || in.Asked || in.Status != StatusOff {
		t.Fatalf("info %+v", in)
	}
	if err := m.SetOn("fake", true, false); !errors.Is(err, ErrNotAsked) {
		t.Fatalf("switching on without the question: %v", err)
	}
	if _, n := store.state(); n != 0 || store.get("fake") != "" {
		t.Errorf("store after a copied yes: %d take-overs, record %q", n, store.get("fake"))
	}
	if s := settingsText(t, dir); strings.Contains(s, "asked") {
		t.Errorf("the copied yes stays in the file:\n%s", s)
	}
	if lg.count("plugin fake: started") != 0 {
		t.Errorf("started:\n%s", lg)
	}
}

// A plugin whose files changed since it was allowed is not started and is
// off until it is switched on again, which asks and allows the new files.
func TestChangedFilesSwitchOff(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}
	if err := os.WriteFile(filepath.Join(pluginDir(dir), "extra.dll"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, lg := start(t, dir, Options{Consent: store})
	waitFor(t, "the refusal", lg, func() bool { return lg.count("files changed since it was allowed") == 1 })
	waitFor(t, "off", lg, func() bool { in := info(m, "fake"); return !in.On && !in.Asked && in.Status == StatusOff })
	if lg.count("plugin fake: started") != 0 {
		t.Fatalf("started:\n%s", lg)
	}
	if got := m.Fill(button("{value}")).Title; got != "Fake game is off." {
		t.Errorf("button: %q", got)
	}
	if err := m.SetOn("fake", true, false); !errors.Is(err, ErrNotAsked) {
		t.Fatalf("switching on without the question: %v", err)
	}
	if err := m.SetOn("fake", true, true); err != nil {
		t.Fatal(err)
	}
	if got, want := store.get("fake"), fingerprintOf(t, dir); got != want {
		t.Fatalf("record %q, want %q", got, want)
	}
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
}

// Files changed while a plugin waits to be started again stop it for good.
func TestChangedBetweenRestarts(t *testing.T) {
	dir := fakeDir(t, "crash", true)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}
	m, lg := start(t, dir, Options{Consent: store, RestartWait: time.Second})
	waitFor(t, "the first start", lg, func() bool { return lg.count("plugin fake: started") == 1 })
	if err := os.WriteFile(filepath.Join(pluginDir(dir), "extra.dll"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the refusal", lg, func() bool { return lg.count("files changed since it was allowed") == 1 })
	waitFor(t, "off", lg, func() bool { in := info(m, "fake"); return !in.On && in.Status == StatusOff })
	time.Sleep(1500 * time.Millisecond)
	if n := lg.count("plugin fake: started"); n != 1 {
		t.Fatalf("started %d times:\n%s", n, lg)
	}
}

// Switching on after the question records the fingerprint of the files,
// and a new start with the same files runs the plugin without asking.
func TestSwitchOnStoresRecord(t *testing.T) {
	dir := fakeDir(t, "normal", false)
	store := &memStore{takenOver: true}
	m, lg := start(t, dir, Options{Consent: store})
	if err := m.SetOn("fake", true, true); err != nil {
		t.Fatal(err)
	}
	if got, want := store.get("fake"), fingerprintOf(t, dir); got != want {
		t.Fatalf("record %q, want %q", got, want)
	}
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	m.Close()
	m2, lg2 := start(t, dir, Options{Consent: store})
	waitFor(t, "the start after a restart", lg2, func() bool { return info(m2, "fake").Status == StatusRunning })
}

// What a plugin writes in its data folder does not make it ask again.
func TestDataFolderDoesNotCount(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}
	for _, rel := range []string{"data/state.json", "Data/cache/x.bin"} {
		p := filepath.Join(pluginDir(dir), filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, lg := start(t, dir, Options{Consent: store})
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
}

// Without a store that works, no plugin runs and no yes is lost: a store
// that cannot be read takes nothing over and leaves the old yes in the
// file; a take-over that cannot be saved is tried again at the next start;
// a consent that cannot be saved does not switch the plugin on.
func TestFailingStore(t *testing.T) {
	t.Run("load", func(t *testing.T) {
		dir := fakeDir(t, "normal", true)
		store := &memStore{loadErr: errors.New("unreadable")}
		m, lg := start(t, dir, Options{Consent: store})
		notRunning(t, m)
		if in := info(m, "fake"); in.On || in.Asked {
			t.Errorf("info %+v", in)
		}
		if lg.count("the consents cannot be read, so no plugin runs: unreadable") != 1 {
			t.Errorf("log:\n%s", lg)
		}
		if over, _ := store.state(); over || !strings.Contains(settingsText(t, dir), "asked = true") {
			t.Errorf("taken over %v; settings:\n%s", over, settingsText(t, dir))
		}
	})
	t.Run("take-over", func(t *testing.T) {
		dir := fakeDir(t, "normal", true)
		store := &memStore{takeOverErr: errors.New("disk full")}
		m, lg := start(t, dir, Options{Consent: store})
		notRunning(t, m)
		if lg.count("were not taken over, so they do not run now") != 1 {
			t.Errorf("log:\n%s", lg)
		}
		if !strings.Contains(settingsText(t, dir), "asked = true") {
			t.Fatalf("the old yes left the file:\n%s", settingsText(t, dir))
		}
		m.Close()
		store.mu.Lock()
		store.takeOverErr = nil
		store.mu.Unlock()
		m2, lg2 := start(t, dir, Options{Consent: store})
		waitFor(t, "the start", lg2, func() bool { return info(m2, "fake").Status == StatusRunning })
	})
	t.Run("save", func(t *testing.T) {
		dir := fakeDir(t, "normal", false)
		store := &memStore{takenOver: true, saveErr: errors.New("disk full")}
		m, lg := start(t, dir, Options{Consent: store})
		if err := m.SetOn("fake", true, true); err == nil {
			t.Fatal("switched on without a saved consent")
		}
		notRunning(t, m)
		if in := info(m, "fake"); in.On || in.Asked {
			t.Errorf("info %+v", in)
		}
		if lg.count("the consent cannot be saved: disk full") != 1 {
			t.Errorf("log:\n%s", lg)
		}
	})
	t.Run("none", func(t *testing.T) {
		dir := fakeDir(t, "normal", true)
		lg := &logs{}
		m := New(Options{Dir: dir, Logf: lg.logf})
		m.Start()
		t.Cleanup(m.Close)
		notRunning(t, m)
		if err := m.SetOn("fake", true, true); !errors.Is(err, errNoConsent) {
			t.Errorf("switching on without a store: %v", err)
		}
		notRunning(t, m)
	})
}

// A plugin whose files cannot be fingerprinted is not started, and says it
// could not start.
func TestFingerprintFails(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}
	old := limitFiles
	limitFiles = 1
	t.Cleanup(func() { limitFiles = old })
	m, lg := start(t, dir, Options{Consent: store})
	waitFor(t, "the failure", lg, func() bool { return info(m, "fake").Status == StatusFailed })
	if lg.count("cannot be fingerprinted") != 1 || lg.count("plugin fake: started") != 0 {
		t.Errorf("log:\n%s", lg)
	}
}

// On Windows the files held for the fingerprint cannot be renamed, and the
// program among them can still be started.
func TestHeldFiles(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows keeps held files from changing")
	}
	dir := fakeDir(t, "nohello", false)
	held, err := holdFiles(pluginDir(dir))
	defer release(held)
	if err != nil {
		t.Fatal(err)
	}
	prog := filepath.Join(pluginDir(dir), "fake.exe")
	if err := os.Rename(prog, prog+".old"); err == nil {
		t.Fatal("a held program was renamed")
	}
	if err := os.WriteFile(filepath.Join(pluginDir(dir), ManifestFile), []byte("x"), 0o644); err == nil {
		t.Fatal("a held plugin.toml was written")
	}
	// The fake plugin in "nohello" ends with 1 at once.
	cmd := exec.Command(prog, "nohello")
	err = cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("a held program did not run: %v", err)
	}
}
