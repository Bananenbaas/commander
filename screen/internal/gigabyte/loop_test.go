// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

type bench struct {
	t *testing.T
	o *Owner

	now       time.Time
	next      time.Time
	looks     []ZoneLook
	loadErr   error
	absent    bool
	listErr   error
	openErr   error
	failSet   int
	fusion    bool
	hidden    bool
	helper    string
	shown     bool
	winErr    error
	progErr   error
	fusionAt  int
	lookCount int
	devices   []*Fake
	lists     int
	statuses  []Status
	log       []string
}

func newBench(t *testing.T, looks ...ZoneLook) *bench {
	t.Helper()
	b := &bench{t: t, now: time.Unix(1000, 0), looks: looks}
	b.o = NewOwner(Deps{
		Open: func() (Device, error) {
			if b.openErr != nil {
				return nil, b.openErr
			}
			if b.absent {
				return nil, ErrNotFound
			}
			f := &Fake{Answer: ExampleAnswer()}
			if b.failSet > 0 {
				f.SetErr, f.FailSet = errors.New("gone"), b.failSet
			}
			b.devices = append(b.devices, f)
			return f, nil
		},
		Present: func() (bool, error) { b.lists++; return !b.absent && b.listErr == nil, b.listErr },
		Load:    func() ([]ZoneLook, error) { return b.looks, b.loadErr },
		Running: func(names []string) (map[string]bool, error) {
			b.lookCount++
			b.shown = b.fusion || b.fusionAt > 0 && b.lookCount >= b.fusionAt
			running := map[string]bool{}
			for _, name := range names {
				running[name] = name == b.helper || name == procs.RGBFusionApp && (b.shown || b.hidden)
			}
			return running, b.progErr
		},
		Shown: func(names []string) (map[string]bool, error) {
			if len(names) != 1 || names[0] != procs.RGBFusionApp {
				t.Errorf("asked for the windows of %q", names)
			}
			if b.winErr != nil {
				return nil, b.winErr
			}
			return map[string]bool{procs.RGBFusionApp: b.shown}, nil
		},
		Status: func(s Status) { b.statuses = append(b.statuses, s) },
		Logf:   func(f string, a ...any) { b.log = append(b.log, fmt.Sprintf(f, a...)) },
	})
	b.o.sleep = func(time.Duration) {}
	return b
}

func one(t *testing.T, id string, c Color) ZoneLook {
	t.Helper()
	for _, z := range master(t).Zones {
		if z.ID == id {
			return ZoneLook{Zone: z, Look: Look{Effect: EffectColor, Color: c, Brightness: 100, Speed: 3}}
		}
	}
	t.Fatalf("no zone %q", id)
	return ZoneLook{}
}

func (b *bench) event(ev events) {
	b.t.Helper()
	b.next = b.o.step(b.now, ev)
	if !b.next.After(b.now) {
		b.t.Fatalf("the next step is at %v, not after %v", b.next, b.now)
	}
}

func (b *bench) start() { b.t.Helper(); b.event(events{started: true}) }

func (b *bench) run(d time.Duration) {
	b.t.Helper()
	end := b.now.Add(d)
	for !b.next.After(end) {
		b.now = b.next
		b.event(events{})
	}
	b.now = end
}

func (b *bench) save() Outcome {
	b.t.Helper()
	reply := make(chan Outcome, 1)
	b.event(events{saves: []chan Outcome{reply}})
	return <-reply
}

func (b *bench) reports() int {
	n := 0
	for _, f := range b.devices {
		n += len(f.Sent)
	}
	return n
}

func (b *bench) want(devices int, s Status) {
	b.t.Helper()
	if len(b.devices) != devices {
		b.t.Fatalf("opened %d times, want %d\n%s", len(b.devices), devices, strings.Join(b.log, "\n"))
	}
	for i, f := range b.devices {
		if !f.Closed {
			b.t.Errorf("device %d wasn't closed", i)
		}
	}
	if got := b.o.status(); got != s {
		b.t.Fatalf("status %+v, want %+v", got, s)
	}
	if len(b.statuses) > 0 && b.statuses[len(b.statuses)-1] != s {
		b.t.Fatalf("reported %+v, want %+v", b.statuses[len(b.statuses)-1], s)
	}
}

var (
	inUse  = Status{Present: true, Connected: true}
	left   = Status{Present: true, Held: true}
	broken = Status{Present: true, Refusal: device.Refusal{Kind: device.Failed}}
	red    = Color{R: 255}
)

func TestNothingSavedSendsNothing(t *testing.T) {
	b := newBench(t)
	b.start()
	b.event(events{changed: true})
	b.event(events{resumed: true})
	b.event(events{reload: true})
	b.fusion = true
	b.run(10 * time.Second)
	b.fusion = false
	b.run(time.Minute)
	b.absent = true
	b.event(events{changed: true})
	b.run(5 * time.Minute)
	b.absent = false
	b.event(events{changed: true})
	b.run(time.Minute)
	b.want(0, inUse)
}

func TestStartSendsOnlyWhatIsSet(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.start()
	b.want(1, inUse)
	wantSent(t, b.devices[0], "cc 60", "cc 23 08 00000000000000 00 01 5a 00 00 00 ff", "cc 28 08")
	b.run(time.Hour)
	b.want(1, inUse)
	if b.lists != 1 {
		t.Errorf("the devices were listed %d times", b.lists)
	}
	if len(b.statuses) != 1 {
		t.Errorf("reported %+v", b.statuses)
	}
}

func TestSentAgainAfterResume(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.start()
	b.now = b.now.Add(time.Second)
	b.event(events{resumed: true})
	b.want(2, inUse)
}

func TestSentAgainWhenTheControllerComesBack(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.start()
	b.event(events{changed: true})
	b.run(5 * time.Second)
	b.want(1, inUse)

	b.absent = true
	b.event(events{changed: true})
	b.want(1, Status{})
	b.run(time.Minute)
	b.absent = false
	b.event(events{changed: true})
	b.want(2, inUse)
	b.run(time.Minute)
	b.want(2, inUse)
}

func TestTheSecondLookSeesAControllerThatLeavesLate(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.start()
	b.event(events{changed: true})
	b.absent = true
	b.run(1500 * time.Millisecond)
	b.want(1, Status{})
	b.absent = false
	b.run(5 * time.Second)
	b.want(2, inUse)
}

func TestManyDeviceChangesAreFewLists(t *testing.T) {
	b := newBench(t)
	b.start()
	b.lists = 0
	for range 50 {
		b.event(events{changed: true})
		b.run(10 * time.Millisecond)
	}
	b.run(10 * time.Second)
	if b.lists != 3 {
		t.Errorf("listed %d times, want 3", b.lists)
	}
}

func TestNotThereAtTheStart(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.absent = true
	b.start()
	b.want(0, Status{})
	b.run(20 * time.Second)
	b.absent = false
	b.run(time.Minute)
	b.want(1, inUse)
}

func TestNothingWhileRGBFusionRuns(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.fusion = true
	b.start()
	b.event(events{resumed: true})
	b.event(events{changed: true})
	b.event(events{reload: true})
	if out := b.save(); out.Sent || !out.Status.Held {
		t.Errorf("a save answered %+v", out)
	}
	b.run(time.Hour)
	b.want(0, left)

	b.fusion = false
	b.event(events{})
	b.run(2 * time.Second)
	b.want(0, left)
	b.run(2 * time.Second)
	b.want(1, inUse)
	b.run(time.Hour)
	b.want(1, inUse)
}

func TestAShortGapBetweenItsProgramsIsNotTheEnd(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.fusion = true
	b.start()
	b.fusion = false
	b.run(2 * time.Second)
	b.fusion = true
	b.run(2 * time.Second)
	b.fusion = false
	b.run(2 * time.Second)
	b.want(0, left)
	b.run(2 * time.Second)
	b.want(1, inUse)
}

func TestAListThatFailsStartsTheWaitAgain(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.fusion = true
	b.start()
	b.fusion = false
	b.run(2 * time.Second)
	b.progErr = errors.New("no list")
	b.run(2 * time.Second)
	b.progErr = nil
	b.run(2 * time.Second)
	b.want(0, left)
	b.run(2 * time.Second)
	b.want(1, inUse)
}

func TestASaveRightAfterItClosedGoesOut(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.fusion = true
	b.start()
	b.fusion = false
	if out := b.save(); !out.Sent || out.Status != inUse {
		t.Errorf("a save answered %+v", out)
	}
	b.run(time.Minute)
	b.want(1, inUse)
}

func TestRGBFusionWithoutAWindowIsNotInUse(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.hidden = true
	if err := b.o.Free(); err != nil {
		t.Errorf("Free: %v", err)
	}
	b.start()
	b.want(1, inUse)
	if out := b.save(); !out.Sent || out.Status != inUse {
		t.Errorf("a save answered %+v", out)
	}
	b.want(2, inUse)
	b.event(events{resumed: true})
	b.want(3, inUse)
	b.absent = true
	b.event(events{changed: true})
	b.run(time.Minute)
	b.absent = false
	b.event(events{changed: true})
	b.want(4, inUse)
	b.run(time.Hour)
	b.want(4, inUse)
}

func TestTheLogNamesRGBFusionWithoutAWindow(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.start()
	for run := 1; run <= 2; run++ {
		b.hidden = true
		b.run(time.Minute)
		b.save()
		b.hidden = false
		b.run(time.Minute)
		if n := strings.Count(strings.Join(b.log, "\n"), "without a window"); n != run {
			t.Errorf("run %d: logged %d times:\n%s", run, n, strings.Join(b.log, "\n"))
		}
	}
	b.want(3, inUse)
}
func TestSentAgainWhenTheWindowOfRGBFusionCloses(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.fusion = true
	b.start()
	b.want(0, left)
	b.fusion, b.hidden = false, true
	b.run(2 * time.Second)
	b.want(0, left)
	b.run(2 * time.Second)
	b.want(1, inUse)

	b.fusion = true
	b.run(2 * time.Second)
	b.want(1, left)
	if err := b.o.Free(); !errors.Is(err, ErrHeld) {
		t.Errorf("Free: %v", err)
	}
	b.fusion = false
	if out := b.save(); !out.Sent || out.Status != inUse {
		t.Errorf("a save right after the window closed answered %+v", out)
	}
	b.run(time.Minute)
	b.want(2, inUse)
}

func TestTheLogonProgramsCountWithoutAWindow(t *testing.T) {
	for _, name := range []string{"SelLed.exe", "SelLedV2.exe"} {
		b := newBench(t, one(t, "pcie", red))
		b.hidden, b.helper = true, name
		b.start()
		if err := b.o.Free(); !errors.Is(err, ErrHeld) {
			t.Errorf("%s: Free: %v", name, err)
		}
		b.run(10 * time.Second)
		b.want(0, left)
		b.helper = ""
		b.run(4 * time.Second)
		b.want(1, inUse)
	}
}

func TestUnknownWindowsCountAsInUse(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.winErr = errors.New("no windows")
	b.start()
	b.want(1, inUse)
	b.hidden = true
	b.run(2 * time.Second)
	b.want(1, left)
	if err := b.o.Free(); !errors.Is(err, ErrHeld) {
		t.Errorf("Free: %v", err)
	}
	if out := b.save(); out.Sent || !out.Status.Held {
		t.Errorf("a save answered %+v", out)
	}
	b.run(time.Minute)
	b.want(1, left)
	if n := strings.Count(strings.Join(b.log, "\n"), "no windows"); n != 1 {
		t.Errorf("logged %d times", n)
	}
	b.winErr = nil
	b.run(4 * time.Second)
	b.want(2, inUse)
}

func TestRGBFusionStartsDuringASend(t *testing.T) {
	for _, c := range []struct{ look, devices, reports int }{
		{2, 0, 0},
		{3, 1, 1},
		{4, 1, 3},
	} {
		b := newBench(t, one(t, "pcie", red))
		b.fusionAt = c.look
		b.start()
		b.want(c.devices, left)
		if b.reports() != c.reports {
			t.Errorf("seen at look %d: %d reports sent, want %d", c.look, b.reports(), c.reports)
		}
		b.run(time.Minute)
		b.want(c.devices, left)
		b.fusionAt = 0
		b.run(4 * time.Second)
		b.want(c.devices+1, inUse)
	}
}

func TestAFailureAtEveryPacketIsTriedAgain(t *testing.T) {
	looks := []ZoneLook{one(t, "d_led", red), one(t, "pcie", red)}
	for n := 1; n <= 5; n++ {
		b := newBench(t, looks...)
		b.failSet = n
		b.start()
		b.want(1, broken)
		if b.reports() != n {
			t.Errorf("packet %d failed: %d sent", n, b.reports())
		}
		b.run(1900 * time.Millisecond)
		b.want(1, broken)
		b.failSet = 0
		b.run(200 * time.Millisecond)
		b.want(2, inUse)
		wantSent(t, b.devices[1], "cc 60", "cc 32",
			"cc 25 20 00000000000000 00 01 5a 00 00 00 ff", "cc 23 08 00000000000000 00 01 5a 00 00 00 ff", "cc 28 28")
	}
}

func TestRetriesSlowDown(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.openErr = errors.New("in use")
	b.start()
	tries := 0
	b.o.d.Open = func() (Device, error) { tries++; return nil, b.openErr }
	b.run(10 * time.Minute)
	if tries < 10 || tries > 13 {
		t.Errorf("%d tries in 10 minutes", tries)
	}
	logged := 0
	for _, l := range b.log {
		if strings.Contains(l, "in use") {
			logged++
		}
	}
	if logged != 1 {
		t.Errorf("logged %d times:\n%s", logged, strings.Join(b.log, "\n"))
	}
	before := tries
	b.event(events{changed: true})
	if tries != before+1 {
		t.Error("a device change didn't try again at once")
	}
	if out := b.save(); tries != before+2 || out.Sent || out.Status != broken {
		t.Errorf("a save tried %d times and answered %+v", tries-before-1, out)
	}
}

func TestReload(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.start()
	b.event(events{reload: true})
	b.want(1, inUse)
	b.looks = []ZoneLook{one(t, "pcie", Color{B: 255})}
	b.event(events{reload: true})
	b.want(2, inUse)
	b.event(events{reload: true})
	b.want(2, inUse)
}

func TestADamagedFileSendsNothing(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.loadErr = errors.New("bad file")
	b.start()
	b.event(events{reload: true})
	b.run(5 * time.Minute)
	b.want(0, inUse)
	b.loadErr = nil
	b.event(events{reload: true})
	b.want(1, inUse)
}

func TestUnknownProgramsSendNothing(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.progErr = errors.New("no list")
	if err := b.o.Free(); !errors.Is(err, ErrUnknownPrograms) || !errors.Is(err, b.progErr) {
		t.Errorf("Free: %v", err)
	}
	b.start()
	b.run(time.Minute)
	b.want(0, inUse)
	if out := b.save(); out.Sent {
		t.Error("a save went out")
	}
	if n := strings.Count(strings.Join(b.log, "\n"), "no list"); n != 1 {
		t.Errorf("logged %d times", n)
	}
	b.progErr = nil
	b.run(3 * time.Second)
	b.want(1, inUse)
}

func TestFree(t *testing.T) {
	b := newBench(t)
	if err := b.o.Free(); err != nil {
		t.Error(err)
	}
	b.fusion = true
	if err := b.o.Free(); !errors.Is(err, ErrHeld) {
		t.Errorf("Free: %v", err)
	}
}

func TestALookBeforeTheNextOne(t *testing.T) {
	b := newBench(t, one(t, "pcie", red))
	b.start()
	b.want(1, inUse)
	look := func() Outcome {
		reply := make(chan Outcome, 1)
		b.event(events{looks: []chan Outcome{reply}})
		return <-reply
	}
	b.now = b.now.Add(time.Second)
	b.fusion = true
	if out := look(); out.Status != left {
		t.Errorf("RGB Fusion runs: %+v", out)
	}
	b.want(1, left)
	b.now = b.now.Add(time.Second)
	b.fusion = false
	if out := look(); out.Status != left {
		t.Errorf("RGB Fusion has just closed: %+v", out)
	}
	b.run(2 * time.Second)
	b.want(2, inUse)
	if out := look(); !out.Sent || out.Status != inUse {
		t.Errorf("RGB Fusion is gone: %+v", out)
	}
	b.want(2, inUse)
}

func TestSendsNeverOverlap(t *testing.T) {
	var open, most, sends atomic.Int32
	looks := []ZoneLook{one(t, "pcie", red)}
	o := NewOwner(Deps{
		Open: func() (Device, error) {
			most.Store(max(most.Load(), open.Add(1)))
			sends.Add(1)
			time.Sleep(2 * time.Millisecond)
			return &closing{Fake: &Fake{Answer: ExampleAnswer()}, closed: func() { open.Add(-1) }}, nil
		},
		Present: func() (bool, error) { return true, nil },
		Load:    func() ([]ZoneLook, error) { return looks, nil },
		Running: func([]string) (map[string]bool, error) { return nil, nil },
	})
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- o.Run(ctx) }()
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o.DevicesChanged()
			o.Resumed()
			if out, err := o.Send(ctx); err != nil || !out.Sent || out.Status != inUse {
				t.Errorf("Send: %+v, %v", out, err)
			}
		}()
	}
	wg.Wait()
	cancel()
	if err := <-ended; err != nil {
		t.Error(err)
	}
	if most.Load() != 1 || open.Load() != 0 {
		t.Errorf("%d open at once, %d still open", most.Load(), open.Load())
	}
	n := sends.Load()
	if _, err := o.Send(context.Background()); !errors.Is(err, ErrStopped) {
		t.Errorf("Send after the end: %v", err)
	}
	if sends.Load() != n {
		t.Error("sent after the end")
	}
}

type closing struct {
	*Fake
	closed func()
}

func (c *closing) Close() error { c.closed(); return c.Fake.Close() }

func TestSendDoesNotWaitForAControllerThatHangs(t *testing.T) {
	hang := make(chan struct{})
	o := NewOwner(Deps{
		Open:    func() (Device, error) { <-hang; return nil, ErrNotFound },
		Present: func() (bool, error) { return true, nil },
		Load:    func() ([]ZoneLook, error) { return []ZoneLook{one(t, "pcie", red)}, nil },
		Running: func([]string) (map[string]bool, error) { return nil, nil },
	})
	o.wait = 20 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- o.Run(ctx) }()
	if _, err := o.Send(ctx); !errors.Is(err, ErrBusy) {
		t.Errorf("Send: %v", err)
	}
	cancel()
	close(hang)
	if err := <-ended; err != nil {
		t.Error(err)
	}
}

type hanging struct {
	*Fake
	at    int
	calls int
	in    chan struct{}
	free  chan struct{}
}

func (h *hanging) wait() {
	h.calls++
	if h.calls == h.at {
		close(h.in)
		<-h.free
	}
}

func (h *hanging) SetFeature(report []byte) error { h.wait(); return h.Fake.SetFeature(report) }

func (h *hanging) GetFeature(report []byte) error { h.wait(); return h.Fake.GetFeature(report) }

func TestNothingGoesOutAfterItIsStopped(t *testing.T) {
	for _, c := range []struct{ at, sent int }{{1, 1}, {2, 1}, {3, 2}, {4, 3}} {
		d := &hanging{Fake: &Fake{Answer: ExampleAnswer()}, at: c.at, in: make(chan struct{}), free: make(chan struct{})}
		reports := 0
		o := NewOwner(Deps{
			Open:    func() (Device, error) { return d, nil },
			Present: func() (bool, error) { return true, nil },
			Load:    func() ([]ZoneLook, error) { return []ZoneLook{one(t, "pcie", red)}, nil },
			Running: func([]string) (map[string]bool, error) { return nil, nil },
			Status:  func(Status) { reports++ },
		})
		ctx, cancel := context.WithCancel(context.Background())
		ended := make(chan error, 1)
		go func() { ended <- o.Run(ctx) }()
		<-d.in
		cancel()
		close(d.free)
		if err := <-ended; err != nil {
			t.Error(err)
		}
		if len(d.Sent) != c.sent || !d.Closed || reports != 0 {
			t.Errorf("stopped at call %d: %d reports sent, want %d; closed %v, status reported %d times", c.at, len(d.Sent), c.sent, d.Closed, reports)
		}
	}
}

func TestRunNeedsItsParts(t *testing.T) {
	if err := NewOwner(Deps{}).Run(context.Background()); err == nil {
		t.Error("a loop without a controller ran")
	}
}
