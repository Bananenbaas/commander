// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

// start starts a Manager for dir. Without o.Consent it gets a memStore that
// allows the plugin fake with the files it has now, so one that fakeDir
// switched on runs.
func start(t *testing.T, dir string, o Options) (*Manager, *logs) {
	t.Helper()
	lg := &logs{}
	if o.Consent == nil {
		store := &memStore{}
		if fp, err := Fingerprint(pluginDir(dir)); err == nil {
			store.recs = map[string]string{"fake": fp}
		}
		o.Consent = store
	}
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
		t.Errorf("color %v", got)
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
	if err := setOn(m2, false, false); err != nil {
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
	if err := setOn(m, false, false); err != nil {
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
	// It exits before its hello: Commander says so (TestFailedSaysWhy).
	if in := info(m2, "fake"); in.Status != StatusQuit {
		t.Errorf("status %q", in.Status)
	}
	// Switching it off and on starts it again.
	if err := setOn(m2, false, false); err != nil {
		t.Fatal(err)
	}
	if err := setOn(m2, true, false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a new start", lg2, func() bool { return lg2.count("plugin fake: started") == 5 })
}

// TestFailedSaysWhy: a plugin that never got to its hello says why its last
// run did not, where Commander knows it; a cause it cannot name keeps
// StatusFailed (TestFingerprintFails).
func TestFailedSaysWhy(t *testing.T) {
	// manifest replaces the plugin's plugin.toml; program, when not "",
	// replaces its program file with these bytes; folder, when not "", is
	// made in the plugin's folder, and file, when not "", an empty file.
	type change struct{ manifest, program, folder, file string }
	for _, c := range []struct {
		name, mode string
		change     change
		want       string
	}{
		{"exits at once with 1", "nohello", change{}, "Could not start. The plugin's program quit before it finished starting."},
		{"exits at once with 0", "quit", change{}, "Could not start. The plugin's program quit before it finished starting."},
		{"another protocol", "oldproto", change{}, "Could not start. The plugin is made for another version of Commander."},
		{"a line that is not JSON", "garbage", change{}, "Could not start. The plugin's program sent a message Commander can't read."},
		{"a line too long", "longline", change{}, "Could not start. The plugin's program sent a message Commander can't read."},
		{"no program file", "nohello", change{manifest: "name = \"Fake game\"\nprogram = \"missing.exe\"\n"}, "Could not start. The plugin's program file is missing."},
		{"plugin.toml broken", "nohello", change{manifest: "name = \n"}, "Could not start. Commander can't read the plugin's plugin.toml file."},
		{"plugin.toml without a program", "nohello", change{manifest: "name = \"Fake game\"\n"}, "Could not start. Commander can't read the plugin's plugin.toml file."},
		// A program path Commander refuses keeps the sentence it had.
		{"a program outside the folder", "nohello", change{manifest: "name = \"Fake game\"\nprogram = \"../other/x.exe\"\n"}, "Could not start. The reason is in the log."},
		{"a program that is a folder", "nohello", change{manifest: "name = \"Fake game\"\nprogram = \"tools\"\n", folder: "tools"}, "Could not start. The reason is in the log."},
		{"a program in the data folder", "nohello", change{manifest: "name = \"Fake game\"\nprogram = \"data/x.exe\"\n", folder: "data", file: "data/x.exe"}, "Could not start. The reason is in the log."},
		// A file that is not a program is not a refusal, on any system.
		{"not a program", "nohello", change{program: "this is not a program\n"}, "Could not start. The reason is in the log."},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := fakeDir(t, c.mode, true)
			pdir := filepath.Join(dir, Folder, "fake")
			if c.change.folder != "" {
				if err := os.MkdirAll(filepath.Join(pdir, c.change.folder), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if c.change.file != "" {
				if err := os.WriteFile(filepath.Join(pdir, filepath.FromSlash(c.change.file)), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if c.change.manifest != "" {
				if err := os.WriteFile(filepath.Join(pdir, ManifestFile), []byte(c.change.manifest), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if c.change.program != "" {
				// The program may be a link to the test binary: it goes
				// first, so the binary is never written.
				prog := filepath.Join(pdir, "fake.exe")
				if err := os.Remove(prog); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(prog, []byte(c.change.program), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			m, lg := start(t, dir, Options{RestartWait: 50 * time.Millisecond, Window: time.Minute, Restarts: 3})
			waitFor(t, "the stop", lg, func() bool { return lg.count("stopped after 3 restarts") == 1 })
			if in := info(m, "fake"); in.Status != c.want {
				t.Errorf("status %q, want %q; log:\n%s", in.Status, c.want, lg)
			}
		})
	}
	// A plugin that got to its hello and then ended is stopped, whatever
	// came after.
	m, lg := start(t, fakeDir(t, "crash", true), Options{RestartWait: 50 * time.Millisecond, Window: time.Minute, Restarts: 3})
	waitFor(t, "the stop", lg, func() bool { return lg.count("stopped after 3 restarts") == 1 })
	if in := info(m, "fake"); in.Status != StatusStopped {
		t.Errorf("status %q", in.Status)
	}
}

// TestStartCauses: the causes of a program that cannot be started that
// Commander names, and one it cannot, which keeps StatusFailed.
func TestStartCauses(t *testing.T) {
	for err, want := range map[error]string{
		&os.PathError{Op: "fork/exec", Path: "p.exe", Err: os.ErrNotExist}: StatusNoProgram,
		&exec.Error{Name: "p.exe", Err: exec.ErrNotFound}:                  StatusNoProgram,
		errors.New("the process cannot access the file"):                   "",
	} {
		if got := startCause(err); got != want {
			t.Errorf("%v: %q, want %q", err, got, want)
		}
	}
	for bad, want := range map[string]string{
		badNotJSON: StatusUnreadable,
		"speaks protocol none, Commander speaks 1": StatusProtocol,
		"something else": "",
	} {
		if got := badCause(bad); got != want {
			t.Errorf("%q: %q, want %q", bad, got, want)
		}
	}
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
// only; the answer is kept in the consent store, and only the switch in
// the settings.
func TestQuestionAskedOnce(t *testing.T) {
	dir := fakeDir(t, "normal", false)
	store := &memStore{}
	m, lg := start(t, dir, Options{Consent: store})
	if in := info(m, "fake"); in.On || in.Asked || in.Status != StatusOff {
		t.Fatalf("info %+v", in)
	}
	if err := setOn(m, true, false); !errors.Is(err, errAsked) {
		t.Fatalf("without the answer: %v", err)
	}
	if err := setOn(m, true, true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	if err := setOn(m, false, false); err != nil {
		t.Fatal(err)
	}
	if err := setOn(m, true, false); err != nil {
		t.Fatalf("asked again: %v", err)
	}
	setOn(m, false, false)
	e, err := LoadSettings(dir)
	if err != nil || e["fake"] != (Entry{On: false}) {
		t.Fatalf("settings %+v, %v", e, err)
	}
	if s := read(t, filepath.Join(dir, Folder, SettingsFile)); !strings.HasPrefix(s, settingsHeader) || strings.Contains(s, "asked") {
		t.Errorf("settings file:\n%s", s)
	}
	m2, _ := start(t, dir, Options{Consent: store})
	if in := info(m2, "fake"); !in.Asked || in.On {
		t.Errorf("after a restart %+v", in)
	}
	if err := setOn(m2, true, false); err != nil {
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
	write("odd/plugin.toml", "program = \"p.exe\"\ncolor = 1\n")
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

// TestManifestCauses: a plugin.toml that cannot be read or used as written
// is Unreadable, a program it names that is not there is NoProgram, and a
// program path Commander refuses is neither.
func TestManifestCauses(t *testing.T) {
	root := filepath.Join(t.TempDir(), Folder)
	write := func(rel, text string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("broken/plugin.toml", "name = \n")
	write("odd/plugin.toml", "program = \"p.exe\"\ncolor = 1\n")
	write("noprog/plugin.toml", "name = \"x\"\n")
	write("missing/plugin.toml", "program = \"p.exe\"\n")
	write("away/plugin.toml", "program = \"../other/p.exe\"\n")
	write("other/p.exe", "x")
	write("folder/plugin.toml", "program = \"tools\"\n")
	os.MkdirAll(filepath.Join(root, "folder", "tools"), 0o755)
	write("indata/plugin.toml", "program = \"data/p.exe\"\n")
	write("indata/data/p.exe", "x")
	// A plugin.toml that is a folder cannot be read.
	os.MkdirAll(filepath.Join(root, "unread", ManifestFile), 0o755)
	for id, want := range map[string][2]bool{
		"broken": {true, false}, "odd": {true, false}, "noprog": {true, false}, "unread": {true, false},
		"missing": {false, true},
		"away":    {false, false}, "folder": {false, false}, "indata": {false, false},
	} {
		m := readManifest(root, id)
		if m.Err == "" || m.Unreadable != want[0] || m.NoProgram != want[1] {
			t.Errorf("%s: %q unreadable %v no program %v, want %v", id, m.Err, m.Unreadable, m.NoProgram, want)
		}
	}
	// A plugin's folder that is gone is not a program that is missing.
	if _, err := inside(filepath.Join(root, "gone"), "p.exe"); err == nil || errors.As(err, new(notThere)) {
		t.Errorf("folder gone: %v", err)
	}
}

// TestApprovedTexts: what a user reads of a plugin is the text of
// docs/design/plugins.md.
func TestApprovedTexts(t *testing.T) {
	for got, want := range map[string]string{
		StatusRunning:           "Running",
		StatusStopped:           "Stopped",
		StatusOff:               "Off",
		StatusFailed:            "Could not start. The reason is in the log.",
		StatusNoProgram:         "Could not start. The plugin's program file is missing.",
		StatusBadManifest:       "Could not start. Commander can't read the plugin's plugin.toml file.",
		StatusRefused:           "Could not start. Windows won't let Commander run the plugin's program.",
		StatusQuit:              "Could not start. The plugin's program quit before it finished starting.",
		StatusProtocol:          "Could not start. The plugin is made for another version of Commander.",
		StatusUnreadable:        "Could not start. The plugin's program sent a message Commander can't read.",
		StatusChanged:           "Off. The plugin's files changed since you switched it on. Switch it on again if you trust the new files.",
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
	m.entries["fake"] = Entry{On: true}
	m.allowed["fake"] = "sha256-v1:fake"
	if got := m.Fill(button("S {value}")); got.Title != "S -" || got.TitleSize != "" {
		t.Errorf("short: %q at %q", got.Title, got.TitleSize)
	}
	got := m.Fill(button(strings.Repeat("W", 40) + "{value}"))
	if got.TitleSize != "small" || len(got.Title) >= 40 || got.Title == "" {
		t.Errorf("long: %q at %q", got.Title, got.TitleSize)
	}
}

// limitPlug is a plugin that runs without a program: handle takes its
// lines, and clock is the time the Manager sees.
func limitPlug(t *testing.T, clock *time.Time) (*Manager, *plug, *logs) {
	t.Helper()
	lg := &logs{}
	m := New(Options{Logf: lg.logf, Now: func() time.Time { return *clock }})
	p := &plug{
		man:    Manifest{ID: "lim", Name: "Lim"},
		values: map[string]Value{}, signals: map[string]bool{}, logged: map[string]bool{},
		out:    make(chan []byte, 1),
		offers: &helloIn{Values: []Named{{ID: "v"}}},
	}
	return m, p, lg
}

func TestDocumentedValuesAndLogLines(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, p, lg := limitPlug(t, &clock)
	m.plugins["lim"] = p
	m.entries["lim"] = Entry{On: true}
	m.allowed["lim"] = "yes"
	b := button("a{value}b")
	b.Shows.Plugin, b.Shows.Value = "lim", "v"
	for _, step := range []struct{ line, want string }{
		{"", "a-b"},
		{`{"value":{"id":"v","text":"74"}}`, "a74b"},
		{`{"value":{"id":"v"}}`, "a74b"},
		{`{"value":{"id":"v","color":"#ff0000"}}`, "a74b"},
		{`{"value":{"id":"v","text":""}}`, "ab"},
		{`{"value":{"id":"v","text":"75"}}`, "a75b"},
		{`{"value":{"id":"v","text":"76","picture":""}}`, "a75b"},
	} {
		m.handle(p, []byte(step.line))
		if got := m.Fill(b).Title; got != step.want {
			t.Errorf("after %q the button says %q, want %q", step.line, got, step.want)
		}
	}
	if n := lg.count(`value "v": picture refused: no path given`); n != 1 {
		t.Errorf("%d lines about an empty picture:\n%s", n, lg)
	}
	m.clear(p)
	if got := m.Fill(b).Title; got != "a-b" {
		t.Errorf("after the plugin stopped the button says %q", got)
	}
	if n := lg.count(`value "v" has neither text nor picture; ignored`); n != 1 {
		t.Errorf("%d lines about a value without text or picture:\n%s", n, lg)
	}
	long, cut := strings.Repeat("x", 300), strings.Repeat("x", 200)
	m.handle(p, []byte(`{"log":"`+long+`"}`))
	m.readErr(p, strings.NewReader(long+"\n"))
	for _, want := range []string{"plugin lim: " + cut, "plugin lim (error output): " + cut} {
		if !slices.Contains(lg.lines, want) {
			t.Errorf("the log lacks %q:\n%s", want, lg)
		}
	}
}

// TestLogOnceIsBounded: a flood of different ids, long ones too, keeps at
// most logOnceMax keys, each cut, and says once that the rest are not
// logged.
func TestLogOnceIsBounded(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, p, lg := limitPlug(t, &clock)
	for i := 0; i < 5*logOnceMax; i++ {
		id := fmt.Sprintf("%06d", i) + strings.Repeat("x", 20000)
		m.handle(p, []byte(`{"value":{"id":"`+id+`","text":"1"}}`))
	}
	if len(p.logged) != logOnceMax {
		t.Errorf("%d keys, want %d", len(p.logged), logOnceMax)
	}
	for k := range p.logged {
		if n := len([]rune(k)); n > maxKey {
			t.Fatalf("key of %d characters", n)
		}
	}
	if n := lg.count("is not in its hello"); n != logOnceMax {
		t.Errorf("%d problem lines, want %d", n, logOnceMax)
	}
	if n := lg.count("the rest are not logged"); n != 1 {
		t.Errorf("%d lines about the full map, want 1", n)
	}
	for _, s := range lg.lines {
		if len(s) > 1000 {
			t.Fatalf("a log line of %d bytes", len(s))
		}
	}
	// A key it knows is still not logged twice.
	before := len(lg.lines)
	m.handle(p, []byte(`{"value":{"id":"`+fmt.Sprintf("%06d", 0)+strings.Repeat("x", 20000)+`","text":"1"}}`))
	if len(lg.lines) != before {
		t.Error("a known key was logged again")
	}
}

// TestLogLimit: a flood of log messages gives logMax lines and one line
// with the rest per window; a plugin at a normal rate loses nothing.
func TestLogLimit(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, p, lg := limitPlug(t, &clock)
	for i := 0; i < 1000; i++ {
		m.handle(p, []byte(fmt.Sprintf(`{"log":"line %d"}`, i)))
	}
	if n := lg.count("lim: line "); n != logMax {
		t.Errorf("%d lines kept, want %d", n, logMax)
	}
	if n := lg.count("dropped"); n != 0 {
		t.Errorf("the dropped line came before the window ended")
	}
	if p.lastLog != fmt.Sprintf("line %d", logMax-1) {
		t.Errorf("last log %q", p.lastLog)
	}
	clock = clock.Add(logWindow)
	m.handle(p, []byte(`{"log":"next"}`))
	if n := lg.count("900 log messages dropped"); n != 1 {
		t.Errorf("%d dropped lines, want 1:\n%s", n, lg)
	}
	if n := lg.count("lim: next"); n != 1 || p.lastLog != "next" {
		t.Errorf("the next window did not start: %d, %q", n, p.lastLog)
	}
	// A plugin that logs once a second, for a minute, loses nothing.
	m2, p2, lg2 := limitPlug(t, &clock)
	for i := 0; i < 60; i++ {
		clock = clock.Add(time.Second)
		m2.handle(p2, []byte(`{"log":"tick"}`))
	}
	if lg2.count("lim: tick") != 60 || lg2.count("dropped") != 0 {
		t.Errorf("a normal rate lost lines:\n%s", lg2)
	}
}

// TestErrorOutputLimit: standard error gets the same limit as `log`
// messages, with its own count, and a plugin that floods it is not blocked.
func TestErrorOutputLimit(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, p, lg := limitPlug(t, &clock)
	flood := func(n int) {
		var b strings.Builder
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, "err %d\n", i)
		}
		m.readErr(p, strings.NewReader(b.String()))
	}
	// The reader ends after 100 lines: all are kept, nothing is dropped.
	flood(logMax)
	if n := lg.count("(error output): err "); n != logMax {
		t.Errorf("%d lines kept, want %d", n, logMax)
	}
	if lg.count("dropped") != 0 {
		t.Errorf("a dropped line without drops:\n%s", lg)
	}
	// The same window: the 101st and later are dropped, one line at the end.
	flood(50)
	if n := lg.count("(error output): err "); n != logMax {
		t.Errorf("%d lines kept, want %d", n, logMax)
	}
	if n := lg.count("plugin lim: 50 standard error lines dropped (more than 100 in 10s)"); n != 1 {
		t.Errorf("%d dropped lines, want 1:\n%s", n, lg)
	}
	// `log` messages have their own allowance, and the other way round.
	for i := 0; i < 1000; i++ {
		m.handle(p, []byte(fmt.Sprintf(`{"log":"msg %d"}`, i)))
	}
	if n := lg.count("lim: msg "); n != logMax {
		t.Errorf("%d log messages kept, want %d", n, logMax)
	}
	flood(10)
	if n := lg.count("(error output): err "); n != logMax {
		t.Errorf("standard error was not over its limit yet: %d", n)
	}
	// A new window allows lines again. What the old window dropped was
	// already reported when the earlier reader reached the end of its pipe.
	clock = clock.Add(logWindow)
	m.readErr(p, strings.NewReader("fresh 1\n"+strings.Repeat("more\n", 200)))
	if n := lg.count("(error output): fresh 1"); n != 1 {
		t.Errorf("the new window did not start:\n%s", lg)
	}
	if n := lg.count("10 standard error lines dropped"); n != 1 {
		t.Errorf("%d dropped lines for the old window, want 1:\n%s", n, lg)
	}
	if n := lg.count("101 standard error lines dropped"); n != 1 {
		t.Errorf("the new window's drops were not counted once:\n%s", lg)
	}
	// Log messages, now over their limit, do not use up standard error.
	clock = clock.Add(logWindow)
	m.readErr(p, strings.NewReader("last\n"))
	if n := lg.count("(error output): last"); n != 1 {
		t.Errorf("standard error blocked by log messages:\n%s", lg)
	}
	// The line about the drops comes at the moment the window ends, while
	// the pipe is still open.
	m2, p2, lg2 := limitPlug(t, &clock)
	// The clock moves on after logMax+7 lines have asked for it, so the
	// moment does not depend on how fast the reader is.
	var cmu sync.Mutex
	asked := 0
	base := clock
	m2.o.Now = func() time.Time {
		cmu.Lock()
		defer cmu.Unlock()
		asked++
		if asked > logMax+7 {
			return base.Add(logWindow)
		}
		return base
	}
	pr, pw := io.Pipe()
	done := make(chan struct{})
	go func() {
		m2.readErr(p2, pr)
		close(done)
	}()
	for i := 0; i < logMax+7; i++ {
		fmt.Fprintf(pw, "e %d\n", i)
	}
	fmt.Fprintln(pw, "after")
	waitFor(t, "the dropped line", lg2, func() bool { return lg2.count("7 standard error lines dropped") == 1 })
	pw.Close()
	<-done
	if n := lg2.count("(error output): after"); n != 1 {
		t.Errorf("the line of the new window is missing:\n%s", lg2)
	}
	if lg2.count("dropped") != 1 {
		t.Errorf("more than one dropped line:\n%s", lg2)
	}
}

// TestErrorOutputFlood: a plugin that writes 10000 lines to standard error
// at once is not blocked and ends normally; the log gets the first logMax
// and one line with the rest.
func TestErrorOutputFlood(t *testing.T) {
	frozen := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	o := Options{RestartWait: time.Hour, Now: func() time.Time { return frozen }}
	_, lg := start(t, fakeDir(t, "noisy", true), o)
	waitFor(t, "the dropped line", lg, func() bool { return lg.count("9900 standard error lines dropped") == 1 })
	waitFor(t, "its end", lg, func() bool { return lg.count("plugin fake: ended") >= 1 })
	if n := lg.count("(error output): noise "); n != logMax {
		t.Errorf("%d lines kept, want %d", n, logMax)
	}
}

// TestErrorOutputTooLong: a standard error line over MaxLine stops the
// reading of the log, one line says so, and the plugin is still drained and
// ends normally.
func TestErrorOutputTooLong(t *testing.T) {
	o := Options{RestartWait: time.Hour}
	_, lg := start(t, fakeDir(t, "longerr", true), o)
	waitFor(t, "its end", lg, func() bool { return lg.count("plugin fake: ended") >= 1 })
	if n := lg.count("a standard error line was longer than"); n != 1 {
		t.Errorf("%d too-long lines in the log, want 1:\n%s", n, lg)
	}
	if lg.count("(error output): after") != 0 {
		t.Errorf("a line after the long one was logged:\n%s", lg)
	}
}

// TestValueBurstKeepsLast: values are not limited here; a burst for one key
// ends with the last one, and one that did not change is not a change.
func TestValueBurstKeepsLast(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, p, _ := limitPlug(t, &clock)
	changes := 0
	m.o.OnChange = func() { changes++ }
	for i := 0; i < 10000; i++ {
		m.handle(p, []byte(fmt.Sprintf(`{"value":{"id":"v","text":"%d"}}`, i)))
	}
	if got := p.values["v"].Text; got != "9999" {
		t.Errorf("last value %q", got)
	}
	if changes != 10000 {
		t.Errorf("%d changes", changes)
	}
}

// TestPluginStringsAreCutBeforeLogging: a backslash path, a color and an
// id of 60 KB reach the log cut short.
func TestPluginStringsAreCutBeforeLogging(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, p, lg := limitPlug(t, &clock)
	p.man.Dir = t.TempDir()
	big := strings.Repeat(`a\"é`, 15000)
	for _, v := range []map[string]any{
		{"id": "v", "picture": `..\..\` + big},
		{"id": "v", "picture": big},
		{"id": "v", "text": "x", "color": `\` + big},
		{"id": big, "text": "x"},
	} {
		b, _ := json.Marshal(map[string]any{"value": v})
		m.handle(p, b)
	}
	if len(lg.lines) != 4 {
		t.Fatalf("%d lines:\n%.2000s", len(lg.lines), lg)
	}
	for _, s := range lg.lines {
		if len(s) > 1500 {
			t.Errorf("a log line of %d bytes", len(s))
		}
	}
}

// TestHelloFlood: a later hello replaces the lists; the values and signals
// of ids it no longer offers are forgotten, and only the first lines about
// it are logged.
func TestHelloFlood(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, p, lg := limitPlug(t, &clock)
	for i := 0; i < 1000; i++ {
		id := fmt.Sprintf("v%d", i)
		m.handle(p, []byte(`{"hello":{"protocol":1,"values":[{"id":"`+id+`"}],"signals":[{"id":"s`+id+`"}]}}`))
		m.handle(p, []byte(`{"value":{"id":"`+id+`","text":"1"}}`))
		m.handle(p, []byte(`{"signal":{"id":"s`+id+`","on":true}}`))
	}
	if len(p.values) != 1 || len(p.signals) != 1 {
		t.Errorf("%d values, %d signals kept", len(p.values), len(p.signals))
	}
	if n := lg.count("offers 1 values"); n != helloLines {
		t.Errorf("%d offers lines, want %d", n, helloLines)
	}
	if n := lg.count("sends hello again"); n != 1 {
		t.Errorf("%d lines about it, want 1", n)
	}
}

// TestIdenticalHelloIsNoChange: a hello that offers what is offered already
// and drops nothing gives no change notice.
func TestIdenticalHelloIsNoChange(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, p, _ := limitPlug(t, &clock)
	changes := 0
	m.o.OnChange = func() { changes++ }
	h := []byte(`{"hello":{"protocol":1,"values":[{"id":"a"}]}}`)
	m.handle(p, h)
	if changes != 1 {
		t.Fatalf("%d notices for the first hello", changes)
	}
	for i := 0; i < 100; i++ {
		m.handle(p, h)
	}
	if changes != 1 {
		t.Errorf("%d notices after 100 identical hellos, want 1", changes)
	}
}

func TestReopenStartsThePluginsAgain(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Status == StatusRunning })
	m.Close()
	m.Reopen()
	waitFor(t, "the start again", lg, func() bool { return lg.count("plugin fake: started") == 2 })
	m.Close()
}
