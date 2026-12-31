// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

type busyDevice struct {
	mu   sync.Mutex
	n    int
	gen  Count
	down bool
}

func (d *busyDevice) says(line func(n int) string) {
	d.n++
	fmt.Println(line(d.n))
}

func (d *busyDevice) presses() {
	for {
		d.mu.Lock()
		if d.gen > 0 {
			d.down = !d.down
			d.says(func(n int) string { return pressLine("u1", int(d.gen), n, 5, d.down) })
			if d.n%7 == 0 {
				d.n++
			}
		}
		d.mu.Unlock()
		time.Sleep(200 * time.Microsecond)
	}
}

func (d *busyDevice) hears(c call) (result string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch c.name {
	case "use":
		d.gen = c.of.Gen
		d.says(func(n int) string { return statusLine("u1", int(d.gen), n, StateReady) })
	case "release":
		gen := int(d.gen)
		d.gen = 0
		d.says(func(n int) string { return statusLine("u1", gen, n, StateClosed) })
	case "wake":
		if d.gen > 0 {
			defer d.says(func(n int) string { return statusLine("u1", int(d.gen), n, StateReady) })
		}
	case "save":
		return `{"outcome":"stored"}`
	}
	return "{}"
}

func busyProgram() int {
	d := &busyDevice{n: 1}
	for in := newLines(os.Stdin); ; {
		line, err := in.next()
		if err != nil {
			return 0
		}
		m, _ := read(line, fromGo)
		c, ok := m.(call)
		if !ok {
			continue
		}
		result := ""
		switch c.name {
		case "hello":
			result = `{"protocol":1,"version":"busy","families":[]}`
		case "ping":
			result = `{"units":1,"critical_ms":0}`
		default:
			result = d.hears(c)
		}
		d.mu.Lock()
		fmt.Printf("{\"id\":%d,\"result\":%s}\n", c.id, result)
		if c.name == "hello" {
			fmt.Println(foundLine("u1", "busy"))
			go d.presses()
		}
		d.mu.Unlock()
		if c.name == "stop" {
			return 0
		}
	}
}

func TestManyCallersAtOnceAndARealProgram(t *testing.T) {
	path, sum := self(t)
	keys, order := map[Key]bool{}, 0
	var passed atomic.Int64
	found := make(chan bool, 1000)
	p := New(Options{
		Path: path, SHA256: sum, Version: "v0.4.0", Args: []string{"busy"},
		Press: func(_ Use, p Press) {
			order++
			passed.Add(1)
			keys[Key{p.Control, p.Index}] = p.Down
		},
		Release: func(Unit, string) {
			order++
			clear(keys)
		},
		Event: func(e Event) {
			if e.Name == EventFound {
				found <- true
			}
		},
	})
	p.Start()
	p.became(t, Now{Phase: module.Running})
	<-found
	var all sync.WaitGroup
	began := time.Now()
	goesOn := func() bool {
		took := time.Since(began)
		return took < 300*time.Millisecond || passed.Load() == 0 && took < plenty
	}
	for _, does := range []func(){
		func() {
			i, err := p.Use(Place{1, "u1"}, func(s Status) { p.Now() })
			if err != nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
			i.Stop(0)
			if !i.Stop(plenty) || i.Status().State != StateClosed {
				t.Errorf("not let go: %+v", i.Status())
			}
		},
		func() { p.ask("save", Use{"u1", 1}, Wanted{Rev: 1}, time.Second) },
		func() { p.Sleep(); p.Wake() },
		func() { p.ask("devices_changed", Use{}, Nothing{}, 0) },
	} {
		for range 2 {
			all.Add(1)
			go func() {
				defer all.Done()
				for goesOn() {
					does()
				}
			}()
		}
	}
	all.Wait()
	if !p.Stop(WhyQuit, plenty) || p.Now() != (Now{Phase: module.Stopped}) || !p.Close() {
		t.Fatalf("not stopped: %+v", p.Now())
	}
	for key, down := range keys {
		if down {
			t.Errorf("%v stays down", key)
		}
	}
	if passed.Load() == 0 {
		t.Error("no press got through")
	}
	if p.Use(Place{1, "u1"}, nil); p.Stop(WhyQuit, 0) != true {
		t.Error("after the close a stop says no")
	}
}
