// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"bytes"
	"errors"
	"sync"
	"time"
)

var errFakeClosed = errors.New("hidpp: fake transport closed")

type Fake struct {
	Answer func(request []byte) [][]byte

	mu      sync.Mutex
	queue   [][]byte
	written [][]byte
	writes  int
	fail    map[int]error
	closed  bool
}

func (f *Fake) Queue(reports ...[]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range reports {
		f.queue = append(f.queue, bytes.Clone(r))
	}
}

func (f *Fake) Written() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([][]byte, len(f.written))
	for i, w := range f.written {
		out[i] = bytes.Clone(w)
	}
	return out
}

func (f *Fake) FailWrite(n int, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail == nil {
		f.fail = map[int]error{}
	}
	f.fail[n] = err
}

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
