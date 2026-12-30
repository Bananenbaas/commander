// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"fmt"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type pausedStream struct {
	*device.Fake
	from, to time.Time
	queue    []time.Time
	banks    []byte
}

func (s *pausedStream) WriteStream(f [64]byte) error {
	at := time.Now().Add(2 * time.Millisecond)
	if at.After(s.from) && at.Before(s.to) {
		at = s.to
	}
	s.queue, s.banks = append(s.queue, at), append(s.banks, f[1])
	return nil
}

func (s *pausedStream) ReadStream(wait time.Duration) ([64]byte, error) {
	if len(s.queue) == 0 || time.Until(s.queue[0]) > wait {
		time.Sleep(wait)
		return [64]byte{}, device.ErrTimeout
	}
	time.Sleep(time.Until(s.queue[0]))
	f := [64]byte{0x32, s.banks[0]}
	s.queue, s.banks = s.queue[1:], s.banks[1:]
	return f, nil
}

type pausedKB struct {
	*fakeKB
	lights  *keyboard.KB
	pressAt time.Time
}

func (k *pausedKB) NextEvent(timeout time.Duration) (any, error) {
	if !k.pressAt.IsZero() && time.Until(k.pressAt) <= timeout {
		time.Sleep(time.Until(k.pressAt))
		k.h.push(tap(3)...)
		k.pressAt = time.Time{}
	}
	return k.fakeKB.NextEvent(timeout)
}

func (k pausedKB) StreamLights(p *proto.LightPayload) error {
	k.enter("StreamLights")
	defer k.leave()
	k.h.streamAt = append(k.h.streamAt, time.Since(k.h.start))
	return k.lights.StreamLights(p)
}

func (k pausedKB) LightsReady() bool {
	k.enter("LightsReady")
	defer k.leave()
	return k.lights.LightsReady()
}

func (k pausedKB) LightsSilentFor() time.Duration { return k.lights.LightsSilentFor() }

const (
	pauseAt = 5 * time.Second
	forGood = time.Hour
)

func (h *harness) pausedFor(pause time.Duration, pressAt time.Time) (sets []time.Duration) {
	h.t.Helper()
	cfg := litConfig(h.t)
	h.lit(cfg)
	s := &pausedStream{Fake: &device.Fake{}, from: h.start.Add(pauseAt), to: h.start.Add(pauseAt + pause)}
	d := h.deps()
	open := d.Open
	d.Open = func() (Keyboard, error) {
		kb, err := open()
		if err != nil {
			return nil, err
		}
		return &pausedKB{kb.(*fakeKB), keyboard.New(s), pressAt}, nil
	}
	time.AfterFunc(pauseAt+12*time.Second, h.cancel)
	if err := Run(h.ctx, cfg, d); err != nil {
		h.t.Fatal(err)
	}
	if h.opened != 1 {
		h.t.Errorf("the keyboard was opened %d times", h.opened)
	}
	for _, at := range h.streamAt {
		if at >= pauseAt-frameGap && at < pauseAt+11*time.Second {
			sets = append(sets, at-pauseAt)
		}
	}
	return sets
}

func firstAfter(sets []time.Duration, at time.Duration) (time.Duration, bool) {
	for _, s := range sets {
		if s >= at {
			return s, true
		}
	}
	return 0, false
}

func TestLightingAfterAPauseOfTheKeyboard(t *testing.T) {
	for _, c := range []struct {
		pause, back time.Duration
		during      int
	}{
		{90 * time.Millisecond, 150 * time.Millisecond, 0},
		{300 * time.Millisecond, 100 * time.Millisecond, 0},
		{700 * time.Millisecond, 100 * time.Millisecond, 0},
		{900 * time.Millisecond, 100 * time.Millisecond, 0},
		{1500 * time.Millisecond, 200 * time.Millisecond, 1},
		{2 * time.Second, 700 * time.Millisecond, 2},
	} {
		t.Run(fmt.Sprint(c.pause), func(t *testing.T) {
			test(t, func(h *harness) {
				sets := h.pausedFor(c.pause, time.Time{})
				back, ok := firstAfter(sets, c.pause)
				if !ok || back-c.pause > c.back {
					h.t.Errorf("the first set after the pause came %v after it, want at most %v", back-c.pause, c.back)
				}
				silent := 0
				for i, at := range sets[1:] {
					if at > frameGap && at < c.pause {
						silent++
					}
					if gap := at - sets[i]; at > back+time.Second && gap > frameGap+20*time.Millisecond {
						h.t.Errorf("the lighting stood still for %v at %v", gap, at)
					}
				}
				if silent > c.during {
					h.t.Errorf("%d sets were sent during the pause, want at most %d: %v", silent, c.during, sets)
				}
				h.wantLogged(0, "opening it again")
			})
		})
	}
}

func TestKeyboardThatStaysSilent(t *testing.T) {
	test(t, func(h *harness) {
		sets := h.pausedFor(forGood, time.Time{})
		var gaps []time.Duration
		for i := 1; i < len(sets); i++ {
			if sets[i] > frameGap {
				gaps = append(gaps, sets[i]-sets[i-1])
			}
		}
		if len(gaps) < 4 {
			h.t.Fatalf("the sets came %v apart, want at least 5 sets", gaps)
		}
		for _, gap := range gaps[:2] {
			if gap < 900*time.Millisecond || gap > time.Second {
				h.t.Errorf("a set came %v after the one before, want about 0.9 s before the long rest", gap)
			}
		}
		for _, gap := range gaps[2:] {
			if gap < 600*time.Millisecond+quietGap || gap > 700*time.Millisecond+quietGap {
				h.t.Errorf("a set came %v after the one before, want 0.6 s and the long rest", gap)
			}
		}
		h.wantLogged(1, "the keyboard stopped answering")
		h.wantLogged(0, "opening it again")
	})
}

func TestPressDuringAPauseOfTheKeyboard(t *testing.T) {
	for _, pressed := range []time.Duration{100, 650, 700, 900, 1200, 1490, 1650, 2300, 3000} {
		pressed *= time.Millisecond
		t.Run(fmt.Sprint(pressed), func(t *testing.T) {
			test(t, func(h *harness) {
				sets := h.pausedFor(forGood, h.start.Add(pauseAt+pressed))
				if len(h.downAt) != 1 {
					h.t.Fatalf("%d keys went down", len(h.downAt))
				}
				waited := h.downAt[0] - pauseAt - pressed
				limit := 110 * time.Millisecond
				for _, at := range sets {
					if pressed >= at && pressed < at+600*time.Millisecond {
						limit = at + 610*time.Millisecond - pressed
					}
				}
				if waited < 0 || waited > limit {
					h.t.Errorf("the press waited %v, want at most %v; the sets came at %v", waited, limit, sets)
				}
			})
		})
	}
}

func TestStopDuringAPauseOfTheKeyboard(t *testing.T) {
	for _, at := range []time.Duration{300, 650, 900, 1700} {
		at *= time.Millisecond
		t.Run(fmt.Sprint(at), func(t *testing.T) {
			test(t, func(h *harness) {
				stopped := pauseAt + at
				time.AfterFunc(stopped, h.cancel)
				h.pausedFor(forGood, time.Time{})
				if took := time.Since(h.start) - stopped; took > 1800*time.Millisecond {
					h.t.Errorf("the loop ended %v after the stop", took)
				}
				if last := h.streamAt[len(h.streamAt)-1]; last < stopped {
					h.t.Errorf("the last lighting set went out %v before the stop", stopped-last)
				}
			})
		})
	}
}
