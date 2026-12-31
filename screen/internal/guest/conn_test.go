// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type farSide struct {
	t     *testing.T
	lines *lines
	in    *io.PipeReader
	out   *io.PipeWriter
}

func (f *farSide) says(text string) {
	f.t.Helper()
	if _, err := io.WriteString(f.out, text+"\n"); err != nil {
		f.t.Errorf("saying %.80s: %v", text, err)
	}
}

func (f *farSide) hears() string {
	f.t.Helper()
	line, err := f.lines.next()
	if err != nil {
		f.t.Fatalf("nothing came: %v", err)
	}
	if _, wrong := read(line, fromGo); wrong != nil {
		f.t.Errorf("%s: %v", line, wrong)
	}
	return string(line)
}

func (f *farSide) hearsCall() call {
	f.t.Helper()
	text := f.hears()
	m, _ := read([]byte(text), fromGo)
	c, ok := m.(call)
	if !ok {
		f.t.Fatalf("%s is no call", text)
	}
	return c
}

func (f *farSide) hangsUp() { f.in.Close(); f.out.Close() }

type logged struct {
	mu   sync.Mutex
	text []string
}

func (l *logged) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.text = append(l.text, fmt.Sprintf(format, args...))
}

func (l *logged) has(part string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Contains(strings.Join(l.text, "\n"), part)
}

func talking(t *testing.T, o connOptions, f func(t *testing.T, c *conn, far *farSide)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		if o.logf == nil {
			o.logf = t.Logf
		}
		o.clock = SystemClock{}
		here, theirs := io.Pipe()
		there, ours := io.Pipe()
		c := connect(ours, here, o)
		far := &farSide{t: t, lines: newLines(there), in: there, out: theirs}
		f(t, c, far)
		far.hangsUp()
		c.wait()
	})
}

type result struct {
	got any
	err error
	at  time.Duration
}

func calling(c *conn, name callName, of Use, args any) <-chan result {
	out := make(chan result, 1)
	began := time.Now()
	go func() {
		got, err := c.call(name, of, args, 0)
		out <- result{got, err, time.Since(began)}
	}()
	synctest.Wait()
	return out
}

func codeOf(err error) Code {
	var f Fail
	errors.As(err, &f)
	return f.Code
}

var u3, u4 = Use{"u3", 1}, Use{"u4", 1}

func TestAnswersComeInAnyOrder(t *testing.T) {
	talking(t, connOptions{}, func(t *testing.T, c *conn, far *farSide) {
		ping := calling(c, "ping", Use{}, Nothing{})
		first := far.hears()
		down := calling(c, "down", u3, Key{ControlKey, 5})
		second := far.hears()
		if !sameJSON(t, []byte(first), []byte(`{"id":1,"call":"ping","within":1000,"args":{}}`)) {
			t.Error(first)
		}
		if !sameJSON(t, []byte(second), []byte(`{"id":2,"call":"down","unit":"u3","gen":1,"within":100,"args":{"control":"key","index":5}}`)) {
			t.Error(second)
		}
		far.says(`{"id":2,"result":{"down":true}}`)
		far.says(`{"id":1,"result":{"units":3,"critical_ms":7}}`)
		if r := <-down; r.got != (Down{true}) || r.err != nil {
			t.Errorf("down: %+v", r)
		}
		if r := <-ping; r.got != (Alive{3, 7}) || r.err != nil {
			t.Errorf("ping: %+v", r)
		}
	})
}

func TestAnErrorOfTheProgramKeepsItsCode(t *testing.T) {
	talking(t, connOptions{}, func(t *testing.T, c *conn, far *farSide) {
		apply := calling(c, "apply", u3, Wanted{Rev: 1})
		far.hears()
		far.says(`{"id":1,"error":{"code":"held","detail":"razerappengine"}}`)
		if r := <-apply; codeOf(r.err) != CodeHeld {
			t.Errorf("%+v", r)
		}
	})
}

func TestACallWithoutAnAnswerReturnsAndTheLateAnswerDoesNoHarm(t *testing.T) {
	var log logged
	talking(t, connOptions{logf: log.logf}, func(t *testing.T, c *conn, far *farSide) {
		down := calling(c, "down", u3, Key{ControlKey, 5})
		far.hears()
		if r := <-down; !errors.Is(r.err, errLate) || r.at != 100*time.Millisecond {
			t.Errorf("%+v", r)
		}
		far.says(`{"id":1,"result":{"down":true}}`)
		again := calling(c, "down", u3, Key{ControlKey, 5})
		far.hears()
		far.says(`{"id":2,"result":{"down":false}}`)
		if r := <-again; r.got != (Down{false}) {
			t.Errorf("%+v", r)
		}
		if !log.has("call 1 came too late") {
			t.Errorf("the log: %q", log.text)
		}
	})
}

func TestAResultThatDoesNotFitIsAnErrorAndGetsNoAnswer(t *testing.T) {
	talking(t, connOptions{}, func(t *testing.T, c *conn, far *farSide) {
		ping := calling(c, "ping", Use{}, Nothing{})
		far.hears()
		far.says(`{"id":1,"result":{"units":3}}`)
		if r := <-ping; codeOf(r.err) != CodeBadArgs {
			t.Errorf("%+v", r)
		}
		nothingMore(t, c, far)
	})
}

func nothingMore(t *testing.T, c *conn, far *farSide) {
	t.Helper()
	calling(c, "ping", Use{}, Nothing{})
	if got := far.hearsCall(); got.name != "ping" {
		t.Errorf("first came %+v", got)
	}
}

func TestADeviceHasAtMostFourOpenCalls(t *testing.T) {
	talking(t, connOptions{}, func(t *testing.T, c *conn, far *farSide) {
		var open []<-chan result
		for range maxOpenCalls {
			open = append(open, calling(c, "read", u3, Nothing{}))
			far.hears()
		}
		if r := <-calling(c, "read", u3, Nothing{}); codeOf(r.err) != CodeBusy || r.at != 0 {
			t.Errorf("the fifth: %+v", r)
		}
		other := calling(c, "read", u4, Nothing{})
		ping := calling(c, "ping", Use{}, Nothing{})
		if a, b := far.hearsCall(), far.hearsCall(); a.of != u4 || b.name != "ping" {
			t.Errorf("%+v and %+v", a, b)
		}
		far.says(`{"id":2,"result":{}}`)
		if r := <-open[1]; r.err != nil {
			t.Error(r.err)
		}
		calling(c, "read", u3, Nothing{})
		if got := far.hearsCall(); got.of != u3 {
			t.Errorf("%+v", got)
		}
		<-ping
		<-other
		for _, i := range []int{0, 2, 3} {
			<-open[i]
		}
		for range maxOpenCalls {
			calling(c, "read", u3, Nothing{})
			if got := far.hearsCall(); got.name != "read" {
				t.Errorf("after the others were given up: %+v", got)
			}
		}
	})
}

func TestTheEndOfTheProgramEndsEveryCall(t *testing.T) {
	talking(t, connOptions{}, func(t *testing.T, c *conn, far *farSide) {
		save := calling(c, "save", u3, Wanted{Rev: 1})
		far.hears()
		far.hangsUp()
		if r := <-save; !errors.Is(r.err, errEnded) || r.at != 0 {
			t.Errorf("%+v", r)
		}
		if _, err := c.call("ping", Use{}, Nothing{}, 0); !errors.Is(err, errEnded) {
			t.Errorf("a call after the end: %v", err)
		}
	})
}

func TestAProgramThatDoesNotReadHoldsUpNoCall(t *testing.T) {
	talking(t, connOptions{}, func(t *testing.T, c *conn, far *farSide) {
		first := calling(c, "down", u3, Key{ControlKey, 1})
		second := calling(c, "down", u3, Key{ControlKey, 2})
		for _, r := range []result{<-first, <-second} {
			if !errors.Is(r.err, errLate) {
				t.Errorf("%+v", r)
			}
		}
		calling(c, "ping", Use{}, Nothing{})
		if got := far.hearsCall(); got.id != 1 {
			t.Errorf("first the line that was being written, not %+v", got)
		}
		if got := far.hearsCall(); got.name != "ping" {
			t.Errorf("%+v was sent after its time was over", got)
		}
	})
}

func TestTooManyLinesForAProgramThatDoesNotRead(t *testing.T) {
	talking(t, connOptions{}, func(t *testing.T, c *conn, far *farSide) {
		var last result
		for range maxQueue + 2 {
			last = result{}
			r := calling(c, "ping", Use{}, Nothing{})
			select {
			case last = <-r:
			default:
			}
		}
		if codeOf(last.err) != CodeBusy {
			t.Errorf("%+v", last)
		}
	})
}

func TestWhatCannotBeReadIsAnsweredButNeverALineWithAnError(t *testing.T) {
	lost := 0
	talking(t, connOptions{lost: func() { lost++ }}, func(t *testing.T, c *conn, far *farSide) {
		far.says(`not json`)
		if got := far.hears(); !strings.Contains(got, `"bad_args"`) || strings.Contains(got, `"id"`) {
			t.Error(got)
		}
		far.says(`{"id":9,"call":"format_disk","within":1000,"args":{}}`)
		if got := far.hears(); !strings.Contains(got, `"not_allowed"`) || !strings.Contains(got, `"id":9`) {
			t.Error(got)
		}
		far.says(strings.Repeat("a", maxLine+1))
		if got := far.hears(); !strings.Contains(got, `"bad_args"`) {
			t.Error(got)
		}
		for _, text := range []string{
			`{"error":{"code":"bad_args","detail":"a line"}}`,
			`{"id":77,"error":{"code":"held","detail":""}}`,
			`{"id":77,"result":{}}`,
			`{"id":77,"error":"nope"}`,
			`{"id":77,"error":{"code":"tired","detail":""}}`,
		} {
			far.says(text)
		}
		nothingMore(t, c, far)
		if lost != 5 {
			t.Errorf("told %d times that something was lost, want 5", lost)
		}
	})
}

func TestAFloodEndsTheConnection(t *testing.T) {
	talking(t, connOptions{}, func(t *testing.T, c *conn, far *farSide) {
		go io.WriteString(far.out, strings.Repeat("a", 2*maxEnd))
		<-c.ended
		if !errors.Is(c.why(), errFlood) {
			t.Errorf("ended by %v", c.why())
		}
		time.Sleep(time.Second)
		far.says("it goes on, and nobody holds it up")
	})
}

func TestEventsComeInTheirOrder(t *testing.T) {
	var got []Count
	talking(t, connOptions{event: func(e Event) { got = append(got, e.N) }}, func(t *testing.T, c *conn, far *farSide) {
		for n := range 20 {
			far.says(fmt.Sprintf(`{"event":"gone","unit":"u3","n":%d,"data":{}}`, n+1))
		}
		synctest.Wait()
		for i, n := range got {
			if n != Count(i+1) {
				t.Fatalf("%v", got)
			}
		}
		if len(got) != 20 {
			t.Errorf("%d events", len(got))
		}
	})
}

const keepLine = `{"id":%d,"call":"keep","unit":"u3","gen":1,"within":5000,"args":{"name":"a","piece":1,"of":1,"data":"AAEC"}}`

func TestAnswersToTheProgramWaitForTheDisk(t *testing.T) {
	disk := make(chan error)
	keep := func(_ context.Context, of Use, p Piece) error {
		if of != u3 || p.Name != "a" || string(p.Data) != "\x00\x01\x02" {
			t.Errorf("%v %+v", of, p)
		}
		return <-disk
	}
	talking(t, connOptions{keep: keep}, func(t *testing.T, c *conn, far *farSide) {
		for id := range maxOpenCalls + 1 {
			far.says(fmt.Sprintf(keepLine, id+1))
		}
		if got := far.hears(); !strings.Contains(got, `"busy"`) || !strings.Contains(got, `"id":5`) {
			t.Error(got)
		}
		disk <- nil
		if got := far.hears(); !strings.Contains(got, `"result":{}`) {
			t.Error(got)
		}
		disk <- errors.New("the disk is full")
		if got := far.hears(); !strings.Contains(got, `"failed"`) {
			t.Error(got)
		}
		disk <- failure(CodeRefused, "no")
		if got := far.hears(); !strings.Contains(got, `"refused"`) {
			t.Error(got)
		}
		disk <- nil
		far.hears()
		far.says(fmt.Sprintf(keepLine, 9))
		disk <- nil
		if got := far.hears(); !strings.Contains(got, `"id":9`) {
			t.Error(got)
		}
	})
}

func TestTheEndTellsTheOneWhoKeepsToStop(t *testing.T) {
	keep := func(ctx context.Context, _ Use, _ Piece) error {
		<-ctx.Done()
		return ctx.Err()
	}
	talking(t, connOptions{keep: keep}, func(t *testing.T, c *conn, far *farSide) {
		far.says(fmt.Sprintf(keepLine, 1))
	})
}

func TestAKeepThatNobodyDoesIsRefused(t *testing.T) {
	talking(t, connOptions{}, func(t *testing.T, c *conn, far *farSide) {
		far.says(fmt.Sprintf(keepLine, 1))
		if got := far.hears(); !strings.Contains(got, `"not_allowed"`) {
			t.Error(got)
		}
	})
}

func TestTheInputClosesAfterWhatStillWaits(t *testing.T) {
	talking(t, connOptions{}, func(t *testing.T, c *conn, far *farSide) {
		stop := calling(c, "stop", Use{}, Stop{WhyQuit})
		c.closeInput()
		far.hears()
		if _, err := far.lines.next(); err != io.EOF {
			t.Errorf("after the last line: %v", err)
		}
		if _, err := c.call("ping", Use{}, Nothing{}, 0); !errors.Is(err, errEnded) {
			t.Errorf("a call after it closed: %v", err)
		}
		far.says(`{"id":1,"result":{}}`)
		if r := <-stop; r.err != nil {
			t.Error(r.err)
		}
	})
}

func TestAnAnswerThatIsBeingHandledIsNeverCalledLate(t *testing.T) {
	seen := func(answered) { time.Sleep(200 * time.Millisecond) }
	talking(t, connOptions{answer: seen}, func(t *testing.T, c *conn, far *farSide) {
		down := calling(c, "down", u3, Key{ControlKey, 5})
		far.hears()
		far.says(`{"id":1,"result":{"down":true}}`)
		if r := <-down; r.got != (Down{true}) || r.err != nil {
			t.Errorf("%+v", r)
		}
	})
}
