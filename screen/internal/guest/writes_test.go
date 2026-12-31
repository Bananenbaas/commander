// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"fmt"
	"io"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type hearing struct {
	began time.Time

	mu    sync.Mutex
	calls []call
	at    []time.Duration
}

func (h *hearing) first(name callName) time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	i := slices.IndexFunc(h.calls, func(c call) bool { return c.name == name })
	if i < 0 {
		return -1
	}
	return h.at[i]
}

func (r *fakeRun) listens(answer func(n int, c call) string) *hearing {
	h := &hearing{began: time.Now()}
	go func() {
		for pings := 0; ; {
			line, err := r.lines.next()
			if err != nil {
				return
			}
			m, _ := read(line, fromGo)
			c, ok := m.(call)
			if !ok {
				continue
			}
			h.mu.Lock()
			h.calls, h.at = append(h.calls, c), append(h.at, time.Since(h.began))
			h.mu.Unlock()
			if c.name == "ping" {
				pings++
			}
			if text := answer(pings, c); text != "" {
				io.WriteString(r.out, fmt.Sprintf("{\"id\":%d,%s}\n", c.id, text))
			}
		}
	}()
	return h
}

func silent(int, call) string { return "" }

func (b *bench) saves(within time.Duration) <-chan error {
	b.Helper()
	out := make(chan error, 1)
	go func() { _, err := b.p.ask("save", Use{"u4", 1}, Wanted{Rev: 1}, within); out <- err }()
	synctest.Wait()
	return out
}

func (b *bench) stops() <-chan bool {
	out := make(chan bool, 1)
	go func() { out <- b.p.Stop(WhyQuit, time.Hour) }()
	synctest.Wait()
	return out
}

func (r *fakeRun) wasEnded(t *testing.T, began time.Time, least, most time.Duration) {
	t.Helper()
	synctest.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.when) == 0 {
		t.Error("it was never ended")
		return
	}
	if at := r.when[0].Sub(began); at < least || at > most {
		t.Errorf("ended after %v, want from %v to %v", at, least, most)
	}
}

func TestAStopWaitsUntilAStoredWriteIsOver(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		h := r.listens(func(n int, c call) string {
			if c.name == "ping" && n == 1 {
				return alive(42 * time.Second)
			}
			return ""
		})
		time.Sleep(5 * time.Second)
		synctest.Wait()
		began := time.Now()
		<-b.stops()
		if release, stop := h.first("release"), h.first("stop"); release != 5*time.Second || stop < 47*time.Second {
			t.Errorf("release after %v, and stop after %v, want that when the write is over", release, stop)
		}
		r.wasEnded(t, began, 42*time.Second, 50*time.Second)
	})
}

func TestAStopGoesOnAsSoonAsTheProgramSaysThatTheWriteIsOver(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		h := r.listens(func(n int, c call) string {
			switch {
			case c.name == "ping" && n < 4:
				return alive(42 * time.Second)
			case c.name == "ping":
				return alive(0)
			}
			return done
		})
		time.Sleep(5 * time.Second)
		synctest.Wait()
		<-b.stops()
		if at := h.first("stop"); at < 7*time.Second || at > 8*time.Second {
			t.Errorf("stop after %v", at)
		}
	})
}

func TestAStopWaitsForASaveThatNoPingHasToldOf(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		r.listens(silent)
		began := time.Now()
		b.saves(time.Minute)
		<-b.stops()
		r.wasEnded(t, began, time.Minute, 68*time.Second)
	})
}

func TestAStopDoesNotWaitForASaveThatHasItsAnswer(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		r.listens(func(_ int, c call) string {
			switch c.name {
			case "save":
				return `"result":{"outcome":"stored"}`
			case "ping":
				return alive(0)
			}
			return done
		})
		began := time.Now()
		if err := <-b.saves(time.Minute); err != nil {
			t.Error(err)
		}
		<-b.stops()
		r.wasEnded(t, began, 0, 2*time.Second)
	})
}

func TestALineThatBreaksDoesNotCutAStoredWrite(t *testing.T) {
	for _, itself := range []bool{false, true} {
		inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
			r.listens(silent)
			r.says(pressLine("u4", 1, 3, 5, true))
			b.want("down", "u4 5 true")
			began := time.Now()
			b.saves(time.Minute)
			r.out.Close()
			b.want("the line broke", "release u4")
			time.Sleep(10 * time.Second)
			synctest.Wait()
			if len(r.ends()) != 0 {
				t.Error("ended during the write")
			}
			if d.i.Stop(0) {
				t.Error("stopped while the program can still write")
			}
			if itself {
				r.dies()
				b.want("it ended by itself", "free")
				return
			}
			time.Sleep(time.Minute)
			r.wasEnded(t, began, time.Minute, time.Minute)
		})
	}
}

func TestTheTimeOfASaveCountsFromWhenItIsWritten(t *testing.T) {
	for _, behind := range []bool{false, true} {
		inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
			began := time.Now()
			if behind {
				go b.p.ask("read", Use{"u4", 1}, Nothing{}, time.Minute)
				synctest.Wait()
			}
			b.saves(time.Minute)
			time.Sleep(8 * time.Second)
			r.listens(silent)
			time.Sleep(3 * time.Minute)
			r.wasEnded(t, began, 68*time.Second, 68*time.Second)
		})
	}
}

func TestAProgramThatSaysThatItAlwaysWritesIsEnded(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		r.listens(func(_ int, c call) string {
			if c.name == "ping" {
				return alive(3 * time.Minute)
			}
			return ""
		})
		time.Sleep(time.Hour)
		synctest.Wait()
		if len(r.ends()) != 0 {
			t.Error("ended while it answers")
		}
		began := time.Now()
		<-b.stops()
		r.wasEnded(t, began, 3*time.Minute, 188*time.Second)
	})
}

func TestASaveThatWasNotWrittenBeforeTheStopNeverIs(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		go b.p.ask("read", Use{"u4", 1}, Nothing{}, time.Minute)
		synctest.Wait()
		save := b.saves(time.Minute)
		stopped := b.stops()
		h := r.listens(func(int, call) string { return done })
		if err := <-save; codeIn(err) != CodeStopping {
			t.Errorf("the save: %v", err)
		}
		<-stopped
		if at := h.first("save"); at >= 0 {
			t.Errorf("the save was written after the stop, at %v", at)
		}
	})
}

func TestNoSaveOnceAStopHasBegun(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		h := r.listens(silent)
		stopped := b.stops()
		if err := <-b.saves(time.Minute); codeIn(err) != CodeStopping {
			t.Errorf("the save: %v", err)
		}
		<-stopped
		if at := h.first("save"); at >= 0 {
			t.Errorf("written at %v", at)
		}
	})
}

func TestAnAnswerToAPingThatComesLateStillCounts(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		began := time.Now()
		ping := r.hearsCall()
		h := r.listens(silent)
		time.Sleep(2 * time.Second)
		r.says(fmt.Sprintf(`{"id":%d,%s}`, ping.id, alive(42*time.Second)))
		time.Sleep(3 * time.Minute)
		r.wasEnded(t, began, 49*time.Second, 49*time.Second)
		if h.first("ping") < 0 {
			t.Error("no other ping")
		}
	})
}

func TestSavesDoNotHideAProgramThatHangs(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		began := time.Now()
		r.listens(silent)
		for range 40 {
			b.saves(3 * time.Minute)
			time.Sleep(10 * time.Second)
		}
		r.wasEnded(t, began, 3*time.Minute, 200*time.Second)
	})
}

func TestHowLongAStoredWriteMayTake(t *testing.T) {
	at := func(s int) time.Time {
		if s == 0 {
			return time.Time{}
		}
		return time.Unix(int64(s), 0)
	}
	w := &writing{}
	for i, step := range []struct {
		do            func()
		silent, talks int
	}{
		{func() { w.begins(5, at(10), time.Minute) }, 70, 190},
		{func() { w.said(4, at(11), 0) }, 70, 190},
		{func() { w.said(6, at(13), 5*time.Second) }, 18, 193},
		{func() { w.said(4, at(14), 9*time.Second) }, 23, 194},
		{func() { w.said(4, at(15), time.Second) }, 23, 195},
		{func() { w.said(4, at(15), 0) }, 23, 195},
		{func() { w.begins(7, at(20), 3*time.Minute) }, 200, 200},
		{func() { w.begins(9, at(21), time.Minute) }, 200, 201},
		{func() { w.done(7) }, 81, 201},
		{func() { w.said(8, at(22), 0) }, 81, 201},
		{func() { w.said(10, at(23), 0) }, 0, 0},
		{func() { w.said(11, at(24), time.Hour) }, 204, 204},
		{func() { w.begins(12, at(30), time.Minute) }, 204, 210},
		{func() { w.said(13, at(40), time.Millisecond) }, 42, 220},
		{func() { w.begins(14, at(50), time.Millisecond) }, 52, 230},
		{func() { w.isWritten(14, at(80)) }, 82, 260},
		{func() { w.noMore(15); w.heard(15, at(90)); w.said(15, at(100), time.Hour) }, 280, 280},
		{func() { w.heard(16, at(110)); w.said(16, at(210), time.Minute) }, 270, 290},
		{func() { w.heard(17, at(220)) }, 270, 290},
		{func() { w.noMore(20) }, 270, 290},
		{func() { w.releases(20, true) }, 270, 290},
		{func() { w.releases(21, false) }, 270, 390},
		{func() { w.heard(21, at(230)) }, 270, 390},
		{func() { w.said(21, at(230), 0) }, 0, 0},
		{func() { *w = writing{}; w.begins(1, at(10), time.Minute); w.noMore(1) }, 70, 190},
		{func() { w.isWritten(1, at(170)) }, 230, 350},
		{func() { w.heard(2, at(180)); w.said(2, at(180), 100*time.Second) }, 280, 360},
		{func() { w.oversleeps(1000*time.Second, at(1185), 2) }, 1280, 1360},
		{func() { w.said(3, at(1190), time.Hour) }, 1360, 1360},
	} {
		if step.do(); !w.until(false).Equal(at(step.silent)) || !w.until(true).Equal(at(step.talks)) {
			t.Errorf("step %d: until %d without answers and %d with them, want %d and %d", i, w.until(false).Unix(), w.until(true).Unix(), step.silent, step.talks)
		}
	}
}
