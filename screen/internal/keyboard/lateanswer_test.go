// SPDX-License-Identifier: GPL-2.0-or-later

package keyboard

import (
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type inSet struct{ set, bank int }

type lateAnswer struct {
	at time.Time
	of inSet
}

type lateBoard struct {
	*device.Fake
	late   map[inSet]time.Duration
	never  map[inSet]bool
	last   inSet
	wrote  time.Time
	queue  []lateAnswer
	read   map[inSet]bool
	early  []string
	starts []time.Time
}

func newLateBoard(late map[inSet]time.Duration) *lateBoard {
	return &lateBoard{Fake: &device.Fake{}, late: late, never: map[inSet]bool{}, read: map[inSet]bool{}}
}

func (b *lateBoard) WriteStream(f [64]byte) error {
	if b.last.bank != 0 && !b.read[b.last] && time.Since(b.wrote) < 100*time.Millisecond {
		b.early = append(b.early, fmt.Sprintf("after set %d bank %d", b.last.set, b.last.bank))
	}
	b.last.bank, b.wrote = int(f[1]), time.Now()
	if b.last.bank == 1 {
		b.last.set++
		b.starts = append(b.starts, b.wrote)
	}
	wait := 2 * time.Millisecond
	if d := b.late[b.last]; d > 0 {
		wait = d
	}
	if !b.never[b.last] {
		b.queue = append(b.queue, lateAnswer{b.wrote.Add(wait), b.last})
	}
	return b.Fake.WriteStream(f)
}

func (b *lateBoard) ReadStream(wait time.Duration) ([64]byte, error) {
	next := -1
	for i, a := range b.queue {
		if next < 0 || a.at.Before(b.queue[next].at) {
			next = i
		}
	}
	if next < 0 || time.Until(b.queue[next].at) > wait {
		time.Sleep(wait)
		return [64]byte{}, device.ErrTimeout
	}
	a := b.queue[next]
	b.queue = append(b.queue[:next], b.queue[next+1:]...)
	time.Sleep(time.Until(a.at))
	b.read[a.of] = true
	return lightAck(byte(a.of.bank)), nil
}

func nextSet(k *KB) error {
	time.Sleep(33 * time.Millisecond)
	for !k.LightsReady() {
		time.Sleep(33 * time.Millisecond)
	}
	return k.StreamLights(new(proto.LightPayload))
}

func TestStreamLightsDropsAnAnswerThatComesTooLate(t *testing.T) {
	for bank := 1; bank <= 6; bank++ {
		for _, late := range []time.Duration{101 * time.Millisecond, 135 * time.Millisecond, 145 * time.Millisecond, 146 * time.Millisecond, 147 * time.Millisecond, 200 * time.Millisecond, 310 * time.Millisecond, 390 * time.Millisecond} {
			t.Run(fmt.Sprintf("bank %d after %v", bank, late), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					b := newLateBoard(map[inSet]time.Duration{{1, bank}: late})
					k := New(b)
					start := time.Now()
					err := k.StreamLights(new(proto.LightPayload))
					if want := fmt.Sprintf("keyboard: lighting bank %d acknowledgement: %v", bank, device.ErrTimeout); err == nil || err.Error() != want {
						t.Errorf("err = %v, want %s", err, want)
					}
					for _, reopens := range []error{ErrStreamStalled, device.ErrDisconnected, device.ErrClosed} {
						if errors.Is(err, reopens) {
							t.Errorf("err = %v, which opens the keyboard again", err)
						}
					}
					if errors.Is(err, ErrStreamSilent) {
						t.Errorf("err = %v, but five banks were answered", err)
					}
					if took := time.Since(start); took > 115*time.Millisecond {
						t.Errorf("the set held the loop for %v", took)
					}
					for set := 2; set <= 30; set++ {
						if err := nextSet(k); err != nil {
							t.Errorf("set %d: %v", set, err)
						}
					}
					if len(b.early) > 0 {
						t.Errorf("written on before their own answer: %v", b.early)
					}
					if rest := b.starts[1].Sub(b.starts[0]); rest > max(late, 120*time.Millisecond)+100*time.Millisecond {
						t.Errorf("the next set came %v after the one with the late answer", rest)
					}
					if n := len(b.Frames()); n != 180 {
						t.Errorf("%d frames written, want 180", n)
					}
				})
			})
		}
	}
}

func TestLateAnswerNextToTheOneOfALaterSet(t *testing.T) {
	for late := 101 * time.Millisecond; late < 400*time.Millisecond; late += time.Millisecond {
		synctest.Test(t, func(t *testing.T) {
			b := newLateBoard(map[inSet]time.Duration{{1, 1}: late})
			k := New(b)
			k.StreamLights(new(proto.LightPayload))
			for range 12 {
				if err := nextSet(k); err != nil {
					t.Errorf("late by %v: %v", late, err)
				}
			}
			if len(b.early) > 0 {
				t.Errorf("late by %v: written on before their own answer: %v", late, b.early)
			}
		})
	}
}

func TestAnswerThatNeverComes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newLateBoard(nil)
		b.never[inSet{1, 4}] = true
		k := New(b)
		k.StreamLights(new(proto.LightPayload))
		for range 3 {
			if err := nextSet(k); err != nil {
				t.Error(err)
			}
		}
		if rest := b.starts[1].Sub(b.starts[0]); rest < 400*time.Millisecond || rest > 450*time.Millisecond {
			t.Errorf("the next set came after %v, want 0.4 s after the bank that wasn't answered", rest)
		}
		if rest := b.starts[2].Sub(b.starts[1]); rest > 50*time.Millisecond {
			t.Errorf("the set after that came after %v", rest)
		}
	})
}

func TestAnswersOfASilentSetAreDroppedMuchLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		late := map[inSet]time.Duration{}
		for bank := 1; bank <= 6; bank++ {
			late[inSet{1, bank}] = 900 * time.Millisecond
		}
		b := newLateBoard(late)
		k := New(b)
		if err := k.StreamLights(new(proto.LightPayload)); !errors.Is(err, ErrStreamSilent) {
			t.Fatalf("err = %v, want ErrStreamSilent", err)
		}
		time.Sleep(2500 * time.Millisecond)
		for range 2 {
			if err := nextSet(k); err != nil {
				t.Error(err)
			}
		}
		if len(b.early) > 0 {
			t.Errorf("written on before their own answer: %v", b.early)
		}
	})
}

func TestAnswersInTimeAreNotMissed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newLateBoard(map[inSet]time.Duration{{1, 2}: 39 * time.Millisecond, {1, 6}: 99 * time.Millisecond})
		if err := New(b).StreamLights(new(proto.LightPayload)); err != nil {
			t.Fatal(err)
		}
	})
}

func TestLateAnswersDuringTheNextBankEndTheSilence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newLateBoard(map[inSet]time.Duration{})
		k := New(b)
		for set := 1; set <= 4; set++ {
			for bank := 1; bank <= 5; bank++ {
				b.late[inSet{set, bank}] = 150 * time.Millisecond
			}
			b.never[inSet{set, 6}] = true
			err := nextSet(k)
			if !errors.Is(err, device.ErrTimeout) || errors.Is(err, ErrStreamSilent) || k.LightsSilentFor() != 0 {
				t.Errorf("set %d: %v, silent for %v", set, err, k.LightsSilentFor())
			}
			if k.LightsReady() || len(b.early) != 0 {
				t.Fatal("the sixth bank still owes an answer")
			}
			if set > 1 && b.starts[set-1].Sub(b.starts[set-2]) < 900*time.Millisecond {
				t.Error("the next set started too soon")
			}
		}
	})
}

func TestAnAnswerWhileDrainingAlsoEndsTheSilence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newLateBoard(map[inSet]time.Duration{{1, 5}: 201 * time.Millisecond})
		for _, bank := range []int{1, 2, 3, 4, 6} {
			b.never[inSet{1, bank}] = true
		}
		k := New(b)
		err := k.StreamLights(new(proto.LightPayload))
		if !errors.Is(err, device.ErrTimeout) || errors.Is(err, ErrStreamSilent) || k.LightsSilentFor() != 0 {
			t.Errorf("after the last read: %v, silent for %v", err, k.LightsSilentFor())
		}
		if k.LightsReady() {
			t.Error("the next set can start while five answers are missing")
		}
	})
}
