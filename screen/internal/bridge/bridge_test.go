// SPDX-License-Identifier: GPL-2.0-or-later

package bridge

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func echoHandler(ctx context.Context, call string, args json.RawMessage) (any, error) {
	switch call {
	case "double":
		var a struct{ N int }
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, err
		}
		return map[string]int{"n": a.N * 2}, nil
	case "panic":
		panic("boom")
	case "fail":
		return nil, errors.New("nope")
	case "slow":
		time.Sleep(10 * time.Millisecond)
		var a struct{ N int }
		_ = json.Unmarshal(args, &a)
		return map[string]int{"n": a.N}, nil
	}
	return nil, fmt.Errorf("unknown call %q", call)
}

func start(t *testing.T, events <-chan Message) (*Client, <-chan error, net.Conn) {
	return startWith(t, echoHandler, events)
}

func startWith(t *testing.T, h Handler, events <-chan Message) (*Client, <-chan error, net.Conn) {
	t.Helper()
	a, b := net.Pipe()
	errc := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { errc <- Serve(ctx, a, h, events) }()
	c := NewClient(b)
	t.Cleanup(func() { cancel(); c.Close() })
	return c, errc, b
}

func TestCallAndAnswer(t *testing.T) {
	c, _, _ := start(t, nil)
	got, err := c.Call(context.Background(), "double", map[string]int{"n": 1})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"n":2}` {
		t.Fatalf("got %s", got)
	}
}

func TestCallError(t *testing.T) {
	c, _, _ := start(t, nil)
	_, err := c.Call(context.Background(), "fail", nil)
	if err == nil || err.Error() != "nope" {
		t.Fatalf("err = %v", err)
	}
}

func TestEventsArrive(t *testing.T) {
	ev := make(chan Message, 2)
	c, _, _ := start(t, ev)
	ev <- Message{Event: "one", Data: json.RawMessage(`1`)}
	ev <- Message{Event: "two"}
	for _, want := range []string{"one", "two"} {
		select {
		case m := <-c.Events():
			if m.Event != want {
				t.Fatalf("event %q, want %q", m.Event, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no event")
		}
	}
}

func TestConcurrentCalls(t *testing.T) {
	c, _, _ := start(t, nil)
	var wg sync.WaitGroup
	for i := 0; i < MaxCalls; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := c.Call(context.Background(), "slow", map[string]int{"n": i})
			if err != nil {
				t.Errorf("call %d: %v", i, err)
				return
			}
			if want := fmt.Sprintf(`{"n":%d}`, i); string(got) != want {
				t.Errorf("call %d: got %s, want %s", i, got, want)
			}
		}()
	}
	wg.Wait()
}

func TestBadLineIsAnsweredAndServingGoesOn(t *testing.T) {
	raw := startRaw(t)
	r := bufio.NewReader(raw)
	go raw.Write([]byte("not json\n"))
	line, err := r.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	var m Message
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatal(err)
	}
	if m.ID != 0 || !strings.Contains(m.Error, "bad message") {
		t.Fatalf("got %+v", m)
	}
	go raw.Write([]byte(`{"id":7,"call":"double","args":{"n":4}}` + "\n"))
	line, err = r.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	m = Message{}
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatal(err)
	}
	if m.ID != 7 || string(m.Result) != `{"n":8}` {
		t.Fatalf("got %+v", m)
	}
}

func TestUnknownShapeIsRefused(t *testing.T) {
	raw := startRaw(t)
	r := bufio.NewReader(raw)
	go raw.Write([]byte(`{"id":99,"result":1}` + "\n"))
	line, err := r.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	var m Message
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatal(err)
	}
	if m.Error == "" {
		t.Fatalf("expected an error answer, got %+v", m)
	}
	go raw.Write([]byte(`{"id":1,"call":"double","args":{"n":1}}` + "\n"))
	line, err = r.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	m = Message{}
	if err := json.Unmarshal([]byte(line), &m); err != nil || m.ID != 1 || m.Error != "" {
		t.Fatalf("got %+v, %v", m, err)
	}
}

func TestLongLineEndsTheConnection(t *testing.T) {
	entered := make(chan struct{}, 1)
	h := func(ctx context.Context, call string, args json.RawMessage) (any, error) {
		entered <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	c, errc, raw := startWith(t, h, nil)
	pending := make(chan error, 1)
	go func() {
		_, err := c.Call(context.Background(), "block", nil)
		pending <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("call never reached the handler")
	}
	go func() {
		raw.Write([]byte(strings.Repeat("x", MaxLine+10) + "\n"))
	}()
	select {
	case err := <-errc:
		if err == nil {
			t.Fatal("Serve returned nil, want an error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not end")
	}
	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("client Done not closed")
	}
	select {
	case err := <-pending:
		if err == nil {
			t.Fatal("pending call returned no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pending call not released")
	}
	if _, err := c.Call(context.Background(), "double", nil); err == nil {
		t.Fatal("call on ended connection succeeded")
	}
}

func TestAnAnswerThatIsTooLongLeavesTheConnection(t *testing.T) {
	h := func(ctx context.Context, call string, args json.RawMessage) (any, error) {
		if call == "large" {
			return strings.Repeat("x", MaxLine), nil
		}
		return echoHandler(ctx, call, args)
	}
	c, _, _ := startWith(t, h, nil)
	if _, err := c.Call(context.Background(), "large", nil); err == nil || !strings.Contains(err.Error(), ErrLineTooLong.Error()) {
		t.Errorf("a large answer: %v, want %v", err, ErrLineTooLong)
	}
	if got, err := c.Call(context.Background(), "double", map[string]int{"n": 1}); err != nil || string(got) != `{"n":2}` {
		t.Errorf("the next call: %s, %v", got, err)
	}
}

type noWrites struct{ net.Conn }

func (noWrites) Write([]byte) (int, error) { return 0, errors.New("no room") }

func TestAnAnswerThatCannotBeSentEndsTheConnection(t *testing.T) {
	a, b := net.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- Serve(context.Background(), noWrites{a}, echoHandler, nil) }()
	c := NewClient(b)
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := c.Call(ctx, "double", map[string]int{"n": 1}); !errors.Is(err, ErrClosed) {
		t.Errorf("the call: %v, want %v", err, ErrClosed)
	}
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("Serve ends with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("Serve goes on")
	}
}

func TestAnEventThatIsTooLongLeavesTheConnection(t *testing.T) {
	ev := make(chan Message, 2)
	c, _, _ := start(t, ev)
	long, err := json.Marshal(strings.Repeat("x", MaxLine))
	if err != nil {
		t.Fatal(err)
	}
	ev <- Message{Event: "large", Data: long}
	ev <- Message{Event: "next"}
	select {
	case m := <-c.Events():
		if m.Event != "next" {
			t.Errorf("event %q, want the one after the large one", m.Event)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no event after the large one")
	}
	if got, err := c.Call(context.Background(), "double", map[string]int{"n": 1}); err != nil || string(got) != `{"n":2}` {
		t.Errorf("the next call: %s, %v", got, err)
	}
}

func TestTextTakesItsOwnLengthOnTheConnection(t *testing.T) {
	signs := strings.Repeat("<&>", MaxLine/4)
	ev := make(chan Message, 1)
	h := func(ctx context.Context, call string, args json.RawMessage) (any, error) {
		var back string
		if err := json.Unmarshal(args, &back); err != nil {
			return nil, err
		}
		return back, nil
	}
	c, _, _ := startWith(t, h, ev)
	raw, err := c.Call(context.Background(), "echo", signs)
	if err != nil {
		t.Fatalf("%d signs there and back: %v", len(signs), err)
	}
	data, err := Encode(signs)
	if err != nil {
		t.Fatal(err)
	}
	ev <- Message{Event: "signs", Data: data}
	select {
	case m := <-c.Events():
		for what, line := range map[string]json.RawMessage{"answer": raw, "event": m.Data} {
			var got string
			if err := json.Unmarshal(line, &got); err != nil || got != signs {
				t.Errorf("the %s has %d signs, %v; want %d", what, len(got), err, len(signs))
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the event did not come")
	}
}

func TestEverythingStaysOnOneLine(t *testing.T) {
	for name, v := range map[string]any{
		"a text": "one\ntwo\r\u2028three", "JSON on more lines": json.RawMessage("{\n\"a\":\r\n1}"),
		"a message": Message{Event: "x\n", Data: json.RawMessage("[\n1,\n\"</script>\"\n]")},
	} {
		line, err := Encode(v)
		if err != nil || strings.ContainsAny(string(line), "\r\n") || !json.Valid(line) {
			t.Errorf("%s: %q, %v", name, line, err)
		}
	}
}

func TestCallAfterCloseFails(t *testing.T) {
	c, _, _ := start(t, nil)
	c.Close()
	if _, err := c.Call(context.Background(), "double", nil); err == nil {
		t.Fatal("expected an error")
	}
	select {
	case <-c.Done():
	default:
		t.Fatal("Done not closed")
	}
	if _, ok := <-c.Events(); ok {
		t.Fatal("Events not closed")
	}
}

type slowConn struct {
	writing, written, closed, read chan struct{}
	once                           sync.Once
}

func (c *slowConn) Read([]byte) (int, error) {
	<-c.closed
	close(c.read)
	return 0, io.ErrClosedPipe
}

func (c *slowConn) Write(p []byte) (int, error) {
	close(c.writing)
	<-c.written
	return len(p), nil
}

func (c *slowConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func TestCtxEndIsTheReasonWhenTheConnClosesToo(t *testing.T) {
	for i := range 40 {
		c := &slowConn{writing: make(chan struct{}), written: make(chan struct{}), closed: make(chan struct{}), read: make(chan struct{})}
		ctx, cancel := context.WithCancel(context.Background())
		events := make(chan Message, 1)
		events <- Message{Event: "tick"}
		errc := make(chan error, 1)
		go func() { errc <- Serve(ctx, c, echoHandler, events) }()
		<-c.writing
		cancel()
		<-c.read
		time.Sleep(time.Millisecond)
		close(c.written)
		if err := <-errc; !errors.Is(err, context.Canceled) {
			t.Fatalf("time %d: err = %v", i, err)
		}
	}
}
func TestCtxEndStopsServe(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() { errc <- Serve(ctx, a, echoHandler, nil) }()
	cancel()
	select {
	case err := <-errc:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not stop")
	}
	b.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := b.Read(make([]byte, 1)); err == nil {
		t.Fatal("conn not closed")
	}
}

func startRaw(t *testing.T) net.Conn {
	t.Helper()
	a, b := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	go Serve(ctx, a, echoHandler, nil)
	t.Cleanup(func() { cancel(); b.Close() })
	return b
}

func TestHandlerPanicIsAnswered(t *testing.T) {
	c, _, _ := start(t, nil)
	_, err := c.Call(context.Background(), "panic", nil)
	if err == nil || !strings.Contains(err.Error(), "internal error: boom") {
		t.Fatalf("err = %v", err)
	}
	got, err := c.Call(context.Background(), "double", map[string]int{"n": 3})
	if err != nil || string(got) != `{"n":6}` {
		t.Fatalf("got %s, %v", got, err)
	}
}

func TestUndrainedEventsDoNotStallCalls(t *testing.T) {
	ev := make(chan Message)
	c, _, _ := start(t, ev)
	for i := 0; i < 200; i++ {
		select {
		case ev <- Message{Event: fmt.Sprintf("e%d", i)}:
		case <-time.After(2 * time.Second):
			t.Fatalf("event %d not taken: reader stalled", i)
		}
	}
	time.Sleep(100 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	got, err := c.Call(ctx, "double", map[string]int{"n": 1})
	if err != nil || string(got) != `{"n":2}` {
		t.Fatalf("got %s, %v", got, err)
	}
	closed := make(chan struct{})
	go func() { c.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close did not return")
	}
	var last string
	n := 0
	for m := range c.Events() {
		last = m.Event
		n++
	}
	if last != "e199" || n > 64 {
		t.Fatalf("last = %q, queued = %d", last, n)
	}
}

func TestCtxEndStopsServeWithBlockedWrite(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	ctx, cancel := context.WithCancel(context.Background())
	ev := make(chan Message)
	errc := make(chan error, 1)
	go func() { errc <- Serve(ctx, a, echoHandler, ev) }()
	for blocked := false; !blocked; {
		select {
		case ev <- Message{Event: "x"}:
		case <-time.After(200 * time.Millisecond):
			blocked = true
		}
	}
	cancel()
	select {
	case <-errc:
	case <-time.After(time.Second):
		t.Fatal("Serve did not stop with a blocked write")
	}
}

func TestCallsAreCapped(t *testing.T) {
	entered := make(chan struct{}, MaxCalls)
	release := make(chan struct{})
	h := func(ctx context.Context, call string, args json.RawMessage) (any, error) {
		entered <- struct{}{}
		<-release
		return map[string]int{"n": 1}, nil
	}
	c, _, _ := startWith(t, h, nil)
	var wg sync.WaitGroup
	for i := 0; i < MaxCalls; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Call(context.Background(), "hold", nil); err != nil {
				t.Errorf("held call: %v", err)
			}
		}()
	}
	for i := 0; i < MaxCalls; i++ {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("calls did not reach the handler")
		}
	}
	_, err := c.Call(context.Background(), "hold", nil)
	if err == nil || err.Error() != "busy" {
		t.Fatalf("err = %v, want busy", err)
	}
	close(release)
	wg.Wait()
	if _, err := c.Call(context.Background(), "hold", nil); err != nil {
		t.Fatalf("after release: %v", err)
	}
}

func TestServeWaitsForItsHandlers(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan struct{})
	var returned atomic.Bool
	h := func(ctx context.Context, call string, args json.RawMessage) (any, error) {
		close(entered)
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond)
		returned.Store(true)
		return nil, nil
	}
	errc := make(chan error, 1)
	go func() { errc <- Serve(ctx, a, h, nil) }()
	go b.Write([]byte(`{"id":1,"call":"hold"}` + "\n"))
	<-entered
	cancel()
	<-errc
	if !returned.Load() {
		t.Fatal("Serve returned while its handler was running")
	}
}

func TestACallMayComeWhileAnAnswerIsStillBeingWritten(t *testing.T) {
	a, b := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	entered := make(chan struct{}, MaxCalls+1)
	release := make(chan struct{})
	h := func(ctx context.Context, call string, args json.RawMessage) (any, error) {
		entered <- struct{}{}
		<-release
		return nil, nil
	}
	go Serve(ctx, a, h, nil)
	t.Cleanup(func() { cancel(); b.Close(); close(release) })
	call := func(id int) { fmt.Fprintf(b, "{\"id\":%d,\"call\":\"hold\"}\n", id) }
	wait := func(what string) {
		t.Helper()
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal(what)
		}
	}
	for i := range MaxCalls {
		call(i + 1)
		wait("a call did not reach the handler")
	}
	release <- struct{}{}
	if _, err := b.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	call(MaxCalls + 1)
	wait("the call after an answer found no free place")
}
