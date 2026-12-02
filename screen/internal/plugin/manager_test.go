// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// logs collects what a Manager logs.
type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

// count is the number of lines that hold sub.
func (l *logs) count(sub string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, s := range l.lines {
		if strings.Contains(s, sub) {
			n++
		}
	}
	return n
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

func start(t *testing.T, dir string, o Options) (*Manager, *logs) {
	t.Helper()
	lg := &logs{}
	o.Dir, o.Version, o.Logf = dir, "v-test", lg.logf
	m := New(o)
	m.Start()
	t.Cleanup(m.Close)
	return m, lg
}

func waitFor(t *testing.T, what string, lg *logs, cond func() bool) {
	t.Helper()
	end := time.Now().Add(15 * time.Second)
	for !cond() {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s; log:\n%s", what, lg)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func info(m *Manager, id string) Info {
	for _, in := range m.List() {
		if in.ID == id {
			return in
		}
	}
	return Info{}
}

func button(text string) layout.Button {
	return layout.Button{Page: 1, Color: color.NRGBA{B: 0xFF, A: 0xFF}, Shows: &layout.PluginValue{Plugin: "fake", Value: "shields", Text: text}}
}

// TestStartAndHello: a plugin that is on is started with Commander's
// hello, and what it offers, its values, its signal and its log line
// arrive.
func TestStartAndHello(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "the first value", lg, func() bool { return m.Fill(button("S {value}")).Title == "S 74" })
	in := info(m, "fake")
	if in.Name != "Fake game" || !in.On || in.Status != StatusRunning || len(in.Values) != 2 || len(in.Actions) != 2 || len(in.Signals) != 1 {
		t.Fatalf("info %+v", in)
	}
	if in.Actions[1].Name != "set" || in.Signals[0].Name != "Shields low" {
		t.Errorf("names: %+v %+v", in.Actions, in.Signals)
	}
	if got := m.Fill(button("{value}")).Color; got != (color.NRGBA{R: 0xff, G: 0x30, B: 0x30, A: 0xff}) {
		t.Errorf("colour %v", got)
	}
	waitFor(t, "the log line", lg, func() bool { return info(m, "fake").Log == "ready" })
	pic := button("{value}")
	pic.Shows.Value = "pic"
	if got := m.Fill(pic); got.Picture != filepath.Join(dir, Folder, "fake", "pic.png") || got.Title != "" {
		t.Errorf("picture %+v", got)
	}
	if got := m.Signals(); !got["fake.shields_low"] || len(got) != 1 {
		t.Errorf("signals %v", got)
	}
	// A value it never sent.
	other := button("Q {value}")
	other.Shows.Value = "quantum"
	if got := m.Fill(other).Title; got != "Q -" {
		t.Errorf("no value: %q", got)
	}
}

// TestPressAndAction: presses, releases and actions reach the plugin.
func TestPressAndAction(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Log == "ready" })
	m.Press("fake", "shields", "kb7/Desktop/1.0", true)
	waitFor(t, "the press", lg, func() bool { return lg.count("got pressed shields kb7/Desktop/1.0") == 1 })
	m.Press("fake", "shields", "displaypad/Desktop/4", false)
	waitFor(t, "the release", lg, func() bool { return lg.count("got released shields displaypad/Desktop/4") == 1 })
	if err := m.Action("fake", "gear"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the action", lg, func() bool { return info(m, "fake").Log == "got action gear" })
	if err := m.Action("fake", "set"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the new value", lg, func() bool { return m.Fill(button("{value}")).Title == "50" })
	if err := m.Action("other", "gear"); !errors.Is(err, ErrUnknown) {
		t.Errorf("unknown plugin: %v", err)
	}
}

// TestSignalsFollowThePlugin: a signal goes off when the plugin says so,
// and all are off once it is switched off; its buttons then say so.
func TestSignalsFollowThePlugin(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "the signal", lg, func() bool { return m.Signals()["fake.shields_low"] })
	m.Action("fake", "off")
	waitFor(t, "the signal off", lg, func() bool { return !m.Signals()["fake.shields_low"] })

	dir2 := fakeDir(t, "normal", true)
	m2, lg2 := start(t, dir2, Options{})
	waitFor(t, "the signal", lg2, func() bool { return m2.Signals()["fake.shields_low"] })
	if err := m2.SetOn("fake", false, false); err != nil {
		t.Fatal(err)
	}
	if got := m2.Signals(); len(got) != 0 {
		t.Errorf("signals after switching off: %v", got)
	}
	if in := info(m2, "fake"); in.On || in.Status != StatusOff {
		t.Errorf("info %+v", in)
	}
	if got := m2.Fill(button("{value}")).Title; got != "Fake game is off." {
		t.Errorf("off: %q", got)
	}
}

// TestSwitchingOffStopsIt: switching off closes the plugin's input; one
// that does not end then is killed after Grace.
func TestSwitchingOffStopsIt(t *testing.T) {
	dir := fakeDir(t, "deaf", true)
	m, lg := start(t, dir, Options{Grace: 300 * time.Millisecond})
	waitFor(t, "the start", lg, func() bool { return len(info(m, "fake").Values) == 2 })
	began := time.Now()
	if err := m.SetOn("fake", false, false); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("switching off took %v", took)
	}
	if lg.count("did not end within") != 1 {
		t.Errorf("not killed:\n%s", lg)
	}
	// Close with a plugin running ends it too.
	dir2 := fakeDir(t, "normal", true)
	m2, lg2 := start(t, dir2, Options{})
	waitFor(t, "the start", lg2, func() bool { return info(m2, "fake").Status == StatusRunning })
	m2.Close()
	if lg2.count("did not end within") != 0 {
		t.Errorf("a plugin that ends by itself was killed:\n%s", lg2)
	}
}

// TestRestartRule: a plugin that exits is started again after the wait, at
// most Restarts times within Window, and then stays stopped; one that
// never got to its hello could not start.
func TestRestartRule(t *testing.T) {
	o := Options{RestartWait: 50 * time.Millisecond, Window: time.Minute, Restarts: 3}
	m, lg := start(t, fakeDir(t, "crash", true), o)
	waitFor(t, "the stop", lg, func() bool { return lg.count("stopped after 3 restarts") == 1 })
	if in := info(m, "fake"); in.Status != StatusStopped {
		t.Errorf("status %q", in.Status)
	}
	if n := lg.count("plugin fake: started"); n != 4 {
		t.Errorf("started %d times, want 4:\n%s", n, lg)
	}
	m2, lg2 := start(t, fakeDir(t, "nohello", true), o)
	waitFor(t, "the stop", lg2, func() bool { return lg2.count("stopped after 3 restarts") == 1 })
	if in := info(m2, "fake"); in.Status != StatusFailed {
		t.Errorf("status %q", in.Status)
	}
	// Switching it off and on starts it again.
	if err := m2.SetOn("fake", false, false); err != nil {
		t.Fatal(err)
	}
	if err := m2.SetOn("fake", true, false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a new start", lg2, func() bool { return lg2.count("plugin fake: started") == 5 })
}

// TestBadOutput: a line that is not JSON, or longer than MaxLine, stops
// the plugin and it is started again; its values are gone meanwhile.
func TestBadOutput(t *testing.T) {
	for _, what := range []string{"bad", "long"} {
		t.Run(what, func(t *testing.T) {
			m, lg := start(t, fakeDir(t, "normal", true), Options{RestartWait: 300 * time.Millisecond})
			waitFor(t, "the start", lg, func() bool { return info(m, "fake").Log == "ready" })
			m.Action("fake", what)
			waitFor(t, "the stop", lg, func() bool { return lg.count("stopping it") == 1 })
			waitFor(t, "the restart", lg, func() bool { return lg.count("plugin fake: started") == 2 })
			waitFor(t, "the value again", lg, func() bool { return m.Fill(button("{value}")).Title == "74" })
		})
	}
}

// TestUnknownLoggedOnce: an unknown message is logged once and ignored.
func TestUnknownLoggedOnce(t *testing.T) {
	m, lg := start(t, fakeDir(t, "normal", true), Options{})
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Log == "ready" })
	m.Action("fake", "unknown")
	waitFor(t, "the action", lg, func() bool { return info(m, "fake").Log == "got action unknown" })
	if n := lg.count(`unknown message "wave"`); n != 1 {
		t.Errorf("logged %d times", n)
	}
	if info(m, "fake").Status != StatusRunning {
		t.Error("stopped")
	}
}

// TestPictureOutsideRefused: a picture outside the plugin's folder is
// refused, and the value stays as it was.
func TestPictureOutsideRefused(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Log == "ready" })
	m.Action("fake", "outside")
	waitFor(t, "the refusal", lg, func() bool { return lg.count("picture refused") == 1 })
	pic := button("{value}")
	pic.Shows.Value = "pic"
	if got := m.Fill(pic).Picture; got != filepath.Join(dir, Folder, "fake", "pic.png") {
		t.Errorf("picture %q", got)
	}
	if _, err := inside(filepath.Join(dir, Folder, "fake"), filepath.Join(dir, Folder, "outside.png")); err == nil {
		t.Error("an absolute path outside was taken")
	}
}

// TestQuestionAskedOnce: switching on needs the answer the first time
// only; the answer is kept in the settings.
func TestQuestionAskedOnce(t *testing.T) {
	dir := fakeDir(t, "normal", false)
	m, lg := start(t, dir, Options{})
	if in := info(m, "fake"); in.On || in.Asked || in.Status != StatusOff {
		t.Fatalf("info %+v", in)
	}
	if err := m.SetOn("fake", true, false); !errors.Is(err, ErrNotAsked) {
		t.Fatalf("without the answer: %v", err)
	}
	if err := m.SetOn("fake", true, true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	if err := m.SetOn("fake", false, false); err != nil {
		t.Fatal(err)
	}
	if err := m.SetOn("fake", true, false); err != nil {
		t.Fatalf("asked again: %v", err)
	}
	m.SetOn("fake", false, false)
	e, err := LoadSettings(dir)
	if err != nil || e["fake"] != (Entry{On: false, Asked: true}) {
		t.Fatalf("settings %+v, %v", e, err)
	}
	if !strings.HasPrefix(read(t, filepath.Join(dir, Folder, SettingsFile)), settingsHeader) {
		t.Error("no header")
	}
	m2, _ := start(t, dir, Options{})
	if in := info(m2, "fake"); !in.Asked || in.On {
		t.Errorf("after a restart %+v", in)
	}
	if err := m2.SetOn("fake", true, false); err != nil {
		t.Errorf("asked again after a restart: %v", err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestFind: folders whose name is no id are left out, and a plugin.toml
// that cannot be used is reported; its program must be in its folder.
func TestFind(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, text string) {
		p := filepath.Join(dir, Folder, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("good/plugin.toml", "program = \"p.exe\"\n")
	write("good/p.exe", "x")
	write("has space/plugin.toml", "program = \"p.exe\"\n")
	write("away/plugin.toml", "program = \"../good/p.exe\"\n")
	write("odd/plugin.toml", "program = \"p.exe\"\ncolour = 1\n")
	write("none/readme.txt", "")
	found, err := Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Manifest{}
	for _, f := range found {
		got[f.ID] = f
	}
	if len(got) != 4 {
		t.Fatalf("found %+v", found)
	}
	if g := got["good"]; g.Err != "" || g.Name != "good" || g.Program != filepath.Join(dir, Folder, "good", "p.exe") {
		t.Errorf("good %+v", g)
	}
	for id, want := range map[string]string{"away": "outside", "odd": "unknown key", "none": "cannot be read"} {
		if !strings.Contains(got[id].Err, want) {
			t.Errorf("%s: %q, want %q", id, got[id].Err, want)
		}
	}
	if none, err := Find(t.TempDir()); err != nil || none != nil {
		t.Errorf("no folder: %v %v", none, err)
	}
}

// TestApprovedTexts: what a player reads of a plugin is the text of
// docs/design/plugins.md.
func TestApprovedTexts(t *testing.T) {
	for got, want := range map[string]string{
		StatusRunning:           "Running",
		StatusStopped:           "Stopped",
		StatusOff:               "Off",
		StatusFailed:            "Could not start: the reason is in the log.",
		OffText("Star Citizen"): "Star Citizen is off.",
		NoValue:                 "-",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// TestFillFitsTheTitle: a text too long for the button is drawn small, then
// cut.
func TestFillFitsTheTitle(t *testing.T) {
	m := New(Options{Dir: t.TempDir()})
	if got := m.Fill(button("{value}")).Title; got != "fake is off." {
		t.Errorf("not found: %q", got)
	}
	m.plugins["fake"] = &plug{man: Manifest{ID: "fake", Name: "Fake"}, values: map[string]Value{}}
	m.entries["fake"] = Entry{On: true, Asked: true}
	if got := m.Fill(button("S {value}")); got.Title != "S -" || got.TitleSize != "" {
		t.Errorf("short: %q at %q", got.Title, got.TitleSize)
	}
	got := m.Fill(button(strings.Repeat("W", 40) + "{value}"))
	if got.TitleSize != "small" || len(got.Title) >= 40 || got.Title == "" {
		t.Errorf("long: %q at %q", got.Title, got.TitleSize)
	}
}
