// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"errors"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

// wrote is one report written to the fake DisplayPad.
type wrote struct {
	data bool // on the data collection; else a command
	r    []byte
	at   time.Time
}

// fakePad is a Transport that records every report and answers as the
// captures of our DisplayPad show (docs/DISPLAYPAD.md): every
// command with the same bytes, and an image with 21 00 ff ff once its last
// data report is in.
type fakePad struct {
	mu      sync.Mutex
	log     []wrote
	in      chan []byte
	open    bool
	opens   int
	left    int  // data reports still to come for the image announced
	silent  bool // answers nothing at all
	noTake  bool // echoes commands but never takes an image
	lost    bool
	readErr error
}

func newFakePad() *fakePad { return &fakePad{in: make(chan []byte, 4096)} }

var errFakeClosed = errors.New("fake: closed")

func (f *fakePad) Open() (Transport, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.open = true
	f.opens++
	f.left, f.lost = 0, false
	// What was queued for the last open is gone with its handle.
	for len(f.in) > 0 {
		<-f.in
	}
	return f, nil
}

func (f *fakePad) WriteCommand(r []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.open {
		return errFakeClosed
	}
	f.log = append(f.log, wrote{r: append([]byte(nil), r...), at: time.Now()})
	switch {
	case r[0] == 0x21 && r[3] == 0x00:
		f.left = keyImageLen / DataLen
	case r[0] == 0x21 && r[3] == 0x01:
		f.left = panelLen / DataLen
	}
	if f.silent {
		f.lost = true
		return nil
	}
	f.in <- append([]byte(nil), r...)
	return nil
}

func (f *fakePad) WriteData(r []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.open {
		return errFakeClosed
	}
	f.log = append(f.log, wrote{data: true, r: append([]byte(nil), r...), at: time.Now()})
	if f.left > 0 {
		f.left--
		if f.left == 0 {
			if f.silent || f.noTake {
				f.lost = true
			} else {
				f.in <- command(0x21, 0x00, 0xff, 0xff)
			}
		}
	}
	return nil
}

func (f *fakePad) Read(timeout time.Duration) ([]byte, error) {
	f.mu.Lock()
	open, rerr := f.open, f.readErr
	f.mu.Unlock()
	if !open {
		return nil, errFakeClosed
	}
	if rerr != nil {
		return nil, rerr
	}
	select {
	case r := <-f.in:
		return r, nil
	default:
	}
	f.mu.Lock()
	lost := f.lost
	f.lost = false
	f.mu.Unlock()
	if lost {
		return nil, ErrTimeout
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case r := <-f.in:
		return r, nil
	case <-t.C:
		return nil, ErrTimeout
	}
}

func (f *fakePad) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.open = false
	return nil
}

// press queues a key report with the keys down.
func (f *fakePad) press(keys ...int) {
	r := make([]byte, CommandLen)
	r[0] = keyReport
	for _, k := range keys {
		if k < 7 {
			r[lowByte] |= 0x02 << k
		} else {
			r[highByte] |= 0x01 << (k - 7)
		}
	}
	f.in <- r
}

func (f *fakePad) set(fn func(f *fakePad)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *fakePad) writes() []wrote {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]wrote(nil), f.log...)
}

func (f *fakePad) isOpen() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.open
}

// fakeRunner records what the loop asks of the step runner.
type fakeRunner struct {
	mu   sync.Mutex
	done []string
}

func (r *fakeRunner) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.done = append(r.done, s)
}

func (r *fakeRunner) Tap(steps []action.Step, what string) {
	if run, ok := steps[0].(action.Run); ok {
		r.add("tap " + run.Program + " at " + what)
		return
	}
	r.add("tap at " + what)
}
func (r *fakeRunner) HoldDown(c action.Chord, what string) { r.add("down at " + what) }
func (r *fakeRunner) HoldUp(c action.Chord, what string)   { r.add("up at " + what) }

func (r *fakeRunner) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.done...)
}

func (f *fakePad) openCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.opens
}
