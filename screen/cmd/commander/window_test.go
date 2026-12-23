// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/gui"
	"github.com/Bananenbaas/commander/screen/internal/pipe"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

// fakeWindow records what windowCtl does.
type fakeWindow struct {
	mu        sync.Mutex
	connected bool
	runtime   string
	rtErr     error
	startErr  error
	shows     int
	starts    int
	tells     []string
	now       time.Time
}

func (f *fakeWindow) ctl() *windowCtl {
	return &windowCtl{
		connected: func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.connected },
		show:      func() { f.mu.Lock(); f.shows++; f.mu.Unlock() },
		runtime:   func() (string, error) { return f.runtime, f.rtErr },
		start: func() error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.starts++
			return f.startErr
		},
		tell: func(text string) { f.mu.Lock(); f.tells = append(f.tells, text); f.mu.Unlock() },
		now:  func() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.now },
	}
}

func (f *fakeWindow) advance(d time.Duration) {
	f.mu.Lock()
	f.now = f.now.Add(d)
	f.mu.Unlock()
}

func TestWindowOpen(t *testing.T) {
	cases := []struct {
		name      string
		fake      *fakeWindow
		starting  bool
		shows     int
		starts    int
		tellStart string // the start of the one message box, "" for none
	}{
		{name: "connected shows only", fake: &fakeWindow{connected: true, runtime: "120.0"}, shows: 1},
		{name: "connected while a start is under way shows", fake: &fakeWindow{connected: true, runtime: "120.0"}, starting: true, shows: 1},
		{name: "start under way does nothing", fake: &fakeWindow{runtime: "120.0"}, starting: true},
		{name: "runtime error tells, no start", fake: &fakeWindow{rtErr: errors.New("not found")}, tellStart: webviewMissingText},
		{name: "empty runtime tells, no start", fake: &fakeWindow{}, tellStart: webviewMissingText},
		{name: "start error tells", fake: &fakeWindow{runtime: "120.0", startErr: errors.New("access denied")}, starts: 1, tellStart: "Commander's window could not be started: access denied"},
		{name: "normal starts", fake: &fakeWindow{runtime: "120.0"}, starts: 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := c.fake
			f.now = time.Unix(1000, 0)
			w := f.ctl()
			if c.starting {
				w.starting, w.startedAt = true, f.now
			}
			w.open()
			if f.shows != c.shows || f.starts != c.starts {
				t.Errorf("shows %d, starts %d; want %d, %d", f.shows, f.starts, c.shows, c.starts)
			}
			switch {
			case c.tellStart == "" && len(f.tells) != 0:
				t.Errorf("told %q, want nothing", f.tells)
			case c.tellStart != "" && (len(f.tells) != 1 || !strings.HasPrefix(f.tells[0], c.tellStart)):
				t.Errorf("told %q, want one starting with %q", f.tells, c.tellStart)
			}
		})
	}
}

func TestWindowMissingText(t *testing.T) {
	want := "Commander's window needs the Microsoft Edge WebView2 Runtime, which is not installed. " +
		"Download it from https://developer.microsoft.com/microsoft-edge/webview2/ and open Commander again."
	if webviewMissingText != want {
		t.Errorf("webviewMissingText = %q, want %q", webviewMissingText, want)
	}
	if notRunningText != "Commander is not running. Start Commander first." {
		t.Errorf("notRunningText = %q", notRunningText)
	}
}

func TestWindowOpenStartsOnce(t *testing.T) {
	f := fakeWindow{runtime: "120.0", now: time.Unix(1000, 0)}
	w := f.ctl()
	w.open()
	f.advance(startWait - time.Second)
	w.open() // within 15 s and not connected: still starting
	if f.starts != 1 {
		t.Fatalf("starts = %d after two opens within %v, want 1", f.starts, startWait)
	}
	f.advance(2 * time.Second)
	w.open() // the start never connected: try again
	if f.starts != 2 {
		t.Fatalf("starts = %d once %v passed, want 2", f.starts, startWait)
	}
}

func TestWindowOpenAfterConnectAndClose(t *testing.T) {
	f := fakeWindow{runtime: "120.0", now: time.Unix(1000, 0)}
	w := f.ctl()
	w.open()
	// The window connects and is closed again within the 15 s.
	w.attached()
	f.advance(time.Second)
	w.open()
	if f.starts != 2 {
		t.Fatalf("starts = %d, want 2: a window that connected ends the start", f.starts)
	}
}

func TestWindowOpenConcurrent(t *testing.T) {
	f := fakeWindow{runtime: "120.0", now: time.Unix(1000, 0)}
	w := f.ctl()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); w.open() }()
	}
	wg.Wait()
	if f.starts != 1 {
		t.Fatalf("starts = %d after concurrent opens, want 1", f.starts)
	}
}

func TestWindowOpenTellsOnce(t *testing.T) {
	f := fakeWindow{now: time.Unix(1000, 0)}
	release := make(chan struct{})
	told := make(chan struct{}, 8)
	w := f.ctl()
	w.tell = func(string) { told <- struct{}{}; <-release }
	done := make(chan struct{})
	go func() { w.open(); close(done) }()
	<-told
	w.open() // the first message box is still open: nothing more
	close(release)
	<-done
	if n := len(told); n != 0 {
		t.Fatalf("%d more message boxes while one was open, want 0", n)
	}
}

type fakeConn struct {
	closed int
}

func (c *fakeConn) Read([]byte) (int, error)  { return 0, nil }
func (c *fakeConn) Write([]byte) (int, error) { return 0, nil }
func (c *fakeConn) Close() error              { c.closed++; return nil }

func TestWindowConnOneAtATime(t *testing.T) {
	var wc windowConn
	a := &servedConn{ReadWriteCloser: &fakeConn{}, wc: &wc}
	if !wc.take(a) || !wc.connected() {
		t.Fatal("the first connection was not taken")
	}
	if wc.take(&servedConn{ReadWriteCloser: &fakeConn{}, wc: &wc}) {
		t.Fatal("a second connection was taken while one is live")
	}
	a.Close() // the window went away
	if wc.connected() {
		t.Fatal("still connected after the live connection was closed")
	}
	b := &servedConn{ReadWriteCloser: &fakeConn{}, wc: &wc}
	if !wc.take(b) {
		t.Fatal("a new connection was not taken after the first one ended")
	}
	a.Close() // a late second close of the old one changes nothing
	if !wc.connected() {
		t.Fatal("closing the old connection again dropped the new one")
	}
}

func TestWindowConnCloseAll(t *testing.T) {
	var wc windowConn
	inner := &fakeConn{}
	c := &servedConn{ReadWriteCloser: inner, wc: &wc}
	wc.take(c)
	wc.closeAll()
	if inner.closed != 1 || wc.connected() {
		t.Fatalf("closeAll: closed %d times, connected %v", inner.closed, wc.connected())
	}
	if wc.take(&servedConn{ReadWriteCloser: &fakeConn{}, wc: &wc}) {
		t.Fatal("a connection was taken after closeAll")
	}
}

func TestWindowConnLivePID(t *testing.T) {
	var wc windowConn
	if pid := wc.livePID(); pid != 0 {
		t.Fatalf("livePID = %d with no connection, want 0", pid)
	}
	c := &servedConn{ReadWriteCloser: &fakeConn{}, wc: &wc, pid: 4242}
	wc.take(c)
	if pid := wc.livePID(); pid != 4242 {
		t.Fatalf("livePID = %d, want 4242", pid)
	}
	c.Close()
	if pid := wc.livePID(); pid != 0 {
		t.Fatalf("livePID = %d after the close, want 0", pid)
	}
}

func TestWebviewRepairTextHasLink(t *testing.T) {
	if !strings.Contains(webviewRepairText, "https://developer.microsoft.com/microsoft-edge/webview2/") {
		t.Errorf("webviewRepairText = %q, want the download link", webviewRepairText)
	}
}

func TestOpenFailedText(t *testing.T) {
	withBoxLog(t, true)
	pipeErr := fmt.Errorf("gui: connecting to Commander: %w", pipe.ErrNotOurs)
	text := openFailedMessage(pipeErr)
	if want := "Commander's window could not be opened. The reason is in the log."; text != want {
		t.Errorf("pipe failure: %q, want %q", text, want)
	}
	wvErr := fmt.Errorf("gui: %w", &gui.WebView2Error{Err: errors.New("WebView2 has no view")})
	text = openFailedMessage(wvErr)
	if want := "Commander's window could not be opened. The reason is in the log.\n\n" + webviewRepairText; text != want {
		t.Errorf("WebView2 failure: %q, want %q", text, want)
	}
}

// fakeAudio is a run.Audio that counts its Sessions calls.
type fakeAudio struct {
	run.Audio
	reads int
}

func (a *fakeAudio) Sessions() (run.Session, []run.Session, error) {
	a.reads++
	return run.Session{Name: "Speakers", Level: 30}, []run.Session{{Name: "Discord"}}, nil
}

func TestMixerOf(t *testing.T) {
	if _, _, ok, err := mixerOf(func() run.Audio { return nil }, make(chan struct{}))(); ok || err != nil {
		t.Errorf("no audio: ok %v err %v", ok, err)
	}

	a := &fakeAudio{}
	served := make(chan struct{})
	m := mixerOf(func() run.Audio { return a }, served)
	sys, progs, ok, err := m()
	if !ok || err != nil || sys.Name != "Speakers" || len(progs) != 1 || a.reads != 1 {
		t.Errorf("running: %v %v %v %v reads %d", sys, progs, ok, err, a.reads)
	}

	// Once Serve has returned the audio is closed: it is not read again.
	close(served)
	if _, _, ok, err := m(); ok || err != nil || a.reads != 1 {
		t.Errorf("after Serve: ok %v err %v reads %d", ok, err, a.reads)
	}
}

func TestRefusalLogKeepsToOneLineAMinute(t *testing.T) {
	var lines []string
	logf := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	var r refusalLog
	t0 := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	r.note(t0, "evil.exe", 10, logf)
	r.note(t0.Add(time.Second), "evil.exe", 11, logf)
	r.note(t0.Add(59*time.Second), "evil.exe", 12, logf)
	r.note(t0.Add(61*time.Second), "other.exe", 13, logf)
	r.note(t0.Add(3*time.Minute), "evil.exe", 14, logf)
	want := []string{
		"a window connection was refused: \"evil.exe\" (process 10) is not a window Commander started",
		"a window connection was refused: \"other.exe\" (process 13) is not a window Commander started; 2 more were refused since the last line",
		"a window connection was refused: \"evil.exe\" (process 14) is not a window Commander started",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("lines =\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

// TestWindowSaysTheFailedAdvice: the KB7's page in the window gives the
// advice of the balloon for a failed KB7 in the same words.
func TestWindowSaysTheFailedAdvice(t *testing.T) {
	status, _, body := gui.Resource(gui.AppOrigin + "/app.js")
	if status != 200 || !strings.Contains(string(body), `"`+failedAdvice+`"`) {
		t.Errorf("app.js does not say %q", failedAdvice)
	}
}
