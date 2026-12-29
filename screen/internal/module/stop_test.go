// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type slowInstance struct {
	fakeInstance
	ended chan struct{}
}

func (i *slowInstance) Stop(wait time.Duration) bool {
	i.fakeInstance.Stop(wait)
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-i.ended:
		return true
	case <-t.C:
		return false
	}
}

func (i *slowInstance) over() bool {
	select {
	case <-i.ended:
		return true
	default:
		return false
	}
}

type slowModule struct {
	t     *testing.T
	info  Info
	insts []*slowInstance
	fakeModule
}

func (m *slowModule) Info() Info { return m.info }

func (m *slowModule) Start(context.Context, Host) (Instance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := len(m.insts); n > 0 && !m.insts[n-1].over() {
		m.t.Errorf("%s was started while the one before still runs", m.info.Name)
	}
	i := &slowInstance{ended: make(chan struct{})}
	m.insts = append(m.insts, i)
	return i, nil
}

func (m *slowModule) starts() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.insts)
}

func (m *slowModule) end(n int) {
	m.mu.Lock()
	i := m.insts[n]
	m.mu.Unlock()
	close(i.ended)
	synctest.Wait()
}

type slowRig struct {
	*Registry
	t    *testing.T
	a, b *slowModule
	mu   sync.Mutex
	logs []string
	told int
}

func slowly(t *testing.T, f func(r *slowRig)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		r := &slowRig{t: t}
		r.a = &slowModule{t: t, info: Info{ID: "a", Name: "Pad", Order: 1}}
		r.b = &slowModule{t: t, info: Info{ID: "b", Name: "Board", Order: 2}}
		reg, err := NewRegistry([]Module{r.a, r.b}, Settings{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Registry = reg
		reg.OnSwitch(func() { r.mu.Lock(); r.told++; r.mu.Unlock() })
		reg.Start(context.Background(), func(Info) Host {
			return Host{Logf: func(format string, args ...any) {
				r.mu.Lock()
				r.logs = append(r.logs, fmt.Sprintf(format, args...))
				r.mu.Unlock()
			}}
		})
		f(r)
		reg.Stop(0)
		for _, m := range []*slowModule{r.a, r.b} {
			if last := m.insts[len(m.insts)-1]; !last.over() {
				close(last.ended)
			}
		}
		synctest.Wait()
	})
}

func (r *slowRig) within(what string, most time.Duration, f func()) {
	r.t.Helper()
	began := time.Now()
	f()
	if d := time.Since(began); d > most {
		r.t.Errorf("%s took %v, want at most %v", what, d, most)
	}
}

func (r *slowRig) set(on bool) {
	r.t.Helper()
	r.within("a switch", StopWait, func() {
		if err := r.SetOn("a", on, StopWait); err != nil {
			r.t.Error(err)
		}
	})
}

func (r *slowRig) wantStarts(when string, want int) {
	r.t.Helper()
	if n := r.a.starts(); n != want {
		r.t.Errorf("%s: %d starts, want %d", when, n, want)
	}
}

func TestAModuleWaitsForItsOldInstance(t *testing.T) {
	slowly(t, func(r *slowRig) {
		r.set(false)
		r.set(true)
		r.Resume()
		if r.wantStarts("while the old one runs", 1); r.Instance("a") != nil {
			t.Error("an instance that is stopping counts as running")
		}
		told := r.told
		r.a.end(0)
		if r.wantStarts("after the old one ended", 2); r.Instance("a") != r.a.insts[1] {
			t.Error("the new instance isn't the one in use")
		}
		if r.told <= told {
			t.Error("nobody was told of the late start")
		}
		time.Sleep(48 * time.Hour)
		r.wantStarts("much later", 2)
		if n := r.a.insts[1].stops; n != 0 {
			t.Errorf("the new instance was stopped %d times", n)
		}
		if len(r.logs) != 2 || !strings.Contains(r.logs[0], "Pad: did not stop within 5s") || !strings.Contains(r.logs[1], "Pad: stopped after 10s") {
			t.Errorf("logged %q, want one line about the stop that took too long and one about its end", r.logs)
		}
	})
}

func TestOnlyTheLastWishCounts(t *testing.T) {
	for _, wishes := range [][]bool{{false}, {false, true, false}, {false, true, false, true}, {true}, {true, false}, {true, true, true}} {
		t.Run(fmt.Sprint(wishes), func(t *testing.T) {
			slowly(t, func(r *slowRig) {
				want := 1
				for _, on := range wishes {
					r.set(on)
					r.wantStarts("while the old one runs", 1)
				}
				if wishes[len(wishes)-1] {
					want = 2
				}
				r.a.end(0)
				r.wantStarts("after the old one ended", want)
			})
		})
	}
}

func TestALateEndAfterTheStopStartsNothing(t *testing.T) {
	slowly(t, func(r *slowRig) {
		r.set(false)
		r.set(true)
		if r.Stop(StopWait) {
			t.Error("Stop says that everything stopped")
		}
		r.a.end(0)
		r.wantStarts("after the stop", 1)
	})
}

func TestALateEndDuringAPause(t *testing.T) {
	slowly(t, func(r *slowRig) {
		r.set(false)
		r.set(true)
		if r.Pause(StopWait) {
			t.Error("Pause says that everything stopped")
		}
		r.a.end(0)
		r.wantStarts("during the pause", 1)
		if !r.b.over(0) {
			r.b.end(0)
		}
		if !r.Pause(StopWait) {
			t.Error("Pause again: everything had stopped")
		}
		r.Resume()
		r.wantStarts("after the pause", 2)
	})
}

func (m *slowModule) over(n int) bool { return m.insts[n].over() }

func TestResumeAfterAPauseThatFailed(t *testing.T) {
	slowly(t, func(r *slowRig) {
		time.AfterFunc(time.Second, func() { close(r.b.insts[0].ended) })
		r.within("a pause", StopWait, func() {
			if r.Pause(StopWait) {
				t.Error("Pause says that everything stopped")
			}
		})
		r.Resume()
		if a, b := r.a.starts(), r.b.starts(); a != 1 || b != 2 {
			t.Errorf("after Resume %d starts of the one that hangs and %d of the other, want 1 and 2", a, b)
		}
		r.a.end(0)
		if a, b := r.a.starts(), r.b.starts(); a != 2 || b != 2 {
			t.Errorf("after the end %d and %d starts, want 2 and 2", a, b)
		}
	})
}

func TestEverythingStopsAtOnce(t *testing.T) {
	for name, stop := range map[string]func(*slowRig) bool{
		"stop":  func(r *slowRig) bool { return r.Stop(StopWait) },
		"pause": func(r *slowRig) bool { return r.Pause(StopWait) },
	} {
		t.Run(name, func(t *testing.T) {
			slowly(t, func(r *slowRig) {
				for _, m := range []*slowModule{r.a, r.b} {
					time.AfterFunc(4*time.Second, func() { close(m.insts[0].ended) })
				}
				r.within("the stop", 4*time.Second, func() {
					if !stop(r) {
						t.Error("the devices stopped in time, and the answer is that they didn't")
					}
				})
			})
			slowly(t, func(r *slowRig) {
				r.within("a stop that nobody follows", StopWait, func() {
					if stop(r) {
						t.Error("nothing stopped, and the answer is that everything did")
					}
				})
			})
		})
	}
}

func TestADeviceThatHangsDoesNotHoldUpAnother(t *testing.T) {
	slowly(t, func(r *slowRig) {
		go r.SetOn("a", false, StopWait)
		synctest.Wait()
		close(r.b.insts[0].ended)
		r.within("turning off another device", 0, func() {
			if err := r.SetOn("b", false, StopWait); err != nil {
				t.Error(err)
			}
		})
		time.Sleep(StopWait)
	})
}
