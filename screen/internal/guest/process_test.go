// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/child"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	fakeEnv = "COMMANDER_FAKE_DEVICES"
	plenty  = 30 * time.Second
)

func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) == "1" && len(os.Args) == 2 {
		os.Exit(fakeProgram(os.Args[1]))
	}
	os.Setenv(fakeEnv, "1")
	os.Exit(m.Run())
}

func fakeProgram(mode string) int {
	switch mode {
	case "busy":
		return busyProgram()
	case "writing":
		return writingProgram()
	}
	in := newLines(os.Stdin)
	for {
		line, err := in.next()
		if err != nil {
			if mode == "deaf" {
				select {}
			}
			return 0
		}
		m, _ := read(line, fromGo)
		c, ok := m.(call)
		if !ok || mode == "deaf" {
			continue
		}
		result := "{}"
		switch c.name {
		case "hello":
			result = `{"protocol":1,"version":"fake","families":[]}`
		case "ping":
			result = `{"units":0,"critical_ms":0}`
		}
		fmt.Printf("{\"id\":%d,\"result\":%s}\n", c.id, result)
		if c.name == "stop" {
			return 0
		}
	}
}

type handClock struct {
	mu     sync.Mutex
	now    time.Time
	timers map[*handTimer]bool
}

type handTimer struct {
	at  time.Time
	due chan time.Time
}

func newHandClock() *handClock {
	return &handClock{now: time.Unix(1000, 0), timers: map[*handTimer]bool{}}
}

func (c *handClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *handClock) Timer(d time.Duration) (<-chan time.Time, func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &handTimer{c.now.Add(d), make(chan time.Time, 1)}
	c.timers[t] = true
	return t.due, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.timers, t)
	}
}

func (c *handClock) passes(t *testing.T, d time.Duration) {
	t.Helper()
	until(t, fmt.Sprintf("somebody waits %v", d), func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		for timer := range c.timers {
			if timer.at.Equal(c.now.Add(d)) {
				return true
			}
		}
		return false
	})
	c.advance(d)
}

func (c *handClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	for timer := range c.timers {
		if !timer.at.After(c.now) {
			timer.due <- c.now
			delete(c.timers, timer)
		}
	}
}

func until(t *testing.T, what string, is func() bool) {
	t.Helper()
	for end := time.Now().Add(plenty); !is(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s: not within %v", what, plenty)
		}
	}
}

func self(t *testing.T) (path, sum string) {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return path, sumOf(t, path)
}

func sumOf(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:])
}

func (p *Program) became(t *testing.T, want Now) {
	t.Helper()
	until(t, fmt.Sprintf("%+v", want), func() bool { return p.Now() == want })
}

func TestAReleasedCommanderStartsOnlyTheFileItKnows(t *testing.T) {
	path, sum := self(t)
	other := strings.Repeat("0", 64)
	for _, c := range []struct {
		version, sum string
		runs         bool
	}{
		{"v0.4.0", sum, true},
		{"v0.4.0", strings.ToUpper(sum), true},
		{"v0.4.0", other, false},
		{"v0.4.0", "", false},
		{"", "", false},
		{"dev", "", true},
		{"dev", sum, true},
		{"dev", other, false},
	} {
		p := New(Options{Path: path, SHA256: c.sum, Version: c.version, Args: []string{"good"}, Logf: t.Logf})
		p.Start()
		if c.runs {
			p.became(t, Now{Phase: module.Running})
			if p.TakeOver() {
				t.Errorf("%s with %q: a takeover while it runs", c.version, c.sum)
			}
		} else {
			p.became(t, Now{Phase: module.Stopped, Cause: CauseChanged, Off: true})
			if !p.TakeOver() {
				t.Errorf("%s with %q: no takeover", c.version, c.sum)
			}
		}
		if !p.Stop(WhyQuit, plenty) {
			t.Errorf("%s with %q: it still runs", c.version, c.sum)
		}
		if !p.Close() {
			t.Error("it doesn't close")
		}
	}
}

func TestAFileThatIsNotThere(t *testing.T) {
	p := New(Options{Path: filepath.Join(t.TempDir(), "gone.exe"), Version: "v0.4.0", SHA256: strings.Repeat("0", 64), Logf: t.Logf})
	p.Start()
	p.became(t, Now{Phase: module.Stopped, Cause: CauseMissing, Off: true})
	p.Stop(WhyQuit, plenty)
}

func TestAStopEndsTheReadingOfTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(path, make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := 0
	o := Options{Path: path, Version: "v0.4.0"}
	if _, not := o.holds(func() bool { asked++; return asked == 3 }); not == nil || not.err != errDropped || asked != 3 {
		t.Errorf("%v, after %d blocks", not, asked)
	}
}

func TestANameWithoutAFolderIsNotLookedUpElsewhere(t *testing.T) {
	var started string
	o := Options{Path: "process.go", Version: devVersion}.filled()
	o.start = func(c child.Options) (*process, error) {
		started = c.Program
		return nil, fs.ErrNotExist
	}
	held, not := o.holds(never)
	if not != nil {
		t.Fatal(not)
	}
	defer held.Close()
	o.launch(held)
	here, err := filepath.Abs("process.go")
	if err != nil || started != here {
		t.Errorf("started %q, %v", started, err)
	}
}

func TestARealProgramThatNeverAnswersIsEnded(t *testing.T) {
	path, sum := self(t)
	clock := newHandClock()
	var mu sync.Mutex
	var ended []error
	o := Options{Path: path, SHA256: sum, Version: "v0.4.0", Clock: clock, Args: []string{"deaf"}, Logf: t.Logf}
	o.start = func(c child.Options) (*process, error) {
		proc, err := startChild(c)
		if err != nil {
			return nil, err
		}
		exit := proc.exit
		proc.exit = func() error {
			err := exit()
			mu.Lock()
			defer mu.Unlock()
			ended = append(ended, err)
			return err
		}
		return proc, nil
	}
	p := New(o)
	p.Start()
	for i, wait := range restartAfter {
		clock.passes(t, 15*time.Second)
		p.became(t, Now{Phase: module.Stopped, Cause: CauseNoHello})
		mu.Lock()
		if len(ended) != i+1 || ended[i] == nil {
			t.Errorf("ended: %v", ended)
		}
		mu.Unlock()
		clock.passes(t, wait)
	}
	clock.passes(t, 15*time.Second)
	p.became(t, Now{Phase: module.Stopped, Cause: CauseNoHello, Off: true})
	if p.TakeOver() {
		t.Error("an old engine may take over")
	}
	p.Again()
	p.became(t, Now{Phase: module.Starting, Cause: CauseNoHello})
	stopped := make(chan bool, 1)
	go func() { stopped <- p.Stop(WhyQuit, 24*time.Hour) }()
	until(t, "it stops", func() bool {
		clock.advance(time.Second)
		return len(stopped) > 0
	})
	if !<-stopped {
		t.Error("it still runs")
	}
}

func TestWhyAProgramWasNotStarted(t *testing.T) {
	for err, want := range map[error]Cause{
		&fs.PathError{Op: "open", Err: fs.ErrNotExist}: CauseMissing,
		errors.New("something else"):                   CauseNotStarted,
	} {
		if got := whyNot(err); got.cause != want || !errors.Is(got.err, err) {
			t.Errorf("%v: %v", err, got.cause)
		}
	}
	causes := []Cause{CauseMissing, CauseChanged, CauseRefused}
	for _, c := range []Cause{CauseMissing, CauseChanged, CauseRefused, CauseNotStarted, CauseNoHello, CauseBadHello, CauseOtherCopy, CauseProtocol, CauseEnded, CauseHung} {
		if c.nothingRan() != slices.Contains(causes, c) {
			t.Errorf("%s: %v", c, c.nothingRan())
		}
	}
}
