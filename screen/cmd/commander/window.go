// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"io"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/gui"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

const startWait = 15 * time.Second

const (
	webviewMissingText = "Commander's window needs the Microsoft Edge WebView2 Runtime, which is not installed. " +
		"Download it from https://developer.microsoft.com/microsoft-edge/webview2/ and open Commander again."
	startFailedText   = "Commander's window could not be started: "
	openFailedText    = "Commander's window could not be opened."
	webviewRepairText = "If this keeps happening, install the Microsoft Edge WebView2 Runtime again from " +
		"https://developer.microsoft.com/microsoft-edge/webview2/ and open Commander again."
	notRunningText = "Commander is not running. Start Commander first."
)

func openFailedMessage(err error) string {
	text := errorBoxText(openFailedText, err)
	var wv *gui.WebView2Error
	if errors.As(err, &wv) {
		return text + "\n\n" + webviewRepairText
	}
	return text
}

type windowCtl struct {
	connected func() bool
	show      func()
	runtime   func() (string, error)
	start     func() error
	tell      func(text string)
	now       func() time.Time

	mu        sync.Mutex
	starting  bool
	startedAt time.Time
	telling   bool
}

func (w *windowCtl) clock() time.Time {
	if w.now != nil {
		return w.now()
	}
	return time.Now()
}

func (w *windowCtl) open() {
	w.mu.Lock()
	if w.connected() {
		w.starting = false
		w.mu.Unlock()
		w.show()
		return
	}
	if w.telling || (w.starting && w.clock().Sub(w.startedAt) < startWait) {
		w.mu.Unlock()
		return
	}
	w.starting = false
	var text string
	if v, err := w.runtime(); err != nil || v == "" {
		text = webviewMissingText
	} else if err := w.start(); err != nil {
		text = startFailedText + err.Error()
	} else {
		w.starting, w.startedAt = true, w.clock()
	}
	if text == "" {
		w.mu.Unlock()
		return
	}
	w.telling = true
	w.mu.Unlock()
	w.tell(text)
	w.mu.Lock()
	w.telling = false
	w.mu.Unlock()
}

func (w *windowCtl) attached() {
	w.mu.Lock()
	w.starting = false
	w.mu.Unlock()
}

type windowConn struct {
	mu     sync.Mutex
	live   io.Closer
	closed bool
}

func (wc *windowConn) take(c io.Closer) bool {
	wc.mu.Lock()
	defer wc.mu.Unlock()
	if wc.closed || wc.live != nil {
		return false
	}
	wc.live = c
	return true
}

func (wc *windowConn) drop(c io.Closer) {
	wc.mu.Lock()
	if wc.live == c {
		wc.live = nil
	}
	wc.mu.Unlock()
}

func (wc *windowConn) connected() bool {
	wc.mu.Lock()
	defer wc.mu.Unlock()
	return wc.live != nil
}

func (wc *windowConn) livePID() uint32 {
	wc.mu.Lock()
	defer wc.mu.Unlock()
	if sc, ok := wc.live.(*servedConn); ok {
		return sc.pid
	}
	return 0
}

func (wc *windowConn) closeAll() {
	wc.mu.Lock()
	live := wc.live
	wc.closed = true
	wc.mu.Unlock()
	if live != nil {
		live.Close()
	}
}

type servedConn struct {
	io.ReadWriteCloser
	wc   *windowConn
	pid  uint32
	once sync.Once
}

func (s *servedConn) Close() error {
	err := s.ReadWriteCloser.Close()
	s.once.Do(func() { s.wc.drop(s) })
	return err
}

const refuseEvery = time.Minute

type refusalLog struct {
	mu     sync.Mutex
	last   time.Time
	unsaid int
}

func (r *refusalLog) note(now time.Time, name string, pid uint32, logf func(string, ...any)) {
	r.mu.Lock()
	if !r.last.IsZero() && now.Sub(r.last) < refuseEvery {
		r.unsaid++
		r.mu.Unlock()
		return
	}
	unsaid := r.unsaid
	r.last, r.unsaid = now, 0
	r.mu.Unlock()
	if unsaid > 0 {
		logf("a window connection was refused: %q (process %d) is not a window Commander started; %d more were refused since the last line", name, pid, unsaid)
		return
	}
	logf("a window connection was refused: %q (process %d) is not a window Commander started", name, pid)
}

func mixerOf(audio func() run.Audio, served <-chan struct{}) func() (run.Session, []run.Session, bool, error) {
	return func() (run.Session, []run.Session, bool, error) {
		select {
		case <-served:
			return run.Session{}, nil, false, nil
		default:
		}
		a := audio()
		if a == nil {
			return run.Session{}, nil, false, nil
		}
		sys, progs, err := a.Sessions()
		return sys, progs, true, err
	}
}
