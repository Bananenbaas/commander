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

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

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
	end := time.Now().Add(time.Minute)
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

func order(m *Manager, id string) { m.send("fake", actionOut(id)) }

func button(text string) layout.Button {
	return layout.Button{Page: 1, Color: color.NRGBA{B: 0xFF, A: 0xFF}, Shows: &layout.PluginValue{Plugin: "fake", Value: "shields", Text: text}}
}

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
	other := button("Q {value}")
	other.Shows.Value = "quantum"
	if got := m.Fill(other).Title; got != "Q -" {
		t.Errorf("no value: %q", got)
	}
}

func TestCutsWhatDoesNotFit(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "the first value", lg, func() bool { return m.Fill(button("S {value}")).Title == "S 74" })
	long := strings.Repeat("and more ", 4)
	picture, noValue, noPlugin := button(long+"{value}"), button("Quantum {value}"), button("{value} "+long)
	picture.Shows.Value, noValue.Shows.Value, noPlugin.Shows.Plugin = "pic", "quantum", "gone"
	waitFor(t, "the picture", lg, func() bool { return m.Fill(picture).Picture != "" })
	for name, c := range map[string]struct {
		b    layout.Button
		want bool
	}{
		"a text that fits":         {button("Shields\n{value}"), false},
		"spaces that go":           {button("Shields \n {value} "), false},
		"small, but whole":         {button("{value} of all shields"), false},
		"a long text after it":     {button("Shields\n{value} " + long), true},
		"a long name above it":     {button(long + "\n{value}"), true},
		"a picture":                {picture, false},
		"no value yet":             {noValue, false},
		"a plugin that isn't on":   {noPlugin, true},
		"a button without a value": {layout.Button{Title: long + long}, false},
	} {
		if got := m.Cuts(c.b); got != c.want {
			t.Errorf("%s: cut %v, drawn as %q", name, got, m.Fill(c.b).Title)
		}
	}
}

func TestPressAndAction(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Log == "ready" })
	m.Press("fake", "shields", "kb7/Desktop/1.0", true)
	waitFor(t, "the press", lg, func() bool { return lg.count("got pressed shields kb7/Desktop/1.0") == 1 })
	m.Press("fake", "shields", "displaypad/Desktop/4", false)
	waitFor(t, "the release", lg, func() bool { return lg.count("got released shields displaypad/Desktop/4") == 1 })
	if err := m.Action(action.Plugin{Plugin: "fake", Action: "gear"}, false, nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the action", lg, func() bool { return info(m, "fake").Log == "got action gear" })
	if err := m.Action(action.Plugin{Plugin: "fake", Action: "set"}, false, nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the new value", lg, func() bool { return m.Fill(button("{value}")).Title == "50" })
	if err := m.Action(action.Plugin{Plugin: "other", Action: "gear"}, false, nil); !errors.Is(err, ErrUnknown) {
		t.Errorf("unknown plugin: %v", err)
	}
}

func TestSignalsFollowThePlugin(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "the signal", lg, func() bool { return m.Signals()["fake.shields_low"] })
	order(m, "off")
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

func TestSwitchingOffStopsIt(t *testing.T) {
	const patience = time.Minute
	dir := fakeDir(t, "deaf", true)
	m, lg := start(t, dir, Options{Grace: 300 * time.Millisecond})
	waitFor(t, "the start", lg, func() bool { return len(info(m, "fake").Values) == 2 })
	began := time.Now()
	if err := setOn(m, false, false); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > patience {
		t.Errorf("switching off took %v", took)
	}
	if lg.count("did not end within") != 1 {
		t.Errorf("not killed:\n%s", lg)
	}
	dir2 := fakeDir(t, "normal", true)
	m2, lg2 := start(t, dir2, Options{Grace: patience})
	waitFor(t, "the start", lg2, func() bool { return info(m2, "fake").Status == StatusRunning })
	m2.Close()
	if lg2.count("did not end within") != 0 {
		t.Errorf("a plugin that ends by itself was killed:\n%s", lg2)
	}
}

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
	if in := info(m2, "fake"); in.Status != StatusQuit {
		t.Errorf("status %q", in.Status)
	}
	if err := setOn(m2, false, false); err != nil {
		t.Fatal(err)
	}
	if err := setOn(m2, true, false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a new start", lg2, func() bool { return lg2.count("plugin fake: started") == 5 })
}

func TestFailedSaysWhy(t *testing.T) {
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
		{"a program outside the folder", "nohello", change{manifest: "name = \"Fake game\"\nprogram = \"../other/x.exe\"\n"}, "Could not start. The reason is in the log."},
		{"a program that is a folder", "nohello", change{manifest: "name = \"Fake game\"\nprogram = \"tools\"\n", folder: "tools"}, "Could not start. The reason is in the log."},
		{"a program in the data folder", "nohello", change{manifest: "name = \"Fake game\"\nprogram = \"data/x.exe\"\n", folder: "data", file: "data/x.exe"}, "Could not start. The reason is in the log."},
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
	m, lg := start(t, fakeDir(t, "crash", true), Options{RestartWait: 50 * time.Millisecond, Window: time.Minute, Restarts: 3})
	waitFor(t, "the stop", lg, func() bool { return lg.count("stopped after 3 restarts") == 1 })
	if in := info(m, "fake"); in.Status != StatusStopped {
		t.Errorf("status %q", in.Status)
	}
}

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

func TestBadOutput(t *testing.T) {
	for _, what := range []string{"bad", "long"} {
		t.Run(what, func(t *testing.T) {
			m, lg := start(t, fakeDir(t, "normal", true), Options{RestartWait: 300 * time.Millisecond})
			waitFor(t, "the start", lg, func() bool { return info(m, "fake").Log == "ready" })
			order(m, what)
			waitFor(t, "the stop", lg, func() bool { return lg.count("stopping it") == 1 })
			waitFor(t, "the restart", lg, func() bool { return lg.count("plugin fake: started") == 2 })
			waitFor(t, "the value again", lg, func() bool { return m.Fill(button("{value}")).Title == "74" })
		})
	}
}

func TestUnknownLoggedOnce(t *testing.T) {
	m, lg := start(t, fakeDir(t, "normal", true), Options{})
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Log == "ready" })
	order(m, "unknown")
	waitFor(t, "the action", lg, func() bool { return info(m, "fake").Log == "got action unknown" })
	if n := lg.count(`unknown message "wave"`); n != 1 {
		t.Errorf("logged %d times", n)
	}
	if info(m, "fake").Status != StatusRunning {
		t.Error("stopped")
	}
}

func TestPictureOutsideRefused(t *testing.T) {
	dir := fakeDir(t, "normal", true)
	m, lg := start(t, dir, Options{})
	waitFor(t, "the start", lg, func() bool { return info(m, "fake").Log == "ready" })
	order(m, "outside")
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
	if _, err := inside(filepath.Join(root, "gone"), "p.exe"); err == nil || errors.As(err, new(notThere)) {
		t.Errorf("folder gone: %v", err)
	}
}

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
		StatusFiles:             "Could not start. Commander can't read the plugin's files.",
		StatusFilesInUse:        "Could not start. Another program is using the plugin's files. Close that program, then turn the plugin off and on again.",
		StatusChanged:           "Off. The plugin's files changed since you turned it on. Turn it on again if you trust the new files.",
		StatusAsks:              "Off. Commander needs your permission to run this plugin. Turn it on again if you trust it.",
		OffText("Star Citizen"): "Star Citizen is off.",
		NoValue:                 "-",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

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

func TestFillANameAboveTheValue(t *testing.T) {
	m := New(Options{Dir: t.TempDir()})
	p := &plug{man: Manifest{ID: "fake", Name: "Fake"}, values: map[string]Value{}}
	m.plugins["fake"], m.entries["fake"], m.allowed["fake"] = p, Entry{On: true}, "sha256-v1:fake"
	value := button("Speed\n{value}").Shows.Value
	if got := m.Fill(button("Speed\n{value}")); got.Title != "Speed\n-" {
		t.Errorf("before the first value: %q", got.Title)
	}
	for text, want := range map[string]string{"163 m/s": "Speed\n163 m/s", "": "Speed\n"} {
		p.values[value] = Value{Text: text}
		if got := m.Fill(button("Speed\n{value}")); got.Title != want || got.TitleSize != "" {
			t.Errorf("%q: %q at %q, want %q", text, got.Title, got.TitleSize, want)
		}
	}
	p.values[value] = Value{Text: "85%"}
	name := "Speed, or time left in quantum travel now"
	got := m.Fill(button(name + "\n{value}"))
	cut, shown, _ := strings.Cut(got.Title, "\n")
	if shown != "85%" || got.TitleSize != "" || !strings.HasPrefix(name, cut) || len(cut) < 8 || cut == name {
		t.Errorf("a long name: %q at %q", got.Title, got.TitleSize)
	}
}

func limitPlug(t *testing.T, clock *time.Time) (*Manager, *plug, *logs) {
	t.Helper()
	lg := &logs{}
	m := New(Options{Logf: lg.logf, Now: func() time.Time { return *clock }})
	p := &plug{
		man:    Manifest{ID: "lim", Name: "Lim"},
		values: map[string]Value{}, signals: map[string]bool{}, logged: map[string]bool{},
		out:    make(chan []byte, 1),
		offers: &helloIn{Values: []Named{{ID: "v"}}, Actions: []Named{{ID: "gear"}}}, greeted: true,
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
	before := len(lg.lines)
	m.handle(p, []byte(`{"value":{"id":"`+fmt.Sprintf("%06d", 0)+strings.Repeat("x", 20000)+`","text":"1"}}`))
	if len(lg.lines) != before {
		t.Error("a known key was logged again")
	}
}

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
	m2, p2, lg2 := limitPlug(t, &clock)
	for i := 0; i < 60; i++ {
		clock = clock.Add(time.Second)
		m2.handle(p2, []byte(`{"log":"tick"}`))
	}
	if lg2.count("lim: tick") != 60 || lg2.count("dropped") != 0 {
		t.Errorf("a normal rate lost lines:\n%s", lg2)
	}
}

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
	flood(logMax)
	if n := lg.count("(error output): err "); n != logMax {
		t.Errorf("%d lines kept, want %d", n, logMax)
	}
	if lg.count("dropped") != 0 {
		t.Errorf("a dropped line without drops:\n%s", lg)
	}
	flood(50)
	if n := lg.count("(error output): err "); n != logMax {
		t.Errorf("%d lines kept, want %d", n, logMax)
	}
	if n := lg.count("plugin lim: 50 standard error lines dropped (more than 100 in 10s)"); n != 1 {
		t.Errorf("%d dropped lines, want 1:\n%s", n, lg)
	}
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
	clock = clock.Add(logWindow)
	m.readErr(p, strings.NewReader("last\n"))
	if n := lg.count("(error output): last"); n != 1 {
		t.Errorf("standard error blocked by log messages:\n%s", lg)
	}
	m2, p2, lg2 := limitPlug(t, &clock)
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

func TestValueBurstKeepsLast(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, p, _ := limitPlug(t, &clock)
	for i := 0; i < 10000; i++ {
		m.handle(p, []byte(fmt.Sprintf(`{"value":{"id":"v","text":"%d"}}`, i)))
	}
	if got := p.values["v"].Text; got != "9999" {
		t.Errorf("last value %q", got)
	}
}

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

func TestRefreshLeavesAStoppedPluginStopped(t *testing.T) {
	o := Options{RestartWait: 20 * time.Millisecond, Window: time.Minute, Restarts: 1}
	m, lg := start(t, fakeDir(t, "crash", true), o)
	runnerOf := func() *runner {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.plugins["fake"].run
	}
	run := runnerOf()
	select {
	case <-run.done:
	case <-time.After(15 * time.Second):
		t.Fatalf("the plugin did not stop; log:\n%s", lg)
	}
	m.Refresh()
	if runnerOf() != run {
		t.Error("a refresh started a stopped plugin again")
	}
	if in := info(m, "fake"); !in.On || in.Status != StatusStopped {
		t.Errorf("info %+v", in)
	}
}

func TestMessagesAPluginDoesNotReadAreDropped(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, p, lg := limitPlug(t, &clock)
	m.plugins["lim"] = p
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 5 {
			m.Press("lim", "v", "displaypad/Desktop/0", true)
		}
		if err := m.Action(of("gear"), false, nil); !errors.Is(err, errNotReading) {
			t.Errorf("action with a full queue: %v", err)
		}
	}()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("a plugin that reads nothing holds up its caller")
	}
	if n := lg.count("messages are dropped"); n != 1 {
		t.Errorf("%d lines about it, want 1:\n%s", n, lg)
	}
	p.out = nil
	if err := m.Action(of("gear"), false, nil); !errors.Is(err, ErrNotOn) {
		t.Errorf("action of a plugin that does not run: %v", err)
	}
}

func TestSwitchAfterUnreadableSettings(t *testing.T) {
	dir := fakeDir(t, "normal", false)
	path := filepath.Join(dir, Folder, SettingsFile)
	if err := os.WriteFile(path, []byte("["), 0600); err != nil {
		t.Fatal(err)
	}
	m, _ := start(t, dir, Options{})
	if _, err := m.SetOn("fake", false, ""); err == nil || settingsText(t, dir) != "[" {
		t.Fatal("overwrote unreadable settings")
	}
	if err := SaveSettings(dir, map[string]Entry{"other": {On: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetOn("fake", false, ""); err != nil {
		t.Fatal(err)
	}
	if entries, err := LoadSettings(dir); err != nil || !entries["other"].On {
		t.Fatal(entries, err)
	}
}
