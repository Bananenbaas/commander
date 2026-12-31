// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"bytes"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func long(b ...byte) []byte {
	r := make([]byte, LongLen)
	copy(r, b)
	return r
}

func short(b ...byte) []byte {
	r := make([]byte, ShortLen)
	copy(r, b)
	return r
}

func answering(reply func(req []byte) [][]byte) (*Device, *Fake) {
	f := &Fake{Answer: reply}
	d := New(f, 1)
	d.Wait = 20 * time.Millisecond
	return d, f
}

func TestRequestBytes(t *testing.T) {
	d, f := answering(func(req []byte) [][]byte { return [][]byte{long(0x11, 0x01, 0x08, 0x5a)} })
	if _, err := d.Request(8, 5, 0x00, 0x01, 0x00, 0xe0); err != nil {
		t.Fatal(err)
	}
	w := f.Written()
	if len(w) != 1 {
		t.Fatalf("%d reports written, want 1", len(w))
	}
	if want := long(0x11, 0x01, 0x08, 0x5a, 0x00, 0x01, 0x00, 0xe0); !bytes.Equal(w[0], want) {
		t.Fatalf("written % x, want % x", w[0], want)
	}
}

func TestRequestReturnsTheParameters(t *testing.T) {
	answer := long(0x11, 0x01, 0x08, 0x5a)
	for i := range 16 {
		answer[4+i] = byte(i + 1)
	}
	d, _ := answering(func(req []byte) [][]byte { return [][]byte{answer} })
	got, err := d.Request(8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, answer[4:]) {
		t.Fatalf("got % x, want % x", got, answer[4:])
	}
}

func TestRequestSkipsOtherTraffic(t *testing.T) {
	answer := long(0x11, 0x01, 0x08, 0x5a, 0x42)
	d, _ := answering(func(req []byte) [][]byte {
		return [][]byte{
			long(0x11, 0x01, 0x08, 0x55, 0x99),
			long(0x11, 0x02, 0x08, 0x5a, 0x99),
			long(0x11, 0x01, 0x08, 0x00, 0x99),
			short(0x10, 0x01, 0x41, 0x0c, 0x99),
			answer,
		}
	})
	got, err := d.Request(8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != 0x42 {
		t.Fatalf("got % x, want the answer", got)
	}
}

func TestRequestDropsATooShortReport(t *testing.T) {
	d, _ := answering(func(req []byte) [][]byte {
		return [][]byte{{0x11, 0x01}, long(0x11, 0x01, 0x08, 0x5a, 0x07)}
	})
	got, err := d.Request(8, 5)
	if err != nil || got[0] != 0x07 {
		t.Fatalf("got % x, %v", got, err)
	}
}

func TestRequestReadsAwayWhatWasQueued(t *testing.T) {
	d, f := answering(func(req []byte) [][]byte { return [][]byte{long(0x11, 0x01, 0x08, 0x5a, 0x02)} })
	f.Queue(long(0x11, 0x01, 0x08, 0x5a, 0x01))
	got, err := d.Request(8, 5)
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != 0x02 {
		t.Fatalf("got % x, want the answer given after the write", got)
	}
}

func TestRequestError20(t *testing.T) {
	d, _ := answering(func(req []byte) [][]byte { return [][]byte{long(0x11, 0x01, 0xff, 0x08, 0x5a, 0x02)} })
	_, err := d.Request(8, 5)
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want *Error", err)
	}
	if *e != (Error{Feature: 8, Function: 5, Code: 2}) {
		t.Fatalf("err = %+v", *e)
	}
}

func TestRequestError10(t *testing.T) {
	d, _ := answering(func(req []byte) [][]byte { return [][]byte{{0x10, 0x01, 0x8f, 0x00, 0x1a, 0x09, 0x00}} })
	_, err := d.Request(0, 1, 0, 0, 0xaa)
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want *Error", err)
	}
	if *e != (Error{Legacy: true, Feature: 0, Function: 1, Code: 9}) {
		t.Fatalf("err = %+v", *e)
	}
	if e.Error() == "" {
		t.Fatal("empty error text")
	}
}

func TestRequestTimesOut(t *testing.T) {
	d, _ := answering(nil)
	if _, err := d.Request(8, 5); !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
}

func TestRequestsGoOutOneAtATime(t *testing.T) {
	m := NewFakeMouse()
	d := m.Device()
	f := m.Transports()[0]
	inner := f.Answer
	var running, overlaps atomic.Int32
	f.Answer = func(req []byte) [][]byte {
		if running.Add(1) > 1 {
			overlaps.Add(1)
		}
		time.Sleep(2 * time.Millisecond)
		running.Add(-1)
		return inner(req)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := d.Ping(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := overlaps.Load(); n != 0 {
		t.Fatalf("%d requests overlapped", n)
	}
}

func TestRequestTimesOutUnderEndlessTraffic(t *testing.T) {
	d := New(chatter{}, 1)
	d.Wait = 20 * time.Millisecond
	start := time.Now()
	if _, err := d.Request(8, 5); !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("the wait was not kept")
	}
}

type chatter struct{}

func (chatter) Write([]byte) error { return nil }
func (chatter) Close() error       { return nil }
func (chatter) Read(timeout time.Duration) ([]byte, error) {
	if timeout == 0 {
		return nil, ErrTimeout
	}
	time.Sleep(time.Millisecond)
	return long(0x11, 0x01, 0x08, 0x55), nil
}

func TestRequestRefusesTooManyParameters(t *testing.T) {
	d, f := answering(nil)
	if _, err := d.Request(8, 5, make([]byte, 17)...); err == nil {
		t.Fatal("17 parameters accepted")
	}
	if len(f.Written()) != 0 {
		t.Fatal("a report was written")
	}
}

func TestRequestWriteError(t *testing.T) {
	d, f := answering(nil)
	boom := errors.New("boom")
	f.FailWrite(0, boom)
	if _, err := d.Request(8, 5); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want it to wrap boom", err)
	}
	if len(f.Written()) != 0 {
		t.Fatal("the failed write was recorded as written")
	}
}

func TestRequestReadError(t *testing.T) {
	boom := errors.New("gone")
	d := New(failingRead{boom}, 1)
	if _, err := d.Request(8, 5); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want it to wrap the read error", err)
	}
}

type failingRead struct{ err error }

func (f failingRead) Write([]byte) error                 { return nil }
func (f failingRead) Close() error                       { return nil }
func (f failingRead) Read(time.Duration) ([]byte, error) { return nil, f.err }

func TestShortAnswerIsFilled(t *testing.T) {
	d, _ := answering(func(req []byte) [][]byte { return [][]byte{{0x10, 0x01, 0x08, 0x2a, 0x01, 0x00, 0x00}} })
	got, err := d.Request(8, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 16 || got[0] != 0x01 {
		t.Fatalf("got % x, want 16 bytes starting 01", got)
	}
}

func TestCloseClosesTheTransport(t *testing.T) {
	d, f := answering(nil)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if !f.Closed() {
		t.Fatal("transport not closed")
	}
}

func TestAskGivesOnlyWhatCameIn(t *testing.T) {
	for _, n := range []int{ShortLen, LongLen} {
		f := &Fake{Answer: func(req []byte) [][]byte { return [][]byte{append(bytes.Clone(req[:4]), make([]byte, n-4)...)} }}
		d := New(f, MouseIndex)
		if got, err := d.Ask(8, 5); err != nil || len(got) != n-4 {
			t.Errorf("a report of %d bytes: %d bytes, %v", n, len(got), err)
		}
		if got, err := d.Request(8, 5); err != nil || len(got) != 16 {
			t.Errorf("a report of %d bytes: Request gave %d bytes, %v", n, len(got), err)
		}
	}
}
