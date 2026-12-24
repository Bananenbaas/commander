// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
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
	// fresh: the store shows no earlier version, so a take-over only
	// marks itself done.
	fresh   bool
	ignored []string

	loadErr, saveErr, takeOverErr error
}

func (s *memStore) Load() (map[string]string, []string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != nil {
		return nil, nil, false, s.loadErr
	}
	out := maps.Clone(s.recs)
	if out == nil {
		out = map[string]string{}
	}
	return out, s.ignored, s.takenOver, nil
}

func (s *memStore) Save(id, fp string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveErr != nil {
		return s.saveErr
	}
	if fp == "" {
		delete(s.recs, id)
		return nil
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
	if s.fresh {
		return false, nil
	}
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
	if err := setOn(m, true, false); !errors.Is(err, errAsked) {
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
// off, saying why, until it is switched on again, which asks and allows the
// new files.
func TestChangedFilesSwitchOff(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}
	if err := os.WriteFile(filepath.Join(pluginDir(dir), "extra.dll"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, lg := start(t, dir, Options{Consent: store})
	waitFor(t, "the refusal", lg, func() bool { return lg.count("files changed since it was allowed") == 1 })
	waitFor(t, "off", lg, func() bool { in := info(m, "fake"); return !in.On && !in.Asked && in.Status == StatusChanged })
	// A look for plugins again, as a redraw of the window does, keeps it.
	m.Refresh()
	if in := info(m, "fake"); in.Status != StatusChanged {
		t.Errorf("status after a refresh %q", in.Status)
	}
	if lg.count("plugin fake: started") != 0 {
		t.Fatalf("started:\n%s", lg)
	}
	if got := m.Fill(button("{value}")).Title; got != "Fake game is off." {
		t.Errorf("button: %q", got)
	}
	if err := setOn(m, true, false); !errors.Is(err, errAsked) {
		t.Fatalf("switching on without the question: %v", err)
	}
	if err := setOn(m, true, true); err != nil {
		t.Fatal(err)
	}
	// Right after the switch-on, before or after the runner reports, the
	// switch is On and the reason for the old Off is gone.
	if in := info(m, "fake"); !in.On || (in.Status != StatusOff && in.Status != StatusRunning) {
		t.Errorf("right after switching on: %+v", in)
	}
	if got, want := store.get("fake"), fingerprintOf(t, dir); got != want {
		t.Fatalf("record %q, want %q", got, want)
	}
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
}

// Switched on again, a plugin whose files changed reads Off, as at a first
// switch-on, until its runner reports: no change the window is told of,
// from the switch-on on, shows the reason it was off.
func TestChangedFilesClearedAtSwitchOn(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}
	if err := os.WriteFile(filepath.Join(pluginDir(dir), "extra.dll"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	var (
		mu    sync.Mutex
		armed bool
		seen  []string
		m     *Manager
	)
	m, lg := start(t, dir, Options{Consent: store, OnChange: func() {
		mu.Lock()
		defer mu.Unlock()
		if armed {
			seen = append(seen, info(m, "fake").Status)
		}
	}})
	waitFor(t, "the refusal", lg, func() bool { return info(m, "fake").Status == StatusChanged })
	mu.Lock()
	armed = true
	mu.Unlock()
	if err := setOn(m, true, true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 || (seen[0] != StatusOff && seen[0] != StatusRunning) || slices.Contains(seen, StatusChanged) {
		t.Errorf("statuses from the switch-on on: %q", seen)
	}
}

func addFile(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(pluginDir(dir), name), []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ask(t *testing.T, m *Manager, yes string) *Question {
	t.Helper()
	q, err := m.SetOn("fake", true, yes)
	if err != nil {
		t.Fatal(err)
	}
	if q == nil {
		t.Fatal("the question did not come")
	}
	return q
}

func TestUpdatedWhileOffAsksAtOnce(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	old := fingerprintOf(t, dir)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": old}}
	m, lg := start(t, dir, Options{Consent: store})
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	if err := setOn(m, false, false); err != nil {
		t.Fatal(err)
	}
	addFile(t, dir, "extra.dll")
	settings := settingsText(t, dir)
	q := ask(t, m, "")
	if want := (Question{Files: fingerprintOf(t, dir), Changed: true}); *q != want {
		t.Errorf("question %+v, want %+v", *q, want)
	}
	notRunning(t, m)
	if in := info(m, "fake"); in.On || in.Status != StatusOff {
		t.Errorf("while the question is open: %+v", in)
	}
	if settingsText(t, dir) != settings || store.get("fake") != old {
		t.Error("the question saved something")
	}
	if n := lg.count("plugin fake: started"); n != 1 {
		t.Fatalf("started %d times before the yes:\n%s", n, lg)
	}
	if again, err := m.SetOn("fake", true, q.Files); again != nil || err != nil {
		t.Fatalf("after the yes: %+v, %v", again, err)
	}
	waitFor(t, "the start after the yes", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	if got := store.get("fake"); got != q.Files {
		t.Errorf("record %q, want %q", got, q.Files)
	}
}

func TestFirstQuestionSaysNothingChanged(t *testing.T) {
	m, _ := start(t, fakeDir(t, "normal", false), Options{Consent: &memStore{takenOver: true}})
	if q := ask(t, m, ""); q.Changed {
		t.Errorf("question %+v", *q)
	}
}

func TestQuestionAfterChangedStatusSaysChanged(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}
	addFile(t, dir, "extra.dll")
	m, lg := start(t, dir, Options{Consent: store})
	waitFor(t, "the refusal", lg, func() bool { return info(m, "fake").Status == StatusChanged })
	if q := ask(t, m, ""); !q.Changed {
		t.Errorf("question %+v", *q)
	}
}

func TestSwitchOnFailsWhenNotFingerprinted(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	old := fingerprintOf(t, dir)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": old}}
	m, lg := start(t, dir, Options{Consent: store})
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	if err := setOn(m, false, false); err != nil {
		t.Fatal(err)
	}
	addFile(t, dir, "extra.dll")
	settings := settingsText(t, dir)
	limit := limitFiles
	limitFiles = 1
	t.Cleanup(func() { limitFiles = limit })
	if q, err := m.SetOn("fake", true, ""); q != nil || !errors.Is(err, ErrPluginTooBig) {
		t.Errorf("question %+v, error %v", q, err)
	}
	if in := info(m, "fake"); in.On || in.Status != StatusOff {
		t.Errorf("after the error %+v", in)
	}
	if settingsText(t, dir) != settings || store.get("fake") != old {
		t.Error("the failed switch-on saved something")
	}
	if n := lg.count("plugin fake: switched on"); n != 0 {
		t.Errorf("switched on %d times:\n%s", n, lg)
	}
	notRunning(t, m)
	limitFiles = limit
	if q := ask(t, m, ""); !q.Changed {
		t.Errorf("question %+v", *q)
	}
}

func TestQuestionStillSaysChanged(t *testing.T) {
	for name, between := range map[string]func(t *testing.T, m *Manager, dir string){
		"switched off": func(t *testing.T, m *Manager, dir string) {
			if err := setOn(m, false, false); err != nil {
				t.Fatal(err)
			}
		},
		"folder away and back": func(t *testing.T, m *Manager, dir string) {
			away := filepath.Join(dir, "away")
			if err := os.Rename(pluginDir(dir), away); err != nil {
				t.Fatal(err)
			}
			m.Refresh()
			if err := os.Rename(away, pluginDir(dir)); err != nil {
				t.Fatal(err)
			}
			m.Refresh()
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := fakeDir(t, "normal", true)
			store := &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}
			addFile(t, dir, "extra.dll")
			m, lg := start(t, dir, Options{Consent: store})
			waitFor(t, "the refusal", lg, func() bool {
				in := info(m, "fake")
				return in.Status == StatusChanged && !in.On
			})
			m.mu.Lock()
			r := m.plugins["fake"].run
			m.mu.Unlock()
			<-r.done
			between(t, m, dir)
			if q := ask(t, m, ""); !q.Changed {
				t.Errorf("question %+v", *q)
			}
		})
	}
}

func TestQuestionNamesTheNewFiles(t *testing.T) {
	dir := fakeDir(t, "normal", false)
	m, _ := start(t, dir, Options{Consent: &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}})
	file := filepath.Join(pluginDir(dir), ManifestFile)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	was := info(m, "fake").Name
	next := strings.Replace(string(data), was, "Other game", 1)
	if next == string(data) {
		t.Fatalf("no name %q in\n%s", was, data)
	}
	if err := os.WriteFile(file, []byte(next), 0o644); err != nil {
		t.Fatal(err)
	}
	ask(t, m, "")
	if got := info(m, "fake").Name; got != "Other game" {
		t.Errorf("the plugin asked about is named %q", got)
	}
}

func TestAskedEndsWhenTheFilesAreFoundChanged(t *testing.T) {
	dir := fakeDir(t, "normal", false)
	allowed := fingerprintOf(t, dir)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": allowed}}
	m, lg := start(t, dir, Options{Consent: store})
	if in := info(m, "fake"); !in.Asked || in.On {
		t.Fatalf("before: %+v", in)
	}
	addFile(t, dir, "update.dll")
	for i := 0; i < 2; i++ {
		if q := ask(t, m, ""); !q.Changed {
			t.Errorf("question %+v", *q)
		}
		if in := info(m, "fake"); in.Asked || in.On || in.Status != StatusOff {
			t.Errorf("after the question: %+v", in)
		}
	}
	if got := store.get("fake"); got != allowed {
		t.Errorf("record %q, want %q", got, allowed)
	}
	if again, err := m.SetOn("fake", true, fingerprintOf(t, dir)); again != nil || err != nil {
		t.Fatalf("after the yes: %+v, %v", again, err)
	}
	if in := info(m, "fake"); !in.Asked || !in.On {
		t.Errorf("after the yes: %+v", in)
	}
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
}

func TestYesCoversOnlyTheFilesAskedAbout(t *testing.T) {
	for _, allowedBefore := range []bool{false, true} {
		dir := fakeDir(t, "normal", false)
		store := &memStore{takenOver: true}
		old := ""
		if allowedBefore {
			old = fingerprintOf(t, dir)
			store.recs = map[string]string{"fake": old}
			addFile(t, dir, "update.dll")
		}
		m, lg := start(t, dir, Options{Consent: store})
		q := ask(t, m, "")
		addFile(t, dir, "after.dll")
		q2 := ask(t, m, q.Files)
		if want := (Question{Files: fingerprintOf(t, dir), Changed: allowedBefore}); *q2 != want {
			t.Errorf("second question %+v, want %+v", *q2, want)
		}
		notRunning(t, m)
		if got := store.get("fake"); got != old {
			t.Errorf("record %q, want %q", got, old)
		}
		if lg.count("its files changed after the question was asked") != 1 || lg.count("plugin fake: started") != 0 {
			t.Errorf("log:\n%s", lg)
		}
		if again, err := m.SetOn("fake", true, q2.Files); again != nil || err != nil {
			t.Fatalf("after the second yes: %+v, %v", again, err)
		}
		waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	}
}

type hookStore struct {
	*memStore
	onSave func()
}

func (s *hookStore) Save(id, fp string) error {
	s.onSave()
	return s.memStore.Save(id, fp)
}

func TestChangedBetweenYesAndStart(t *testing.T) {
	dir := fakeDir(t, "normal", false)
	store := &hookStore{memStore: &memStore{takenOver: true}, onSave: func() { addFile(t, dir, "after.dll") }}
	m, lg := start(t, dir, Options{Consent: store})
	if err := setOn(m, true, true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the refusal", lg, func() bool { return info(m, "fake").Status == StatusChanged })
	if lg.count("plugin fake: started") != 0 {
		t.Errorf("started:\n%s", lg)
	}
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
	waitFor(t, "off", lg, func() bool { in := info(m, "fake"); return !in.On && in.Status == StatusChanged })
	time.Sleep(1500 * time.Millisecond)
	if n := lg.count("plugin fake: started"); n != 1 {
		t.Fatalf("started %d times:\n%s", n, lg)
	}
}

// After Commander starts again, a plugin whose files changed still says
// why it is off: its consent stays stored, and the check before the start
// refuses it again. Switching it off makes it plain Off.
func TestChangedFilesAfterRestart(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}
	if err := os.WriteFile(filepath.Join(pluginDir(dir), "extra.dll"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, lg := start(t, dir, Options{Consent: store})
	waitFor(t, "the refusal", lg, func() bool { return info(m, "fake").Status == StatusChanged })
	m.Close()
	m2, lg2 := start(t, dir, Options{Consent: store})
	waitFor(t, "the refusal after a restart", lg2, func() bool { return info(m2, "fake").Status == StatusChanged })
	if lg2.count("plugin fake: started") != 0 {
		t.Fatalf("started:\n%s", lg2)
	}
	if err := setOn(m2, false, false); err != nil {
		t.Fatal(err)
	}
	if in := info(m2, "fake"); in.On || in.Status != StatusOff {
		t.Errorf("after switching off: %+v", in)
	}
}

// The other ways a plugin is off say only Off: never switched on, switched
// off by the user, and a consent of another Windows user or another PC.
func TestOtherOffCausesSayOff(t *testing.T) {
	t.Run("never switched on", func(t *testing.T) {
		dir := fakeDir(t, "normal", false)
		m, _ := start(t, dir, Options{Consent: &memStore{takenOver: true}})
		if in := info(m, "fake"); in.Status != StatusOff {
			t.Errorf("status %q", in.Status)
		}
	})
	t.Run("switched off", func(t *testing.T) {
		dir := fakeDir(t, "normal", true)
		store := &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}
		m, lg := start(t, dir, Options{Consent: store})
		waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
		if err := setOn(m, false, false); err != nil {
			t.Fatal(err)
		}
		if in := info(m, "fake"); in.Status != StatusOff {
			t.Errorf("status %q", in.Status)
		}
	})
	t.Run("another user or PC", func(t *testing.T) {
		dir := fakeDir(t, "normal", true)
		m, lg := start(t, dir, Options{Consent: &memStore{takenOver: true, ignored: []string{"fake"}}})
		if lg.count("were given by another Windows user") != 1 {
			t.Errorf("log:\n%s", lg)
		}
		notRunning(t, m)
		if in := info(m, "fake"); in.On || in.Status != StatusOff {
			t.Errorf("info %+v", in)
		}
	})
}

// Switching on after the question records the fingerprint of the files,
// and a new start with the same files runs the plugin without asking.
func TestSwitchOnStoresRecord(t *testing.T) {
	dir := fakeDir(t, "normal", false)
	store := &memStore{takenOver: true}
	m, lg := start(t, dir, Options{Consent: store})
	if err := setOn(m, true, true); err != nil {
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
		if lg.count("the consents cannot be read, so no plugin runs (switched on: fake): unreadable") != 1 {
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
		if err := setOn(m, true, true); err == nil {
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
		if err := setOn(m, true, true); !errors.Is(err, errNoConsent) {
			t.Errorf("switching on without a store: %v", err)
		}
		notRunning(t, m)
	})
}

// A plugin whose files cannot be fingerprinted is not started; the restart
// rule tries again as for a plugin that ended, then it could not start.
// Once the files can be fingerprinted, switching it off and on starts it.
func TestFingerprintFails(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	store := &memStore{takenOver: true, recs: map[string]string{"fake": fingerprintOf(t, dir)}}
	old := limitFiles
	limitFiles = 1
	t.Cleanup(func() { limitFiles = old })
	m, lg := start(t, dir, Options{Consent: store, RestartWait: 50 * time.Millisecond, Window: time.Minute, Restarts: 3})
	waitFor(t, "the failure", lg, func() bool { return lg.count("stopped after 3 restarts") == 1 })
	if in := info(m, "fake"); in.Status != StatusFailed {
		t.Errorf("status %q", in.Status)
	}
	if lg.count("cannot be fingerprinted") != 4 || lg.count("plugin fake: started") != 0 {
		t.Errorf("log:\n%s", lg)
	}
	if err := setOn(m, false, false); err != nil {
		t.Fatal(err)
	}
	limitFiles = old
	if err := setOn(m, true, false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
}

// On a new installation (the store shows no earlier version) the yes in a
// configuration folder is not taken over: the plugin asks.
func TestFreshInstallTakesNothingOver(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	store := &memStore{fresh: true}
	m, lg := start(t, dir, Options{Consent: store})
	notRunning(t, m)
	if in := info(m, "fake"); in.On || in.Asked {
		t.Errorf("info %+v", in)
	}
	if over, _ := store.state(); !over || store.get("fake") != "" {
		t.Errorf("store: taken over %v, record %q", over, store.get("fake"))
	}
	if lg.count("of fake is not taken over, as Commander's own settings show no earlier version") != 1 {
		t.Errorf("log:\n%s", lg)
	}
	if s := settingsText(t, dir); strings.Contains(s, "asked") {
		t.Errorf("the yes stays in the file:\n%s", s)
	}
}

// The ids of records the store left out are logged.
func TestIgnoredLogged(t *testing.T) {
	dir := fakeDir(t, "normal", false)
	_, lg := start(t, dir, Options{Consent: &memStore{takenOver: true, ignored: []string{"b", "a"}}})
	if lg.count("the consents of a, b were given by another Windows user") != 1 {
		t.Errorf("log:\n%s", lg)
	}
}

// A switch-on whose settings cannot be saved leaves no consent: the next
// switch-on asks again.
func TestFailedSwitchOnLeavesNoConsent(t *testing.T) {
	dir := fakeDir(t, "normal", false)
	// A folder where the settings file belongs: it cannot be replaced.
	if err := os.MkdirAll(filepath.Join(dir, Folder, SettingsFile, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	store := &memStore{takenOver: true}
	m, _ := start(t, dir, Options{Consent: store})
	if err := setOn(m, true, true); err == nil {
		t.Fatal("switched on without saving the settings")
	}
	if got := store.get("fake"); got != "" {
		t.Fatalf("the consent stays: %q", got)
	}
	if in := info(m, "fake"); in.On || in.Asked {
		t.Errorf("info %+v", in)
	}
	if err := setOn(m, true, false); !errors.Is(err, errAsked) {
		t.Errorf("switching on again without the question: %v", err)
	}
	notRunning(t, m)
}

// A program in the plugin's data folder, which the fingerprint leaves out,
// is refused, in any spelling of the folder's name; arguments may point
// there.
func TestProgramInDataRefused(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, Folder)
	write := func(rel, text string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	programs := []string{"data/p.exe", "Data/p.exe", "sub/../DATA/p.exe", "./data/deeper/p.exe"}
	if runtime.GOOS == "windows" {
		programs = append(programs, "data./p.exe", `data\p.exe`)
	}
	for i, prog := range programs {
		id := "p" + string(rune('a'+i))
		write(id+"/data/p.exe", "x")
		write(id+"/data/deeper/p.exe", "x")
		write(id+"/sub/keep", "")
		write(id+"/"+prog, "x")
		write(id+"/plugin.toml", "program = "+tomlString(prog)+"\n")
		if man := readManifest(root, id); !strings.Contains(man.Err, "is in the data folder") {
			t.Errorf("program %q: %+v", prog, man)
		}
	}
	write("ok/data/state.json", "{}")
	write("ok/p.exe", "x")
	write("ok/plugin.toml", "program = \"p.exe\"\nargs = [\"data/state.json\"]\n")
	if man := readManifest(root, "ok"); man.Err != "" {
		t.Errorf("args into data: %q", man.Err)
	}
}

func tomlString(s string) string { return "'" + s + "'" }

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
