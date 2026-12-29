// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

var _ mixerKeyboard = (*keyboard.KB)(nil)

func (k *fakeKB) WriteMixerList(b []byte) error {
	k.enter("WriteMixerList")
	defer k.leave()
	if err := k.mixFails(); err != nil {
		return err
	}
	if len(b) != proto.Len28 || b[0] != 0x28 {
		k.h.t.Errorf("mixer list % x...", b[:min(len(b), 5)])
	}
	var rows []string
	for i := 0; i < int(b[3]); i++ {
		r := b[5+43*i : 5+43*(i+1)]
		if r[42] != 100 {
			k.h.t.Errorf("mixer list row %d: full scale %d, want 100", i, r[42])
		}
		rows = append(rows, string(bytes.TrimRight(r[1:42], "\x00")))
	}
	k.h.record("list " + strings.Join(rows, "|"))
	k.h.mixAt = append(k.h.mixAt, time.Since(k.h.start))
	k.h.listAt = append(k.h.listAt, time.Since(k.h.start))
	return nil
}

func (k *fakeKB) SendFrame(f [64]byte) error {
	k.enter("SendFrame")
	defer k.leave()
	if err := k.mixFails(); err != nil {
		return err
	}
	switch {
	case f[0] == 0xa3 && f[4] == 0x00 && f[5] == 0x0d:
		s := fmt.Sprintf("system %d", f[6])
		if f[8] == 0 {
			s += " muted"
		}
		k.h.record(s)
	case f[0] == 0xa3 && f[4] == 0x03 && f[5] == 0x0e:
		k.h.record(fmt.Sprintf("programs 1-2: %d %d", f[7], f[10]))
	case f[0] == 0xa3 && f[4] == 0x06 && f[5] == 0x0e:
		k.h.record(fmt.Sprintf("programs 3-4: %d %d", f[7], f[10]))
	default:
		k.h.t.Errorf("frame % x", f[:12])
	}
	k.h.mixAt = append(k.h.mixAt, time.Since(k.h.start))
	return nil
}

func (k *fakeKB) mixFails() error {
	n := k.h.mixes
	k.h.mixes++
	if k.h.mixErr != nil {
		if err := k.h.mixErr(n); err != nil {
			k.h.record("mixer failed")
			return err
		}
	}
	return nil
}

type fakeAudio struct {
	h  *harness
	ch chan struct{}

	mu    sync.Mutex
	sys   Session
	progs []Session
	err   error
	reads int
}

func newAudio(h *harness, sys int, progs ...Session) *fakeAudio {
	a := &fakeAudio{h: h, ch: make(chan struct{}, 1), sys: Session{ID: "sys", Name: "Speakers", Level: sys}, progs: progs}
	h.audio = a
	return a
}

func prog(id, name string, level int) Session { return Session{ID: id, Name: name, Level: level} }

func (a *fakeAudio) Sessions() (Session, []Session, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reads++
	if a.err != nil {
		return Session{}, nil, a.err
	}
	return a.sys, slices.Clone(a.progs), nil
}

func (a *fakeAudio) SetSystemLevel(v int) error {
	a.h.record(fmt.Sprintf("set system %d", v))
	return nil
}

func (a *fakeAudio) SetProgramLevel(id string, v int) error {
	a.h.record(fmt.Sprintf("set %s %d", id, v))
	return nil
}

func (a *fakeAudio) Changes() <-chan struct{} { return a.ch }

func (a *fakeAudio) change(f func(a *fakeAudio)) {
	a.mu.Lock()
	f(a)
	a.mu.Unlock()
	select {
	case a.ch <- struct{}{}:
	default:
	}
}

var startLog = []string{"poll", "open", "notify", "fresh 0", "poll"}

func logOf(parts ...[]string) []string { return slices.Concat(parts...) }

func TestMixerSendsListAndLevels(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "Steam", 42), prog("b", "Opera", 100))
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{
			"list SystemVolume|Steam|Opera", "programs 1-2: 42 100", "programs 3-4: 0 0", "system 50",
			"poll", "poll", "close",
		})...)
		if a.reads != 4 {
			h.t.Errorf("%d reads of the sessions, want 4: one for the list, one for each frame with levels", a.reads)
		}
	})
}

func TestMixerLevelsWaitAfterList(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "Steam", 42))
		h.onPoll[2] = func() {
			a.change(func(a *fakeAudio) { a.progs = append(a.progs, prog("b", "Opera", 100)) })
		}
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		sent := func(list string, levels string) []string {
			return []string{list, "programs 1-2: " + levels, "programs 3-4: 0 0", "system 50"}
		}
		h.want(logOf(startLog, sent("list SystemVolume|Steam", "42 0"),
			[]string{"poll"}, sent("list SystemVolume|Steam|Opera", "42 100"),
			[]string{"poll", "close"})...)
		lists := []time.Duration{h.notified(0) + quietGap, h.pollTimes[2]}
		for i, list := range lists {
			at := h.mixAt[4*i : 4*i+4]
			if at[0] != list {
				t.Errorf("list %d at %v, want %v", i, at[0], list)
			}
			for j, f := range at[1:] {
				if want := list + busyGap + time.Duration(j)*50*time.Millisecond; f != want {
					t.Errorf("list %d: frame %d at %v, want %v", i, j, f, want)
				}
			}
		}
	})
}

func TestNoTwoLevelFramesWithoutAPause(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "Steam", 42), prog("b", "Opera", 100), prog("c", "Grover", 80))
		h.scripts = [][]item{{idleFor(4500 * time.Millisecond), event(proto.ProfileChanged{Profile: 2}), event(proto.Redraw{View: 0x20})}}
		h.onPoll[4] = func() {
			a.change(func(a *fakeAudio) { a.progs[0].Level, a.progs[2].Level, a.sys.Level = 10, 20, 30 })
		}
		h.onPoll[6] = h.cancel
		h.run(testConfig())
		for i := 1; i < len(h.mixAt); i++ {
			if gap := h.mixAt[i] - h.mixAt[i-1]; gap < 50*time.Millisecond {
				t.Errorf("frames %d and %d are %v apart, want at least 50ms", i-1, i, gap)
			}
		}
		if len(h.mixAt) != 10 {
			t.Errorf("%d writes at %v, want 10: the list and three times three levels", len(h.mixAt), h.mixAt)
		}
	})
}

func TestMixerLevelChangeSentAtOnce(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "Steam", 42))
		h.onPoll[2] = func() { a.change(func(a *fakeAudio) { a.progs[0].Level = 60 }) }
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{
			"list SystemVolume|Steam", "programs 1-2: 42 0", "programs 3-4: 0 0", "system 50",
			"poll", "programs 1-2: 60 0",
			"poll", "close",
		})...)
		if got := h.mixAt[len(h.mixAt)-1]; got != h.pollTimes[2] {
			t.Errorf("level frame at %v, want %v", got, h.pollTimes[2])
		}
	})
}

func TestMixerSendsOnlyChangedLevels(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "Steam", 42), prog("b", "Opera", 100))
		h.onPoll[2] = func() { a.change(func(a *fakeAudio) { a.progs[0].Level = 60 }) }
		h.onPoll[3] = func() { a.change(func(a *fakeAudio) { a.sys.Level, a.sys.Muted = 70, true }) }
		h.onPoll[4] = func() { a.change(func(*fakeAudio) {}) }
		h.onPoll[5] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{
			"list SystemVolume|Steam|Opera", "programs 1-2: 42 100", "programs 3-4: 0 0", "system 50",
			"poll", "programs 1-2: 60 100",
			"poll", "system 70 muted",
			"poll", "poll", "close",
		})...)
	})
}

func TestMixerNewProgramSendsNewList(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "Steam", 42))
		h.onPoll[2] = func() {
			a.change(func(a *fakeAudio) { a.progs = append(a.progs, prog("c", "Spotify · Premium", 80)) })
		}
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{
			"list SystemVolume|Steam", "programs 1-2: 42 0", "programs 3-4: 0 0", "system 50",
			"poll", "list SystemVolume|Steam|Spotify ? Premium", "programs 1-2: 42 80", "programs 3-4: 0 0", "system 50",
			"poll", "close",
		})...)
	})
}

func TestMixerShowsFourPrograms(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("e", "E", 5), prog("d", "D", 4), prog("c", "C", 3), prog("b", "B", 2), prog("a", "A", 1))
		h.onPoll[2] = func() { a.change(func(a *fakeAudio) { a.progs = append(a.progs, prog("0", "Zero", 9)) }) }
		h.onPoll[3] = func() { a.change(func(a *fakeAudio) { a.progs = slices.Delete(a.progs, 4, 5) }) }
		h.onPoll[4] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{
			"list SystemVolume|A|B|C|D", "programs 1-2: 1 2", "programs 3-4: 3 4", "system 50",
			"poll",
			"poll", "list SystemVolume|B|C|D|E", "programs 1-2: 2 3", "programs 3-4: 4 5", "system 50",
			"poll", "close",
		})...)
	})
}

func playing(id, name string, level int) Session {
	return Session{ID: id, Name: name, Level: level, Active: true}
}

func TestMixerActiveNewcomerReplacesIdle(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "A", 1), prog("b", "B", 2), prog("c", "C", 3), prog("d", "D", 4))
		h.onPoll[2] = func() { a.change(func(a *fakeAudio) { a.progs = append(a.progs, playing("z", "Z", 9)) }) }
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{
			"list SystemVolume|A|B|C|D", "programs 1-2: 1 2", "programs 3-4: 3 4", "system 50",
			"poll", "list SystemVolume|A|B|C|Z", "programs 1-2: 1 2", "programs 3-4: 3 9", "system 50",
			"poll", "close",
		})...)
	})
}

func TestMixerPlayingProgramsStay(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, playing("a", "A", 1), playing("b", "B", 2), playing("c", "C", 3), playing("d", "D", 4))
		h.onPoll[2] = func() { a.change(func(a *fakeAudio) { a.progs = append(a.progs, playing("0", "Zero", 9)) }) }
		h.onPoll[3] = func() { a.change(func(a *fakeAudio) { a.progs[1].Active = false }) }
		h.onPoll[4] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{
			"list SystemVolume|A|B|C|D", "programs 1-2: 1 2", "programs 3-4: 3 4", "system 50",
			"poll",
			"poll", "list SystemVolume|A|C|D|Zero", "programs 1-2: 1 3", "programs 3-4: 4 9", "system 50",
			"poll", "close",
		})...)
	})
}

func TestMixerSlides(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "Steam", 42), prog("b", "Opera", 100))
		h.scripts = [][]item{{
			idleFor(3500 * time.Millisecond),
			event(proto.ProgramSlide{Row: 2, Level: 30}),
			event(proto.ProgramSlide{Row: 3, Level: 10}),
			event(proto.ProgramSlide{Row: 0, Level: 10}),
			event(proto.SystemSlide{Level: 95}),
		}}
		h.onPoll[2] = func() {
			a.change(func(a *fakeAudio) { a.progs[1].Level, a.sys.Level = 30, 95 })
		}
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{
			"list SystemVolume|Steam|Opera", "programs 1-2: 42 100", "programs 3-4: 0 0", "system 50",
			"set b 30", "set system 95",
			"poll",
			"poll", "close",
		})...)
	})
}

func TestMixerAudioErrorLoggedOnce(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "Steam", 42))
		a.err = errors.New("no output device")
		h.scripts = [][]item{script(idleFor(3*time.Second), tap(3))}
		h.onPoll[2] = func() { a.change(func(*fakeAudio) {}) }
		h.onPoll[3] = func() { a.change(func(a *fakeAudio) { a.err = nil }) }
		h.onPoll[4] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{
			"down A", "up A",
			"poll",
			"poll", "list SystemVolume|Steam", "programs 1-2: 42 0", "programs 3-4: 0 0", "system 50",
			"poll", "close",
		})...)
		h.wantLogged(1, "no output device")
		if a.reads != 6 {
			h.t.Errorf("%d reads, want 6: one at the start, one per change and one for each frame with levels after the list", a.reads)
		}
	})
}

func TestMixerWriteErrorBacksOff(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "Steam", 42))
		h.mixErr = func(n int) error {
			if n < 1 {
				return errors.New("keyboard: status 05 01 01 00 after the mixer list, want 05 01 00 00")
			}
			return nil
		}
		h.onPoll[2] = func() { a.change(func(*fakeAudio) {}) }
		h.onPoll[3] = func() { a.change(func(*fakeAudio) {}) }
		h.onPoll[5] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{
			"mixer failed",
			"poll", "poll",
			"list SystemVolume|Steam",
			"poll",
			"programs 1-2: 42 0", "programs 3-4: 0 0", "system 50",
			"poll", "close",
		})...)
		h.wantLogged(1, "05 01 01 00")
	})
}

func TestMixerStalledFrameDropsKeyboard(t *testing.T) {
	test(t, func(h *harness) {
		newAudio(h, 50, prog("a", "Steam", 42))
		h.mixErr = func(n int) error {
			if n == 1 {
				return fmt.Errorf("keyboard: a3 frame: %w", keyboard.ErrStreamStalled)
			}
			return nil
		}
		h.onPoll[4] = h.cancel
		h.run(testConfig())
		sent := []string{"list SystemVolume|Steam", "programs 1-2: 42 0", "programs 3-4: 0 0", "system 50"}
		h.want(logOf(startLog, []string{"list SystemVolume|Steam", "mixer failed", "close",
			"poll", "open", "notify", "fresh 0", "poll"}, sent, []string{"poll", "close"})...)
		h.wantLogged(1, "did not take")
	})
}

func TestMixerAgainAfterSwitchAndReconnect(t *testing.T) {
	test(t, func(h *harness) {
		newAudio(h, 50, prog("a", "Steam", 42))
		h.scripts = [][]item{{idleFor(3500 * time.Millisecond), failure(errors.New("gone"))}}
		h.onPoll[4] = func() { h.running[game] = true }
		h.onPoll[6] = h.cancel
		h.run(testConfig())
		sent := []string{"list SystemVolume|Steam", "programs 1-2: 42 0", "programs 3-4: 0 0", "system 50"}
		h.want(logOf(startLog, sent, []string{"close", "poll", "open", "notify", "fresh 0", "poll"}, sent,
			[]string{"poll", "switch 2"}, sent[1:], []string{"poll", "poll", "close"})...)
	})
}

func TestMixerRedrawSendsLevelsAgain(t *testing.T) {
	test(t, func(h *harness) {
		newAudio(h, 50, prog("a", "Steam", 42))
		h.scripts = [][]item{{idleFor(3500 * time.Millisecond), event(proto.Redraw{View: 0x20})}}
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{
			"list SystemVolume|Steam", "programs 1-2: 42 0", "programs 3-4: 0 0", "system 50", "poll",
			"programs 1-2: 42 0", "programs 3-4: 0 0", "system 50",
			"poll", "close",
		})...)
	})
}

func TestNoMixerWithoutAudio(t *testing.T) {
	test(t, func(h *harness) {
		h.scripts = [][]item{{
			idleFor(3 * time.Second),
			event(proto.ProgramSlide{Row: 1, Level: 30}),
			event(proto.SystemSlide{Level: 95}),
			event(proto.Redraw{View: 0x20}),
			touch(3, true), touch(3, false),
		}}
		h.onPoll[2] = h.cancel
		h.run(testConfig())
		h.want(logOf(startLog, []string{"down A", "up A", "poll", "close"})...)
		if h.mixes != 0 {
			h.t.Errorf("%d mixer writes", h.mixes)
		}
	})
}

func TestSlidesAreNotTouches(t *testing.T) {
	test(t, func(h *harness) {
		cfg := testConfig()
		cfg.Profiles[1].Buttons = append(cfg.Profiles[1].Buttons, tapButton(0, chord(action.B)))
		h.scripts = [][]item{{event(proto.SystemSlide{Level: 0})}}
		h.onPoll[1] = h.cancel
		h.run(cfg)
		h.want("poll", "open", "notify", "fresh 0", "poll", "close")
	})
}

func TestMixerWaitsForAHeldLockKey(t *testing.T) {
	test(t, func(h *harness) {
		newAudio(h, 50, prog("a", "Steam", 42))
		const released = 3500 * time.Millisecond
		h.lockHeld = func() bool {
			at := time.Since(h.start)
			return at >= 2*time.Second && at < released
		}
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		if len(h.mixAt) != 4 {
			t.Fatalf("%d mixer writes, want the list and three level frames", len(h.mixAt))
		}
		if h.mixAt[0] < released {
			t.Errorf("the list was written at %v, while a lock key was held until %v", h.mixAt[0], released)
		}
	})
}

const busyGap = 600 * time.Millisecond

func (h *harness) busyAfterAList() {
	h.streamErr = func(int) error {
		if n := len(h.listAt); n > 0 && time.Since(h.start) < h.listAt[n-1]+busyGap {
			return fmt.Errorf("keyboard: lighting bank 1 acknowledgement: %w", device.ErrTimeout)
		}
		return nil
	}
}

func (h *harness) setAfter(at time.Duration) time.Duration {
	h.t.Helper()
	i := slices.IndexFunc(h.streamAt, func(s time.Duration) bool { return s >= at })
	if i < 0 {
		h.t.Fatalf("no lighting set after %v", at)
	}
	return h.streamAt[i]
}

func TestLightingWaitsAfterTheMixerList(t *testing.T) {
	slow := func(int) error {
		time.Sleep(4463 * time.Millisecond)
		return nil
	}
	for _, c := range []struct {
		name  string
		lists int
		setup func(h *harness, a *fakeAudio)
	}{
		{"start with switches longer than the quiet time", 1, func(h *harness, a *fakeAudio) {
			h.switchErr = slow
		}},
		{"start with a quick switch", 1, func(h *harness, a *fakeAudio) {}},
		{"reconnect", 2, func(h *harness, a *fakeAudio) {
			h.switchErr = slow
			h.onPoll[2] = func() { h.push(failure(device.ErrDisconnected)) }
		}},
		{"the PC slept", 2, func(h *harness, a *fakeAudio) {
			h.switchErr = slow
			h.onPoll[2] = func() {
				time.Sleep(8 * time.Hour)
				h.push(failure(device.ErrDisconnected))
			}
		}},
		{"a program with sound starts", 2, func(h *harness, a *fakeAudio) {
			h.onPoll[4] = func() {
				a.change(func(a *fakeAudio) { a.progs = append(a.progs, prog("b", "Opera", 100)) })
			}
		}},
		{"to a game and back", 1, func(h *harness, a *fakeAudio) {
			h.onPoll[3] = func() { h.running[game] = true }
			h.onPoll[5] = func() { h.running[game] = false }
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			test(t, func(h *harness) {
				a := newAudio(h, 50, prog("a", "Steam", 42))
				cfg := litConfig(t)
				h.lit(cfg)
				h.busyAfterAList()
				c.setup(h, a)
				h.onPoll[9] = h.cancel
				h.run(cfg)
				if len(h.listAt) != c.lists {
					t.Fatalf("mixer lists at %v, want %d", h.listAt, c.lists)
				}
				for _, list := range h.listAt {
					if set := h.setAfter(list + 1); set < list+busyGap {
						t.Errorf("a lighting set %v after the mixer list, want at least %v", set-list, busyGap)
					}
				}
				last := h.listAt[len(h.listAt)-1]
				if set := h.setAfter(last + busyGap); set > last+busyGap+frameGap {
					t.Errorf("the lighting went on %v after the mixer list, want %v", set-last, busyGap)
				}
				h.wantLogged(0, "acknowledgement")
			})
		})
	}
}

func TestASwitchOnTheKeyboardWritesNoListAndHoldsNoLighting(t *testing.T) {
	test(t, func(h *harness) {
		newAudio(h, 50, prog("a", "Steam", 42))
		cfg := litConfig(t)
		h.lit(cfg)
		h.busyAfterAList()
		var back time.Duration
		h.onPoll[4] = func() {
			h.push(event(proto.ProfileChanged{Profile: 2}), idleFor(time.Second), event(proto.ProfileChanged{Profile: 0}))
			back = time.Since(h.start) + time.Second
		}
		h.onPoll[7] = h.cancel
		h.run(cfg)
		if len(h.listAt) != 1 {
			t.Errorf("mixer lists at %v, want only the one of the start", h.listAt)
		}
		if set := h.setAfter(back + 1); set > back+3*frameGap {
			t.Errorf("the lighting went on %v after the switch, want at most %v", set-back, 3*frameGap)
		}
		var levels []time.Duration
		for _, at := range h.mixAt {
			if at > back-time.Second {
				levels = append(levels, at)
			}
		}
		if len(levels) != 6 || levels[0] < back-time.Second+busyGap || levels[3] < back+busyGap || levels[5] > back+busyGap+3*frameGap {
			t.Errorf("volumes at %v, want three %v after each switch, the last at %v", levels, busyGap, back)
		}
		h.wantLogged(0, "acknowledgement")
	})
}

func TestLastLightingWaitsAfterTheMixerList(t *testing.T) {
	const soon = 100 * time.Millisecond
	for _, c := range []struct {
		name string
		then func(h *harness)
	}{
		{"stop", func(h *harness) { time.AfterFunc(soon, h.cancel) }},
		{"a profile without lighting chosen on the keyboard", func(h *harness) {
			h.push(idleFor(soon), event(proto.ProfileChanged{Profile: 2}))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			test(t, func(h *harness) {
				a := newAudio(h, 50, prog("a", "Steam", 42))
				cfg := litConfig(t)
				h.lit(cfg)
				h.busyAfterAList()
				h.onPoll[3] = func() {
					a.change(func(a *fakeAudio) { a.progs = append(a.progs, prog("b", "Opera", 100)) })
					c.then(h)
				}
				h.onPoll[6] = h.cancel
				h.run(cfg)
				if len(h.listAt) < 2 {
					t.Fatalf("mixer lists at %v, want at least 2", h.listAt)
				}
				if set, want := h.setAfter(h.listAt[1]+1), h.listAt[1]+busyGap; set < want || set > want+frameGap {
					t.Errorf("the last lighting set at %v, want from %v to %v", set, want, want+frameGap)
				}
				h.wantLogged(0, "acknowledgement")
			})
		})
	}
}

func TestLightingWaitsAfterAFailedMixerList(t *testing.T) {
	test(t, func(h *harness) {
		newAudio(h, 50, prog("a", "Steam", 42))
		cfg := litConfig(t)
		h.lit(cfg)
		var failed time.Duration
		h.mixErr = func(n int) error {
			if n > 0 {
				return nil
			}
			failed = time.Since(h.start)
			return errors.New("keyboard: status 05 01 01 00 after the mixer list, want 05 01 00 00")
		}
		h.onPoll[3] = h.cancel
		h.run(cfg)
		if set := h.setAfter(failed); set != failed+busyGap {
			t.Errorf("a lighting set %v after the mixer list, want %v", set-failed, busyGap)
		}
	})
}

func TestFirstMissedLightingAnswerWritesTheRecentTrace(t *testing.T) {
	test(t, func(h *harness) {
		cfg := litConfig(t)
		h.lit(cfg)
		h.streamErr = func(n int) error {
			if n%3 == 0 {
				return fmt.Errorf("keyboard: lighting bank 1 acknowledgement: %w", device.ErrTimeout)
			}
			return nil
		}
		h.onPoll[3] = func() { h.push(failure(device.ErrDisconnected)) }
		h.onPoll[6] = h.cancel
		d := h.deps()
		d.Trace = &traceLog{h: h}
		if err := Run(h.ctx, cfg, d); err != nil {
			t.Fatal(err)
		}
		const missed = "lighting the keyboard: keyboard: lighting bank 1 acknowledgement: device: timed out"
		want := []string{missed, "trace recent: a lighting set was not acknowledged in full"}
		if got := h.logged("acknowledge"); !slices.Equal(got, slices.Concat(want, want)) {
			t.Errorf("logged\n got %q\nwant %q for each of the 2 connections", got, want)
		}
		h.wantLogged(0, "trace dump")
	})
}

func storedGreen() proto.LightPayload {
	var p proto.LightPayload
	for i := range 112 {
		proto.SetLED(&p, i, 0, 150, 0)
	}
	return p
}

func (h *harness) wantOneRest(from time.Duration, want proto.LightPayload) {
	h.t.Helper()
	names := map[proto.LightPayload]string{storedBlue(): "profile 2's", storedGreen(): "profile 4's", {}: "no stored"}
	var got []string
	for _, f := range h.frames {
		if name, ok := names[f.p]; ok && f.at >= from {
			got = append(got, name)
		}
	}
	if !slices.Equal(got, []string{names[want]}) {
		h.t.Errorf("last lighting sets with %q colors, want one with %s", got, names[want])
	}
}

func TestLastLightingIsOfTheActiveProfile(t *testing.T) {
	on := func(p byte) item { return event(proto.ProfileChanged{Profile: p}) }
	const ms = time.Millisecond
	const atOnce = -ms
	for _, c := range []struct {
		name string
		list bool
		stop time.Duration
		then []item
		want proto.LightPayload
	}{
		{"two profiles without lighting", true, 0,
			[]item{idleFor(100 * ms), on(2), idleFor(300 * ms), on(4)}, storedGreen()},
		{"back to the lit profile", true, 0,
			[]item{idleFor(100 * ms), on(2), idleFor(300 * ms), on(0)}, proto.LightPayload{}},
		{"both switches waiting to be read", false, 0,
			[]item{on(2), on(4)}, storedGreen()},
		{"stopping", true, 100 * ms,
			[]item{idleFor(300 * ms), on(4)}, storedGreen()},
		{"stopping with switches waiting to be read", false, atOnce,
			[]item{on(2), touch(3, true), on(4)}, storedGreen()},
	} {
		t.Run(c.name, func(t *testing.T) {
			test(t, func(h *harness) {
				a := newAudio(h, 50, prog("a", "Steam", 42))
				cfg := litConfig(t)
				h.lit(cfg)
				h.stored = map[byte]proto.LightPayload{2: storedBlue(), 4: storedGreen()}
				h.onPoll[3] = func() {
					if c.list {
						a.change(func(a *fakeAudio) { a.progs = append(a.progs, prog("b", "Opera", 100)) })
					}
					if c.stop > 0 {
						time.AfterFunc(c.stop, h.cancel)
					}
					h.push(c.then...)
					if c.stop == atOnce {
						h.cancel()
					}
				}
				h.onPoll[5] = h.cancel
				h.run(cfg)
				h.wantOneRest(h.pollTimes[3], c.want)
			})
		})
	}
}

func TestAStopDoesNotWaitForEventsWithoutEnd(t *testing.T) {
	test(t, func(h *harness) {
		cfg := litConfig(t)
		h.lit(cfg)
		var stopped time.Duration
		h.onPoll[3] = func() {
			for range 5000 {
				h.push(idleFor(500*time.Microsecond), touch(3, true))
			}
			stopped = time.Since(h.start)
			h.cancel()
		}
		h.run(cfg)
		if set := h.setAfter(stopped); set > stopped+confirmRead+frameGap {
			t.Errorf("the last lighting set %v after the stop, want at most %v", set-stopped, confirmRead)
		}
	})
}

func TestButtonsWorkWhileTheLastLightingWaits(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "Steam", 42))
		cfg := litConfig(t)
		h.lit(cfg)
		h.onPoll[3] = func() {
			a.change(func(a *fakeAudio) { a.progs = append(a.progs, prog("b", "Opera", 100)) })
			h.push(script(idleFor(50*time.Millisecond), event(proto.ProfileChanged{Profile: 2}),
				idleFor(50*time.Millisecond), tap(3))...)
		}
		h.onPoll[5] = h.cancel
		h.run(cfg)
		if len(h.downAt) != 1 {
			t.Fatalf("keys down at %v, want one", h.downAt)
		}
		if want := h.pollTimes[3] + 100*time.Millisecond; h.downAt[0] != want {
			t.Errorf("the button sent its key at %v, want %v", h.downAt[0], want)
		}
	})
}

func TestLastLightingWaitsForAHeldLockKey(t *testing.T) {
	test(t, func(h *harness) {
		a := newAudio(h, 50, prog("a", "Steam", 42))
		cfg := litConfig(t)
		h.lit(cfg)
		h.stored = map[byte]proto.LightPayload{2: storedBlue()}
		const from, to = 6300 * time.Millisecond, 7500 * time.Millisecond
		h.lockHeld = func() bool {
			at := time.Since(h.start)
			return at >= from && at < to
		}
		h.onPoll[3] = func() {
			a.change(func(a *fakeAudio) { a.progs = append(a.progs, prog("b", "Opera", 100)) })
			h.push(idleFor(100*time.Millisecond), event(proto.ProfileChanged{Profile: 2}))
		}
		h.onPoll[5] = h.cancel
		h.run(cfg)
		if h.pollTimes[3] != 6*time.Second {
			t.Fatalf("poll 3 at %v, want 6s", h.pollTimes[3])
		}
		if set := h.setAfter(6*time.Second + 1); set < to {
			t.Errorf("a lighting set at %v, while a lock key was held from %v to %v", set, from, to)
		}
		h.wantOneRest(6*time.Second, storedBlue())
	})
}

func TestLightingGoesOnWhileTheProgramsKeepChanging(t *testing.T) {
	for _, every := range []time.Duration{100, 300, 500, 700, 1000} {
		every *= time.Millisecond
		t.Run(every.String(), func(t *testing.T) {
			test(t, func(h *harness) {
				a := newAudio(h, 50, prog("a", "Steam", 42))
				cfg := litConfig(t)
				h.lit(cfg)
				h.busyAfterAList()
				n := 0
				var rename func()
				rename = func() {
					if h.ctx.Err() != nil {
						return
					}
					n++
					a.change(func(a *fakeAudio) { a.progs[0].Name = fmt.Sprintf("Song %d", n) })
					time.AfterFunc(every, rename)
				}
				time.AfterFunc(every, rename)
				h.onPoll[10] = h.cancel
				h.run(cfg)
				if len(h.listAt) < 10 {
					t.Fatalf("mixer lists at %v, want at least 10", h.listAt)
				}
				lists, sets := 0, 0
				for _, s := range h.log {
					switch {
					case strings.HasPrefix(s, "list "):
						if lists > 0 && sets == 0 {
							t.Errorf("no lighting set between the mixer lists at %v and %v", h.listAt[lists-1], h.listAt[lists])
						}
						lists, sets = lists+1, 0
					case strings.HasPrefix(s, "frame"):
						sets++
					}
				}
				h.wantLogged(0, "acknowledgement")
			})
		})
	}
}

func TestLastLightingOfAStopHasTheBrightnessThatWaits(t *testing.T) {
	on := func(p byte) item { return event(proto.ProfileChanged{Profile: p}) }
	bright := func(pct int) item { return event(proto.Brightness{Percent: pct}) }
	for _, c := range []struct {
		name    string
		earlier []item
		waiting []item
		want    proto.LightPayload
		reads   int
	}{
		{"of the lit profile", nil, []item{bright(50)}, scaledBy(storedGreen(), 50), 0},
		{"the last of two", nil, []item{bright(50), touch(3, true), bright(30)}, scaledBy(storedGreen(), 30), 0},
		{"of a profile seen before", []item{on(2), on(0)}, []item{on(2)}, scaledBy(storedBlue(), 60), 0},
		{"changed on a profile seen before", []item{on(2), bright(20), on(0)}, []item{on(2)}, scaledBy(storedBlue(), 20), 0},
		{"changed before the switch", []item{on(2), on(0)}, []item{bright(50), on(2)}, scaledBy(storedBlue(), 60), 0},
		{"changed after the switch", []item{on(2), on(0)}, []item{on(2), bright(30)}, scaledBy(storedBlue(), 30), 0},
		{"changed there and back", []item{on(2), on(0)}, []item{bright(50), on(2), on(0)}, scaledBy(storedGreen(), 50), 0},
		{"of a profile not seen before", nil, []item{bright(50), on(2)}, scaledBy(storedBlue(), 60), 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			test(t, func(h *harness) {
				cfg := litConfig(t)
				h.lit(cfg)
				h.stored = map[byte]proto.LightPayload{0: storedGreen(), 2: storedBlue()}
				h.brightOf = map[byte]int{2: 60}
				h.onPoll[3] = func() { h.push(c.earlier...) }
				reads := 0
				h.onPoll[5] = func() {
					reads = h.brightReads
					h.push(c.waiting...)
					h.cancel()
				}
				h.run(cfg)
				if got := h.frames[len(h.frames)-1].p; got != c.want {
					t.Errorf("the last lighting set has %v for A, want %v", rgb(&got, ledOf(action.A)), rgb(&c.want, ledOf(action.A)))
				}
				if n := h.brightReads - reads; n != c.reads {
					t.Errorf("%d reads of the stored lighting during the stop, want %d", n, c.reads)
				}
			})
		})
	}
}
