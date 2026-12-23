// SPDX-License-Identifier: GPL-2.0-or-later

package battery

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// source is a fake device: it answers with level and err and counts the
// reads.
type source struct {
	mu    sync.Mutex
	level Level
	err   error
	reads int
}

func (s *source) read() (Level, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads++
	return s.level, s.err
}

func (s *source) set(level Level, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.level, s.err = level, err
}

func (s *source) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reads
}

func newReader(src *source) (*Reader, *[][]State) {
	var changes [][]State
	r := &Reader{
		Devices:  []Device{{ID: "g703", Name: "G703", Read: src.read}},
		OnChange: func(s []State) { changes = append(changes, s) },
	}
	return r, &changes
}

var t0 = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

func TestStatesBeforeAnyRead(t *testing.T) {
	r, _ := newReader(&source{})
	s := r.States()
	if len(s) != 1 || s[0].ID != "g703" || s[0].Name != "G703" || s[0].Level.Known() || s[0].Seen {
		t.Fatalf("states before a read: %+v", s)
	}
}

// The first poll reads at once; after that a device is read again only
// once Every has passed since its last read.
func TestPollEveryFiveMinutes(t *testing.T) {
	src := &source{level: Level{Percent: 95}}
	r, changes := newReader(src)
	r.Poll(t0, false)
	if src.count() != 1 {
		t.Fatalf("%d reads at the start, want 1", src.count())
	}
	for _, d := range []time.Duration{time.Second, time.Minute, 4*time.Minute + 59*time.Second} {
		r.Poll(t0.Add(d), false)
	}
	if src.count() != 1 {
		t.Fatalf("%d reads within 5 minutes, want 1", src.count())
	}
	r.Poll(t0.Add(5*time.Minute), false)
	if src.count() != 2 {
		t.Fatalf("%d reads after 5 minutes, want 2", src.count())
	}
	r.Poll(t0.Add(9*time.Minute), false)
	if src.count() != 2 {
		t.Fatalf("%d reads 4 minutes after the second, want 2", src.count())
	}
	r.Poll(t0.Add(10*time.Minute), false)
	if src.count() != 3 {
		t.Fatalf("%d reads after 10 minutes, want 3", src.count())
	}
	// The same level each time: OnChange only once.
	if len(*changes) != 1 {
		t.Fatalf("%d changes, want 1", len(*changes))
	}
	s := (*changes)[0][0]
	if s.Level != (Level{Percent: 95}) || !s.Seen {
		t.Fatalf("state %+v", s)
	}
}

// A device change asks for a read of every device, due or not; the clock
// of the next read starts again from it.
func TestPollAll(t *testing.T) {
	src := &source{level: Level{Percent: 60}}
	r, _ := newReader(src)
	r.Poll(t0, false)
	r.Poll(t0.Add(time.Minute), true)
	if src.count() != 2 {
		t.Fatalf("%d reads, want 2", src.count())
	}
	r.Poll(t0.Add(5*time.Minute), false)
	if src.count() != 2 {
		t.Fatalf("read 4 minutes after the read for the change")
	}
	r.Poll(t0.Add(6*time.Minute), false)
	if src.count() != 3 {
		t.Fatalf("%d reads, want 3", src.count())
	}
}

func TestNext(t *testing.T) {
	src := &source{level: Level{Percent: 60}}
	r, _ := newReader(src)
	r.mu.Lock()
	r.init()
	if got := r.next(t0); !got.Equal(t0) {
		t.Errorf("next before any read %v, want now", got)
	}
	r.mu.Unlock()
	r.Poll(t0, false)
	r.mu.Lock()
	defer r.mu.Unlock()
	if got := r.next(t0.Add(time.Minute)); !got.Equal(t0.Add(Every)) {
		t.Errorf("next %v, want %v", got, t0.Add(Every))
	}
}

// While G HUB runs the source sends nothing and says so: the level is not
// known, and the next read waits the 5 minutes as any other.
func TestPollSkippedWhileOwnSoftwareRuns(t *testing.T) {
	src := &source{level: Level{Percent: 80}}
	r, changes := newReader(src)
	r.Poll(t0, false)
	src.set(Level{Percent: 80}, fmt.Errorf("mouse: %w", ErrSkipped))
	r.Poll(t0.Add(5*time.Minute), false)
	s := r.States()[0]
	if s.Level.Known() || !s.Seen {
		t.Fatalf("state while skipped %+v, want not known and seen", s)
	}
	if len(*changes) != 2 {
		t.Fatalf("%d changes, want 2", len(*changes))
	}
	r.Poll(t0.Add(6*time.Minute), false)
	if src.count() != 2 {
		t.Fatalf("%d reads, want 2: a skipped read counts as a read", src.count())
	}
	src.set(Level{Percent: 75, Charging: true}, nil)
	r.Poll(t0.Add(10*time.Minute), false)
	if s := r.States()[0]; s.Level != (Level{Percent: 75, Charging: true}) {
		t.Fatalf("after G HUB closed: %+v", s)
	}
}

func TestPollNotConnected(t *testing.T) {
	src := &source{err: ErrNotConnected}
	r, changes := newReader(src)
	r.Poll(t0, false)
	if s := r.States()[0]; s.Seen || s.Level.Known() {
		t.Fatalf("state %+v", s)
	}
	if len(*changes) != 0 {
		t.Fatalf("a change without a level")
	}
	src.set(Level{Percent: 40}, nil)
	r.Poll(t0.Add(Every), false)
	src.set(Level{}, ErrNotConnected)
	r.Poll(t0.Add(2*Every), false)
	if s := r.States()[0]; !s.Seen || s.Level.Known() {
		t.Fatalf("after the device went: %+v", s)
	}
}

func TestPollOtherErrorAndUnbelievableLevel(t *testing.T) {
	var lines []string
	src := &source{level: Level{Percent: 140}}
	r, _ := newReader(src)
	r.Logf = func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }
	r.Poll(t0, false)
	if s := r.States()[0]; s.Level.Known() || s.Seen {
		t.Fatalf("level 140 taken: %+v", s)
	}
	src.set(Level{}, errors.New("no answer"))
	r.Poll(t0.Add(Every), false)
	if s := r.States()[0]; s.Level.Known() {
		t.Fatalf("level after an error: %+v", s)
	}
	if len(lines) != 2 {
		t.Fatalf("log %q, want two lines", lines)
	}
}

// Run reads at once, and again for Changed.
func TestRun(t *testing.T) {
	src := &source{level: Level{Percent: 50}}
	got := make(chan []State, 4)
	r := &Reader{
		Devices:  []Device{{ID: "g703", Name: "G703", Read: src.read}},
		OnChange: func(s []State) { got <- s },
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	select {
	case s := <-got:
		if s[0].Level.Percent != 50 {
			t.Fatalf("first read %+v", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no read at the start")
	}
	src.set(Level{Percent: 45}, nil)
	r.Changed()
	select {
	case s := <-got:
		if s[0].Level.Percent != 45 {
			t.Fatalf("read after Changed %+v", s)
		}
	case <-time.After(settle + 5*time.Second):
		t.Fatal("no read after Changed")
	}
	cancel()
	<-done
}

// TestLevelText: the one place that words a level, for the tooltips and the
// line of a device's page.
func TestLevelText(t *testing.T) {
	cases := []struct {
		level Level
		want  string
	}{
		{Level{Percent: 95}, "95%"},
		{Level{Percent: 95, Charging: true}, "95%, charging"},
		{Level{Percent: 0}, "0%"},
		{Unknown, ""},
		{Level{Percent: -1, Charging: true}, ""},
	}
	for _, c := range cases {
		if got := LevelText(c.level); got != c.want {
			t.Errorf("LevelText(%+v) = %q, want %q", c.level, got, c.want)
		}
	}
}

func TestIconTip(t *testing.T) {
	cases := []struct {
		level Level
		want  string
	}{
		{Level{Percent: 95}, "G703 battery: 95%"},
		{Level{Percent: 95, Charging: true}, "G703 battery: 95%, charging"},
		{Unknown, "G703 battery: unknown"},
		{Level{Percent: -1, Charging: true}, "G703 battery: unknown"},
		{Level{Percent: 0}, "G703 battery: 0%"},
	}
	for _, c := range cases {
		if got := IconTip("G703", c.level); got != c.want {
			t.Errorf("IconTip(%+v) = %q, want %q", c.level, got, c.want)
		}
	}
}

func TestTipPart(t *testing.T) {
	cases := []struct {
		states []State
		want   string
	}{
		{nil, ""},
		{[]State{{Name: "G703", Level: Unknown}}, ""},
		{[]State{{Name: "G703", Level: Level{Percent: 95}}}, " · G703 95%"},
		{[]State{{Name: "G703", Level: Level{Percent: 95, Charging: true}}}, " · G703 95%, charging"},
		{[]State{{Name: "G703", Level: Level{Percent: 20}}, {Name: "M2", Level: Unknown}, {Name: "M3", Level: Level{Percent: 5}}},
			" · G703 20% · M3 5%"},
	}
	for _, c := range cases {
		if got := TipPart(c.states); got != c.want {
			t.Errorf("TipPart(%+v) = %q, want %q", c.states, got, c.want)
		}
	}
}

// SetDevices: a device taken away is no longer read and its level is gone;
// put back, it is read again at the next poll, and a device that stays
// keeps what is known of it.
func TestSetDevices(t *testing.T) {
	src := &source{level: Level{Percent: 80}}
	r, changes := newReader(src)
	r.Poll(t0, false)
	if s := r.States(); len(s) != 1 || s[0].Level.Percent != 80 || !s[0].Seen {
		t.Fatalf("states after the read: %+v", s)
	}
	devices := r.Devices
	n := len(*changes)

	r.SetDevices(devices)
	if len(*changes) != n || r.States()[0].Level.Percent != 80 {
		t.Fatalf("the same devices changed something: %+v", r.States())
	}

	r.SetDevices(nil)
	if len(r.States()) != 0 || len(*changes) != n+1 || len((*changes)[n]) != 0 {
		t.Fatalf("after taking the device away: states %+v, changes %+v", r.States(), (*changes)[n:])
	}
	r.Poll(t0.Add(Every), true)
	if src.count() != 1 {
		t.Fatalf("a device taken away was read: %d reads", src.count())
	}

	r.SetDevices(devices)
	if s := r.States(); len(s) != 1 || s[0].Level.Known() || s[0].Seen {
		t.Fatalf("put back, before a read: %+v", s)
	}
	// Not due by the clock of its earlier read: it counts as never read.
	r.Poll(t0.Add(Every+time.Second), false)
	if src.count() != 2 || r.States()[0].Level.Percent != 80 {
		t.Fatalf("put back: %d reads, states %+v", src.count(), r.States())
	}
}

// While a level is not known the device is read again after Retry, not
// after Every: a device that slept at a read is back soon after it wakes.
func TestRetryWhileNotKnown(t *testing.T) {
	src := &source{err: ErrNotConnected}
	r, _ := newReader(src)
	r.Poll(t0, false)
	r.Poll(t0.Add(Retry-time.Second), false)
	if src.count() != 1 {
		t.Fatalf("%d reads before Retry passed, want 1", src.count())
	}
	r.mu.Lock()
	if got := r.next(t0.Add(time.Second)); !got.Equal(t0.Add(Retry)) {
		t.Errorf("next while not known %v, want %v", got, t0.Add(Retry))
	}
	r.mu.Unlock()
	src.set(Level{Percent: 95}, nil)
	r.Poll(t0.Add(Retry), false)
	if src.count() != 2 || r.States()[0].Level != (Level{Percent: 95}) {
		t.Fatalf("after Retry: %d reads, state %+v", src.count(), r.States()[0])
	}
	// Known again: back to Every.
	r.Poll(t0.Add(2*Retry), false)
	if src.count() != 2 {
		t.Fatalf("%d reads Retry after a level was read, want 2", src.count())
	}
}

// A level read elsewhere counts as a read of the reader's own: the state,
// one change, a line in the log, and the next read Every later.
func TestReport(t *testing.T) {
	src := &source{err: ErrNotConnected}
	var report func(Level)
	var changes [][]State
	var lines []string
	r := &Reader{
		Devices:  []Device{{ID: "g703", Name: "G703", Read: src.read, Listen: func(f func(Level)) { report = f }}},
		OnChange: func(s []State) { changes = append(changes, s) },
		Logf:     func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) },
	}
	r.Poll(t0, false)
	if report == nil {
		t.Fatal("the device was not given the function to report with")
	}
	report(Level{Percent: 95})
	report(Level{Percent: 95})
	report(Level{Percent: -1})
	report(Level{Percent: 101})
	r.Report("other", Level{Percent: 50})
	s := r.States()[0]
	if s.Level != (Level{Percent: 95}) || !s.Seen {
		t.Fatalf("state after a report %+v", s)
	}
	if len(changes) != 1 {
		t.Fatalf("%d changes, want 1", len(changes))
	}
	if want := []string{"battery of the G703: 95%"}; !slicesEqual(lines, want) {
		t.Fatalf("log %q, want %q", lines, want)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.every("g703") != Every {
		t.Error("still read every Retry after a report")
	}
}

// The log says when a level that was known is no longer known, once.
func TestLogSaysTheLevelWentAway(t *testing.T) {
	src := &source{level: Level{Percent: 95}}
	var lines []string
	r := &Reader{
		Devices: []Device{{ID: "g703", Name: "G703", Read: src.read}},
		Logf:    func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) },
	}
	r.Poll(t0, false)
	src.set(Unknown, ErrNotConnected)
	r.Poll(t0.Add(Every), false)
	r.Poll(t0.Add(Every+Retry), false)
	src.set(Level{Percent: 94}, nil)
	r.Poll(t0.Add(Every+2*Retry), false)
	want := []string{"battery of the G703: 95%", "battery of the G703: not known", "battery of the G703: 94%"}
	if !slicesEqual(lines, want) {
		t.Fatalf("log %q, want %q", lines, want)
	}
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
