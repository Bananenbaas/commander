// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/child"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	pretendEnv = "COMMANDER_PRETEND_EXE"
	presses    = 10_000
	pressPace  = 5200 * time.Microsecond
)

func pretendProgram(t *testing.T) Options {
	t.Helper()
	path := os.Getenv(pretendEnv)
	if path == "" {
		t.Skipf("%s has no path", pretendEnv)
	}
	return Options{Path: path, SHA256: sumOf(t, path), Version: "v0.4.0", Families: []string{"razer"}, Logf: t.Logf}
}

type echoing struct {
	proc *process

	mu    sync.Mutex
	out   []byte
	fresh []byte
	first bool
	ready bool
	pings []bool
	mine  []bool
}

const mineWithin = 999 * time.Millisecond

func (e *echoing) isMine() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	mine := e.mine[0]
	e.mine = e.mine[1:]
	return mine
}

var (
	numberOf = regexp.MustCompile(`"n":(\d+)`)
	idOf     = regexp.MustCompile(`"id":(\d+)`)
)

func (e *echoing) Read(into []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for len(e.out) == 0 {
		e.mu.Unlock()
		some := make([]byte, 4096)
		n, err := e.proc.out.Read(some)
		e.mu.Lock()
		if err != nil {
			return 0, err
		}
		e.takes(some[:n])
	}
	n := copy(into, e.out)
	e.out = e.out[n:]
	return n, nil
}

func (e *echoing) takes(some []byte) {
	if !e.first {
		e.first = true
		e.out = append(e.out, some...)
		e.out = append(e.out, foundLine("u1", "echo")+"\n"...)
		return
	}
	e.ready = e.ready || len(e.fresh) > 0
	e.out, e.fresh = append(e.out, e.fresh...), nil
	for range bytes.Count(some, []byte(`"event":"press"`)) {
		if e.ready {
			e.mine = append(e.mine, e.pings[0])
		}
		e.pings = e.pings[1:]
	}
	e.out = append(e.out, numberOf.ReplaceAllFunc(some, func(n []byte) []byte {
		old, _ := strconv.Atoi(string(n[len(`"n":`):]))
		return fmt.Appendf(nil, `"n":%d`, old+2)
	})...)
}

func (e *echoing) Write(line []byte) (int, error) {
	if !bytes.Contains(line, []byte(`"call":"use"`)) {
		if bytes.Contains(line, []byte(`"call":"ping"`)) {
			e.mu.Lock()
			e.pings = append(e.pings, bytes.Contains(line, []byte(`"within":999,`)))
			e.mu.Unlock()
		}
		return e.proc.in.Write(line)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.fresh = fmt.Appendf(nil, "{%s,\"result\":{}}\n%s\n", idOf.Find(line), statusLine("u1", 1, 2, StateReady))
	return len(line), nil
}

func (e *echoing) Close() error { return e.proc.in.Close() }

func echo(t *testing.T, o Options, started func(*echoing)) *Program {
	t.Helper()
	o.Args = []string{"--echo"}
	o.start = func(c child.Options) (*process, error) {
		proc, err := startChild(c)
		if err != nil {
			return nil, err
		}
		e, fake := &echoing{proc: proc}, *proc
		started(e)
		fake.in, fake.out = e, io.Reader(e)
		return &fake, nil
	}
	found := make(chan bool, 10)
	o.Event = func(e Event) { found <- e.Name == EventFound }
	p := New(o)
	p.Start()
	for !<-found {
	}
	used := make(chan error, 1)
	go func() { _, err := p.Use(Place{1, "u1"}, nil); used <- err }()
	for waits := true; waits; {
		p.ask("ping", Use{}, Nothing{}, 0)
		select {
		case err := <-used:
			if err != nil {
				t.Fatal(err)
			}
			waits = false
		case <-time.After(time.Millisecond):
		}
	}
	return p
}

func TestThePretendProgramSaysHelloPingsAndStops(t *testing.T) {
	p := New(pretendProgram(t))
	p.Start()
	p.became(t, Now{Phase: module.Running})
	for range 3 {
		if got, err := p.ask("ping", Use{}, Nothing{}, 0); err != nil || got != (Alive{}) {
			t.Errorf("%+v, %v", got, err)
		}
	}
	if err := p.Sleep(); err != nil {
		t.Errorf("sleep without devices: %v", err)
	}
	if err := p.Wake(); err != nil {
		t.Errorf("wake without devices: %v", err)
	}
	began := time.Now()
	if !p.Stop(WhyQuit, plenty) || !p.Close() {
		t.Fatal("it still runs")
	}
	took := time.Since(began)
	if took > stopWait {
		t.Errorf("it stopped after %v", took)
	}
	t.Logf("stopped after %v", took)
}

func TestThePretendProgramIsKilledInTheMiddle(t *testing.T) {
	o := pretendProgram(t)
	released := make(chan time.Time, 10)
	pressed := make(chan bool, 1000)
	o.Release = func(Unit, string) { released <- time.Now() }
	o.Press = func(_ Use, p Press) { pressed <- p.Down }
	var mu sync.Mutex
	var procs []*process
	p := echo(t, o, func(e *echoing) {
		mu.Lock()
		defer mu.Unlock()
		procs = append(procs, e.proc)
	})
	for down := false; !down; {
		if _, err := p.ask("ping", Use{}, Nothing{}, 0); err != nil {
			t.Fatal(err)
		}
		select {
		case down = <-pressed:
		case <-time.After(plenty):
			t.Fatal("no press")
		}
		for len(pressed) > 0 {
			down = <-pressed
		}
	}
	for len(released) > 0 {
		<-released
	}
	mu.Lock()
	first := procs[0]
	mu.Unlock()
	killed := time.Now()
	first.end(0)
	select {
	case at := <-released:
		t.Logf("the keys were let go %v after the kill began", at.Sub(killed))
	case <-time.After(plenty):
		t.Fatal("the keys stayed down")
	}
	p.became(t, Now{Phase: module.Stopped, Cause: CauseEnded})
	if p.TakeOver() {
		t.Error("an old engine may take over")
	}
	p.became(t, Now{Phase: module.Running})
	if !p.Stop(WhyUpdate, plenty) || !p.Close() {
		t.Error("it still runs")
	}
}

func TestTheDelayOfAPressFromThePretendProgram(t *testing.T) {
	o := pretendProgram(t)
	arrived := make(chan time.Duration, 1000)
	var e *echoing
	o.Press = func(Use, Press) {
		if at := sinceStart(t); e.isMine() {
			arrived <- at
		}
	}
	lost := make(chan string, 1000)
	o.Release = func(_ Unit, why string) { lost <- why }
	p := echo(t, o, func(started *echoing) { e = started })
	time.Sleep(time.Second)

	for len(lost) > 0 {
		<-lost
	}
	var took []time.Duration
	next := time.Now()
	for range presses {
		time.Sleep(time.Until(next))
		next = time.Now().Add(pressPace)
		answer := make(chan error, 1)
		began := sinceStart(t)
		go func() { _, err := p.ask("ping", Use{}, Nothing{}, mineWithin); answer <- err }()
		select {
		case at := <-arrived:
			took = append(took, at-began)
		case <-time.After(time.Second):
			t.Fatalf("press %d did not come", len(took)+1)
		}
		if err := <-answer; err != nil {
			t.Fatal(err)
		}
	}
	missing := len(lost)
	if !p.Stop(WhyQuit, plenty) || !p.Close() {
		t.Error("it still runs")
	}
	slices.Sort(took)
	part := func(percent int) time.Duration { return took[len(took)*percent/100-1] }
	t.Logf("%d presses there and back: 50%% within %v, 95%% within %v, 99%% within %v, the slowest %v, %d gaps",
		len(took), part(50), part(95), part(99), took[len(took)-1], missing)
	if missing > 0 {
		t.Errorf("%d times the keys were let go", missing)
	}
}

type pretending struct {
	*testing.T
	p      *Program
	in     io.Writer
	events chan Event
	blamed chan string
}

func pretend(t *testing.T, names ...string) *pretending {
	t.Helper()
	o := pretendProgram(t)
	o.Args = names
	w := &pretending{T: t, events: make(chan Event, 1000), blamed: make(chan string, 10)}
	o.Event = func(e Event) { w.events <- e }
	o.Blamed = func(usb string) { w.blamed <- usb }
	o.start = func(c child.Options) (*process, error) {
		proc, err := startChild(c)
		if err == nil {
			w.in = proc.in
		}
		return proc, err
	}
	w.p = New(o)
	w.p.Start()
	w.p.became(t, Now{Phase: module.Running})
	return w
}

func (w *pretending) happens(what string) {
	w.Helper()
	if _, err := io.WriteString(w.in, "pretend "+what+"\n"); err != nil {
		w.Error(err)
	}
	w.asks("devices_changed", Use{}, Nothing{}, "")
}

func (w *pretending) asks(name callName, of Use, args any, want Code) {
	w.Helper()
	if _, err := w.p.ask(name, of, args, 0); codeIn(err) != want || want == "" && err != nil {
		w.Errorf("%s: %v, want %q", name, err, want)
	}
}

func (w *pretending) waits(what string, is func(Event) bool) Event {
	w.Helper()
	for {
		select {
		case e := <-w.events:
			if is(e) {
				return e
			}
		case <-time.After(plenty):
			w.Fatalf("%s: it never came", what)
		}
	}
}

func (w *pretending) uses() *Instance {
	w.Helper()
	found := w.waits("found", func(e Event) bool { return e.Name == EventFound })
	i, err := w.p.Use(found.Place(), nil)
	if err != nil {
		w.Fatal(err)
	}
	w.becomes(i, StateReady, 0)
	return i
}

func (w *pretending) becomes(i *Instance, state State, rev Count) {
	w.Helper()
	until(w.T, fmt.Sprintf("%s with %d", state, rev), func() bool {
		s := i.Status()
		return s.State == state && s.Rev == rev
	})
}

func lit(rev Count) Wanted {
	bright := Percent(80)
	zone := ZoneWanted{ID: "keys", Effect: EffectColor, Colors: []Color{"#ff8800"}, Brightness: &bright}
	return Wanted{Rev: rev, Parts: []PartWanted{LightingWanted{Part: PartLighting, Zones: []ZoneWanted{zone}}}}
}

func (w *pretending) ends() {
	w.Helper()
	began := time.Now()
	if !w.p.Stop(WhyQuit, plenty) || !w.p.Close() {
		w.Fatal("it still runs")
	}
	w.Logf("stopped after %v", time.Since(began))
}

func TestAWholeLifeOfAPretendKeyboard(t *testing.T) {
	w := pretend(t, "keyboard")
	first := w.uses()
	w.asks("apply", first.of, lit(7), "")
	w.becomes(first, StateReady, 7)
	w.asks("apply", first.of, lit(6), CodeBadArgs)

	w.happens("unplugged keyboard")
	w.waits("gone", func(e Event) bool { return e.Name == EventGone && e.Unit == first.of.Unit })
	if !first.Stop(0) || first.Status().State != StateClosed {
		t.Errorf("unplugged, and it is %s", first.Status().State)
	}
	w.happens("plugged_in keyboard")
	second := w.uses()
	if second.of.Unit == first.of.Unit || second.of.Gen <= first.of.Gen {
		t.Errorf("first %+v, then %+v", first.of, second.of)
	}
	w.asks("apply", second.of, lit(1), "")
	w.becomes(second, StateReady, 1)

	if err := w.p.Sleep(); err != nil {
		t.Errorf("sleep: %v", err)
	}
	w.becomes(second, StateOpening, 0)
	if err := w.p.Wake(); err != nil {
		t.Errorf("wake: %v", err)
	}
	w.becomes(second, StateReady, 1)

	if !second.Stop(plenty) {
		t.Error("not let go")
	}
	third, err := w.p.Use(Place{1, second.of.Unit}, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.becomes(third, StateReady, 0)
	w.ends()
	if third.Status().State != StateClosed {
		t.Errorf("after the end it is %s", third.Status().State)
	}
}

func TestAPretendKeyboardThatTheMakerHolds(t *testing.T) {
	w := pretend(t, "keyboard")
	i := w.uses()
	w.happens("maker_software_starts")
	w.becomes(i, StateHeld, 0)
	w.asks("apply", i.of, lit(3), CodeHeld)
	w.happens("maker_software_ends")
	w.becomes(i, StateReady, 3)
	w.ends()
}

func TestAPretendKeyboardThatHangsIsLetGoLater(t *testing.T) {
	w := pretend(t, "keyboard")
	i := w.uses()
	w.happens("hangs keyboard")
	w.p.ask("apply", i.of, lit(1), 0)
	if i.Stop(releaseWait) {
		t.Error("let go, and its thread hangs")
	}
	if got := i.Status().State; got != StateStillStopping {
		t.Errorf("it is %s", got)
	}
	if _, err := io.WriteString(w.in, "pretend goes_on keyboard\n"); err != nil {
		t.Error(err)
	}
	if !i.Stop(plenty) || i.Status().State != StateClosed {
		t.Errorf("not let go after all, it is %s", i.Status().State)
	}
	w.ends()
}
