// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"bytes"
	"errors"
	"sync"
	"time"
)

// errFakeClosed is what a closed Fake gives.
var errFakeClosed = errors.New("hidpp: fake transport closed")

// Fake is a Transport for tests. It records what is written and never
// waits: an empty queue gives ErrTimeout at once.
type Fake struct {
	// Answer gets each report written and returns the input reports that
	// follow it. nil: nothing answers.
	Answer func(request []byte) [][]byte

	mu      sync.Mutex
	queue   [][]byte
	written [][]byte
	writes  int
	fail    map[int]error
	closed  bool
}

// Queue adds input that arrives unasked.
func (f *Fake) Queue(reports ...[]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range reports {
		f.queue = append(f.queue, bytes.Clone(r))
	}
}

// Written returns a copy of every report written, in order.
func (f *Fake) Written() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([][]byte, len(f.written))
	for i, w := range f.written {
		out[i] = bytes.Clone(w)
	}
	return out
}

// FailWrite makes the n-th Write (from 0) return err without writing.
func (f *Fake) FailWrite(n int, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail == nil {
		f.fail = map[int]error{}
	}
	f.fail[n] = err
}

// Closed reports whether Close was called.
func (f *Fake) Closed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

func (f *Fake) Write(report []byte) error {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return errFakeClosed
	}
	n := f.writes
	f.writes++
	if err := f.fail[n]; err != nil {
		f.mu.Unlock()
		return err
	}
	f.written = append(f.written, bytes.Clone(report))
	answer := f.Answer
	f.mu.Unlock()

	if answer == nil {
		return nil
	}
	// Answer runs outside the lock, so a test can see two requests overlap.
	replies := answer(bytes.Clone(report))
	f.Queue(replies...)
	return nil
}

func (f *Fake) Read(time.Duration) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil, errFakeClosed
	}
	if len(f.queue) == 0 {
		return nil, ErrTimeout
	}
	r := f.queue[0]
	f.queue = f.queue[1:]
	return r, nil
}

func (f *Fake) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return errFakeClosed
	}
	f.closed = true
	return nil
}
