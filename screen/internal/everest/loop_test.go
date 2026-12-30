// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

type fake struct {
	queue     [][]byte
	writes    [][]byte
	when      []time.Time
	misses    int
	missState bool
	side      byte
	closed    bool
}

func (f *fake) Write(r []byte) error {
	f.writes = append(f.writes, slices.Clone(r))
	if len(r) != 65 || r[0] != 0 || !Allowed(r[1:]) {
		panic("unsafe report")
	}
	if r[1] == 0x14 {
		f.when = append(f.when, time.Now())
		if f.misses > 0 {
			f.misses--
			return nil
		}
	}
	b := slices.Clone(r)
	if b[1] == 0x11 {
		if f.missState {
			return nil
		}
		b[5], b[21] = f.side, 1
		noise := make([]byte, 65)
		noise[1] = 1
		wrong := slices.Clone(b)
		wrong[4] = 1
		f.queue = append(f.queue, noise, wrong)
	}
	f.queue = append(f.queue, b)
	return nil
}
func (f *fake) Read(wait time.Duration) ([]byte, error) {
	if len(f.queue) == 0 {
		return nil, device.ErrTimeout
	}
	r := f.queue[0]
	f.queue = f.queue[1:]
	return r, nil
}
func (f *fake) Close() error { f.closed = true; return nil }

func TestWaitWithAPastDeadline(t *testing.T) {
	l := loop{port: &port{io: &fake{}}, askAt: time.Now().Add(-time.Second)}
	requests := make(chan Request, 1)
	requests <- Request{Dock: true}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if l.wait(ctx, requests, nil).Dock {
		t.Fatal("took a save after cancellation")
	}
	if !l.wait(context.Background(), requests, nil).Dock {
		t.Fatal("skipped a waiting save")
	}
}

func TestTransport(t *testing.T) {
	f := &fake{}
	p := port{io: f}
	if err := p.write([]byte{0x13}); err == nil || len(f.writes) > 0 {
		t.Fatal("unsafe write")
	}
	for _, side := range []byte{0, 1, 2, 3, 255} {
		f.side = side
		l := loop{port: &p}
		if err := l.ask(context.Background(), stateCommand()); err != nil || l.status.Dock != sideName(side) || l.status.Numpad != "right" {
			t.Fatalf("side %d: %+v %v", side, l.status, err)
		}
	}
}

func TestPickAndDefault(t *testing.T) {
	sw := gameswitch.New(gameswitch.LeadNone)
	l := newLoop(Deps{Switch: sw})
	l.cfg = &layout.Config{Desktop: &layout.Game{Name: "Home", File: "home.toml"}, Games: []layout.Game{{Name: "Moon", File: "moon.toml", Program: "moon.exe"}}}
	home, moon := &layout.EverestLighting{Effect: "off", Brightness: 75}, &layout.EverestLighting{Effect: "color", Color: "#112233"}
	l.lights = map[string]*layout.EverestLighting{"home.toml": home, "moon.toml": moon}
	if l.selected() != home {
		t.Fatal("wrong default")
	}
	sw.Set(gameswitch.Pick{Name: "Moon"})
	if l.selected() != moon || l.status.Game != "Moon" {
		t.Fatal(l.status)
	}
	delete(l.lights, "moon.toml")
	if l.selected() != home || l.status.Game != "Moon" {
		t.Fatal("wrong fallback")
	}
	delete(l.lights, "home.toml")
	if l.selected() != nil {
		t.Fatal("lighting without a file")
	}
}

func TestPeriodicStateAndReconnect(t *testing.T) {
	f := &fake{}
	l := newLoop(Deps{
		Open:    func() (Transport, error) { return f, nil },
		Running: func([]string) (map[string]bool, error) { return nil, nil },
	})
	defer l.drop()
	l.cfg = &layout.Config{}
	l.lights = map[string]*layout.EverestLighting{"desktop.toml": {Effect: "off", Brightness: 75}}
	ctx := context.Background()
	if !l.tick(ctx) || time.Until(l.askAt) < 4*time.Second {
		t.Fatal(l.status)
	}
	l.askAt = time.Now()
	if l.tick(ctx) || len(f.writes) != 3 {
		t.Fatal(f.writes)
	}
	f.side = 99
	l.askAt = time.Now()
	if !l.tick(ctx) || l.status.Dock != "" {
		t.Fatal(l.status)
	}
	l.drop()
	f.misses = 1
	if !l.tick(ctx) || len(f.when) != 4 {
		t.Fatal(f.when)
	}
}

func TestLooksPerMinuteWithoutAKeyboard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		looks, opens := 0, 0
		l := newLoop(Deps{
			Running: func([]string) (map[string]bool, error) {
				looks++
				return nil, nil
			},
			Open: func() (Transport, error) {
				opens++
				return nil, ErrNotFound
			},
		})
		l.cfg = &layout.Config{}
		ctx := context.Background()
		end := time.Now().Add(time.Minute)
		for time.Now().Before(end) {
			l.tick(ctx)
			l.wait(ctx, nil, nil)
		}
		t.Logf("%d program checks, %d open attempts", looks, opens)
		if looks != 6 || opens != 6 {
			t.Fatal("expected one check and one attempt every ten seconds")
		}
	})
}

func TestStillAwayWhileHeld(t *testing.T) {
	d := newDockLoop(t, nil)
	d.gone = true
	d.second()
	d.held = true
	d.tick(context.Background())
	d.openAt = time.Now()
	d.tick(context.Background())
	if !d.status.Held || time.Until(d.openAt) < 9*time.Second {
		t.Fatalf("held %v, next check in %v", d.status.Held, time.Until(d.openAt))
	}
}

func TestWakeWhileAway(t *testing.T) {
	d := newDockLoop(t, nil)
	d.d.Dir = t.TempDir()
	d.gone = true
	for _, req := range []Request{{Changed: true}, {Resumed: true}, {Reload: true}, {File: "desktop.toml"}, {Dock: true}} {
		d.second()
		d.take(req)
		if !d.openAt.IsZero() {
			t.Errorf("%+v left a delay", req)
		}
	}
	d.second()
	d.cfg.Games = []layout.Game{{Name: "Moon", Program: "moon.exe", File: "moon.toml"}}
	d.d.Switch = gameswitch.New(gameswitch.LeadNone)
	d.d.Switch.Set(gameswitch.Pick{Name: "Moon"})
	d.held = true
	d.tick(context.Background())
	if d.status.Game != "Moon" || d.status.Held || d.status.Connected {
		t.Fatal(d.status)
	}
	d.openAt = time.Now()
	d.tick(context.Background())
	if !d.status.Held || d.status.Connected || d.status.Unanswered {
		t.Fatal(d.status)
	}
	d.held, d.gone = false, false
	d.take(Request{Changed: true})
	d.tick(context.Background())
	if d.status.Held || !d.status.Connected || d.status.Game != "Moon" {
		t.Fatal(d.status)
	}
}

func TestLightingLoop(t *testing.T) {
	dir := t.TempDir()
	f := &fake{side: 2}
	held := false
	l := newLoop(Deps{
		Open: func() (Transport, error) {
			if held {
				t.Fatal("opened while held")
			}
			return f, nil
		},
		Running: func([]string) (map[string]bool, error) { return map[string]bool{procs.BaseCamp[0]: held}, nil },
	})
	l.cfg = &layout.Config{Games: []layout.Game{{File: "moon.toml", Name: "Moon", Program: "moon.exe"}}}
	l.d.Dir = dir
	ctx := context.Background()
	defer l.drop()
	l.tick(ctx)
	if !l.status.Connected || len(f.when) != 0 || l.status.Dock != "left" {
		t.Fatal(l.status)
	}
	light := &layout.EverestLighting{Effect: "color", Color: "#772200", Brightness: 33}
	l.lights = map[string]*layout.EverestLighting{"desktop.toml": light}
	l.tick(ctx)
	l.tick(ctx)
	if len(f.when) != 1 {
		t.Fatal(f.when)
	}
	l.order = []string{"moon.exe"}
	if got := l.selected(); got != light {
		t.Fatal("did not fall back")
	}
	change := make([]byte, 64)
	change[0], change[40] = 1, 128
	l.input(change)
	f.side = 1
	time.Sleep(120 * time.Millisecond)
	l.tick(ctx)
	if len(f.when) != 2 || l.status.Dock != "right" {
		t.Fatalf("parts: %+v %v", l.status, f.when)
	}
	held = true
	l.tick(ctx)
	if !f.closed || !l.status.Held {
		t.Fatal(l.status)
	}
	held = false
	f.misses = 2
	l.tick(ctx)
	if !l.status.Unanswered || len(f.when) != 4 {
		t.Fatalf("retry: %+v %v", l.status, f.when)
	}
	for i := 1; i < len(f.when); i++ {
		if f.when[i].Sub(f.when[i-1]) < 100*time.Millisecond {
			t.Error(f.when)
		}
	}
}
