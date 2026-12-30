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

type lateAnswer struct {
	at        time.Time
	bank, set int
}

type lateBoard struct {
	*device.Fake
	late  map[[2]int]time.Duration
	set   int
	bank  int
	queue []lateAnswer
	read  map[[2]int]bool
	early []string
}

func (b *lateBoard) WriteStream(f [64]byte) error {
	last := [2]int{b.set, b.bank}
	if b.bank != 0 && !b.read[last] && b.late[last] == 0 {
		b.early = append(b.early, fmt.Sprintf("set %d bank %d", b.set, b.bank))
	}
	if b.bank = int(f[1]); b.bank == 1 {
		b.set++
	}
	wait := 2 * time.Millisecond
	if d := b.late[[2]int{b.set, b.bank}]; d > 0 {
		wait = d
	}
	b.queue = append(b.queue, lateAnswer{time.Now().Add(wait), b.bank, b.set})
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
	b.read[[2]int{a.set, a.bank}] = true
	return lightAck(byte(a.bank)), nil
}

func TestStreamLightsDropsAnAnswerThatComesTooLate(t *testing.T) {
	for bank := 1; bank <= 6; bank++ {
		for _, late := range []time.Duration{101 * time.Millisecond, 135 * time.Millisecond, 200 * time.Millisecond, 310 * time.Millisecond} {
			t.Run(fmt.Sprintf("bank %d after %v", bank, late), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					b := &lateBoard{Fake: &device.Fake{}, late: map[[2]int]time.Duration{{1, bank}: late}, read: map[[2]int]bool{}}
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
					for set := 2; set <= 12; set++ {
						time.Sleep(33 * time.Millisecond)
						if err := k.StreamLights(new(proto.LightPayload)); err != nil {
							t.Errorf("set %d: %v", set, err)
						}
					}
					if len(b.early) > 0 {
						t.Errorf("written on before their own answer: %v", b.early)
					}
					if n := len(b.Frames()); n != 72 {
						t.Errorf("%d frames written, want 72", n)
					}
				})
			})
		}
	}
}

func TestAnswersOfASilentSetAreDroppedMuchLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &lateBoard{Fake: &device.Fake{}, late: map[[2]int]time.Duration{}, read: map[[2]int]bool{}}
		for bank := 1; bank <= 6; bank++ {
			b.late[[2]int{1, bank}] = 900 * time.Millisecond
		}
		k := New(b)
		if err := k.StreamLights(new(proto.LightPayload)); !errors.Is(err, ErrStreamSilent) {
			t.Fatalf("err = %v, want ErrStreamSilent", err)
		}
		time.Sleep(2500 * time.Millisecond)
		for range 2 {
			if err := k.StreamLights(new(proto.LightPayload)); err != nil {
				t.Error(err)
			}
		}
		if len(b.early) > 0 || !k.lateUntil.IsZero() {
			t.Errorf("written on before their own answer: %v; late answers until %v", b.early, k.lateUntil)
		}
	})
}

func TestAnswersInTimeAreNotMissed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &lateBoard{Fake: &device.Fake{}, late: map[[2]int]time.Duration{{1, 2}: 39 * time.Millisecond, {1, 6}: 99 * time.Millisecond}, read: map[[2]int]bool{}}
		if err := New(b).StreamLights(new(proto.LightPayload)); err != nil {
			t.Fatal(err)
		}
	})
}
