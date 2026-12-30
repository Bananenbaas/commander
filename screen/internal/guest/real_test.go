// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/child"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	realEnv   = "COMMANDER_DEVICES_EXE"
	presses   = 10_000
	pressPace = 5200 * time.Microsecond
)

func realProgram(t *testing.T) Options {
	t.Helper()
	path := os.Getenv(realEnv)
	if path == "" {
		t.Skipf("%s has no path", realEnv)
	}
	return Options{Path: path, SHA256: sumOf(t, path), Version: "v0.4.0", Families: []string{"razer"}, Logf: t.Logf}
}

func TestTheRealProgramSaysHelloPingsAndStops(t *testing.T) {
	p := New(realProgram(t))
	p.Start()
	p.became(t, Now{Phase: module.Running})
	for range 3 {
		if got, err := p.ask("ping", Use{}, Nothing{}, 0); err != nil || got != (Alive{}) {
			t.Errorf("%+v, %v", got, err)
		}
	}
	if err := p.Sleep(); codeOf(err) != CodeNotAllowed {
		t.Errorf("sleep, which this version doesn't have: %v", err)
	}
	began := time.Now()
	if !p.Stop(WhyQuit, plenty) {
		t.Fatal("it still runs")
	}
	if took := time.Since(began); took > stopWait {
		t.Errorf("it stopped after %v", took)
	}
}

func TestTheRealProgramIsKilledInTheMiddle(t *testing.T) {
	o := realProgram(t)
	o.args = []string{"--echo"}
	released := make(chan time.Time, 10)
	o.Release = func(Unit, string) { released <- time.Now() }
	var down atomic.Int32
	o.Press = func(_ Use, p Press) {
		if p.Down {
			down.Add(1)
		} else {
			down.Add(-1)
		}
	}
	p := New(o)
	var mu sync.Mutex
	var procs []*process
	p.o.start = func(c child.Options) (*process, error) {
		proc, err := startChild(c)
		mu.Lock()
		defer mu.Unlock()
		procs = append(procs, proc)
		return proc, err
	}
	p.Start()
	p.became(t, Now{Phase: module.Running})
	c := p.current()
	p.keys.event(c, Event{Name: "found", Use: Use{Unit: "u1"}, Data: Found{}})
	p.keys.take(Use{"u1", 1})
	p.keys.units["u1"].ready = true
	for range 21 {
		if _, err := p.ask("ping", Use{}, Nothing{}, 0); err != nil {
			t.Fatal(err)
		}
	}
	until(t, "a key is down", func() bool { return down.Load() == 1 })
	mu.Lock()
	first := procs[0]
	mu.Unlock()
	killed := time.Now()
	first.end(plenty)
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
	if !p.Stop(WhyUpdate, plenty) {
		t.Error("it still runs")
	}
}

func TestTheDelayOfAPressFromTheRealProgram(t *testing.T) {
	o := realProgram(t)
	proc, err := startChild(child.Options{Program: o.Path, Args: []string{"--echo"}, Alone: true})
	if err != nil {
		t.Fatal(err)
	}
	arrived := make(chan time.Duration, 1)
	var last Count
	missing := 0
	c := connect(proc.in, proc.out, connOptions{clock: SystemClock{}, logf: t.Logf, event: func(e Event) {
		if _, ok := e.Data.(Press); ok {
			at := sinceStart(t)
			missing += int(e.N - last - 1)
			last = e.N
			arrived <- at
		}
	}})
	if _, err := c.call("hello", Use{}, Hello{Protocol: protocol, Log: LevelInfo, Families: o.Families}, 0); err != nil {
		t.Fatal(err)
	}
	var took []time.Duration
	next := time.Now()
	for range presses {
		time.Sleep(time.Until(next))
		next = time.Now().Add(pressPace)
		began := sinceStart(t)
		_, answer := c.send("ping", Use{}, Nothing{}, 0)
		select {
		case at := <-arrived:
			took = append(took, at-began)
		case <-time.After(time.Second):
			t.Fatalf("press %d did not come", len(took)+1)
		}
		if _, err := answer(); err != nil {
			t.Fatal(err)
		}
	}
	if !proc.end(plenty) {
		t.Error("it still runs")
	}
	c.wait()
	proc.free()
	slices.Sort(took)
	part := func(percent int) time.Duration { return took[len(took)*percent/100-1] }
	t.Logf("%d presses there and back: 50%% within %v, 95%% within %v, 99%% within %v, the slowest %v, %d missing",
		len(took), part(50), part(95), part(99), took[len(took)-1], missing)
	if missing > 0 {
		t.Errorf("%d presses are missing", missing)
	}
}
