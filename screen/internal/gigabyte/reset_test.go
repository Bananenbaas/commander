// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	fansCycling   = "cc 25 20 00000000000000 00 04 5a 00 00 00 00 00 00000000 bc02 f401 0000 0000 07"
	fansPulsing   = "cc 25 20 00000000000000 00 02 5a 00 00 00 ff 00 00000000 2003 2003 c8"
	fansRed       = "cc 25 20 00000000000000 00 01 5a 00 00 00 ff"
	slotsRed      = "cc 23 08 00000000000000 00 01 5a 00 00 00 ff"
	slotsCycling  = "cc 23 08 00000000000000 00 04 5a 00 00 00 00 00 00000000 bc02 f401 0000 0000 07"
	everyRegister = "cc 28 ff"
)

func theReset() []string {
	return []string{"cc 20", "cc 21", "cc 22", "cc 23", "cc 24", "cc 25", "cc 26", "cc 27", everyRegister}
}

func afterReset(rest ...string) []string {
	return slices.Concat([]string{"cc 60"}, theReset(), rest)
}

func moving(t *testing.T, id string, e Effect) ZoneLook {
	t.Helper()
	l := one(t, id, red)
	l.Look.Effect = e
	return l
}

func (b *bench) wantLast(want ...string) {
	b.t.Helper()
	wantSent(b.t, b.devices[len(b.devices)-1], want...)
}

func (b *bench) closeFusion() {
	b.t.Helper()
	b.fusion = false
	b.run(4 * time.Second)
}

func TestAMovingEffectAtTheStartComesAfterAReset(t *testing.T) {
	for effect, packet := range map[Effect]string{EffectCycle: fansCycling, EffectBreathing: fansPulsing} {
		b := newBench(t, moving(t, "d_led", effect))
		b.start()
		b.want(1, inUse)
		b.wantLast(afterReset("cc 32", packet, "cc 28 20")...)
		b.run(time.Hour)
		b.want(1, inUse)
	}
}

func TestTheFirstMovingEffectCarriesTheReset(t *testing.T) {
	b := newBench(t, one(t, "d_led", red), one(t, "pcie", red))
	b.start()
	b.wantLast("cc 60", "cc 32", fansRed, slotsRed, "cc 28 28")
	b.save()
	b.wantLast("cc 60", "cc 32", fansRed, slotsRed, "cc 28 28")

	b.looks = []ZoneLook{one(t, "d_led", red), moving(t, "pcie", EffectCycle)}
	if out := b.save(); !out.Sent || out.Status != inUse {
		t.Errorf("a save answered %+v", out)
	}
	b.wantLast(afterReset("cc 32", fansRed, slotsCycling, "cc 28 28")...)
	b.save()
	b.wantLast("cc 60", "cc 32", fansRed, slotsCycling, "cc 28 28")
	b.want(4, inUse)
}

func TestOffNeedsNoReset(t *testing.T) {
	b := newBench(t, moving(t, "pcie", EffectOff))
	b.start()
	b.wantLast("cc 60", "cc 23 08 00000000000000 00 01 5a", "cc 28 08")
}

func TestOneResetAfterEachResume(t *testing.T) {
	b := newBench(t, moving(t, "d_led", EffectCycle))
	b.start()
	for range 2 {
		b.now = b.now.Add(time.Hour)
		b.event(events{resumed: true})
		b.wantLast(afterReset("cc 32", fansCycling, "cc 28 20")...)
		b.save()
		b.wantLast("cc 60", "cc 32", fansCycling, "cc 28 20")
	}
	b.want(5, inUse)
}

func TestOneResetWhenTheControllerComesBack(t *testing.T) {
	b := newBench(t, moving(t, "d_led", EffectCycle))
	b.start()
	b.absent = true
	b.event(events{changed: true})
	b.run(time.Minute)
	b.absent = false
	b.event(events{changed: true})
	b.want(2, inUse)
	b.wantLast(afterReset("cc 32", fansCycling, "cc 28 20")...)
	b.event(events{changed: true})
	b.run(time.Minute)
	b.save()
	b.want(3, inUse)
	b.wantLast("cc 60", "cc 32", fansCycling, "cc 28 20")
}

func TestRGBFusionTakesTheResetOver(t *testing.T) {
	plain := []string{"cc 60", "cc 32", fansCycling, "cc 28 20"}
	cycle := moving(t, "d_led", EffectCycle)

	t.Run("open at the start", func(t *testing.T) {
		b := newBench(t, cycle)
		b.fusion = true
		b.start()
		b.closeFusion()
		b.want(1, inUse)
		b.wantLast(plain...)
	})
	t.Run("in the background at the start", func(t *testing.T) {
		b := newBench(t, cycle)
		b.hidden = true
		b.start()
		b.want(1, inUse)
		b.wantLast(plain...)
	})
	t.Run("a logon program at the start", func(t *testing.T) {
		b := newBench(t, cycle)
		b.helper = "SelLed.exe"
		b.start()
		b.helper = ""
		b.run(4 * time.Second)
		b.want(1, inUse)
		b.wantLast(plain...)
	})
	t.Run("opened later", func(t *testing.T) {
		b := newBench(t, one(t, "d_led", red))
		b.start()
		b.fusion = true
		b.run(4 * time.Second)
		b.closeFusion()
		b.looks = []ZoneLook{cycle}
		b.save()
		b.want(3, inUse)
		b.wantLast(plain...)
	})
	t.Run("open while the PC resumes and the controller comes back", func(t *testing.T) {
		b := newBench(t, cycle)
		b.fusion = true
		b.start()
		b.absent = true
		b.event(events{changed: true})
		b.run(10 * time.Second)
		b.absent = false
		b.event(events{resumed: true, changed: true})
		b.run(10 * time.Second)
		b.closeFusion()
		b.want(1, inUse)
		b.wantLast(plain...)
	})
	t.Run("a resume after it closed", func(t *testing.T) {
		b := newBench(t, cycle)
		b.fusion = true
		b.start()
		b.closeFusion()
		b.event(events{resumed: true})
		b.want(2, inUse)
		b.wantLast(afterReset("cc 32", fansCycling, "cc 28 20")...)
	})
	t.Run("in the background since before the resume", func(t *testing.T) {
		b := newBench(t, cycle)
		b.hidden = true
		b.start()
		b.run(time.Minute)
		b.event(events{resumed: true})
		b.want(2, inUse)
		b.wantLast(afterReset("cc 32", fansCycling, "cc 28 20")...)
	})
}

func TestRGBFusionStartsDuringASendWithAReset(t *testing.T) {
	for _, c := range []struct{ look, reports int }{{3, 1}, {4, 13}} {
		b := newBench(t, moving(t, "d_led", EffectCycle))
		b.fusionAt = c.look
		b.start()
		b.want(1, left)
		if b.reports() != c.reports {
			t.Errorf("seen at look %d: %d reports sent, want %d", c.look, b.reports(), c.reports)
		}
		b.fusionAt = 0
		b.run(6 * time.Second)
		b.want(2, inUse)
		b.wantLast("cc 60", "cc 32", fansCycling, "cc 28 20")
	}
}

func TestAResetThatFailsHalfwayStartsAgain(t *testing.T) {
	whole := afterReset("cc 32", fansCycling, slotsRed, "cc 28 28")
	for n := 1; n <= len(whole); n++ {
		b := newBench(t, moving(t, "d_led", EffectCycle), one(t, "pcie", red))
		b.failSet = n
		b.start()
		b.want(1, silent)
		b.wantLast(whole[:n]...)
		b.failSet = 0
		b.run(3 * time.Second)
		b.want(2, inUse)
		b.wantLast(whole...)
		b.save()
		b.wantLast("cc 60", "cc 32", fansCycling, slotsRed, "cc 28 28")
	}
}

func TestAFailureAfterTheResetWasDoneNeedsNoNewOne(t *testing.T) {
	b := newBench(t, moving(t, "d_led", EffectCycle))
	b.start()
	b.failSet = 3
	b.save()
	b.want(2, silent)
	b.failSet = 0
	b.run(3 * time.Second)
	b.want(3, inUse)
	b.wantLast("cc 60", "cc 32", fansCycling, "cc 28 20")
}

func TestAnUnknownLastLookDoesNotRepeatTheReset(t *testing.T) {
	b := newBench(t, moving(t, "d_led", EffectCycle))
	running := b.o.d.Running
	b.o.d.Running = func(names []string) (map[string]bool, error) {
		m, err := running(names)
		if b.lookCount == 4 {
			err = errors.New("no list")
		}
		return m, err
	}
	b.start()
	b.wantLast(afterReset("cc 32", fansCycling, "cc 28 20")...)
	b.run(3 * time.Second)
	b.want(2, inUse)
	b.wantLast("cc 60", "cc 32", fansCycling, "cc 28 20")
}

func TestTheLogNamesTheReset(t *testing.T) {
	b := newBench(t, moving(t, "d_led", EffectCycle))
	b.start()
	b.save()
	if n := strings.Count(strings.Join(b.log, "\n"), "after a reset"); n != 1 {
		t.Errorf("logged %d times:\n%s", n, strings.Join(b.log, "\n"))
	}
}

func packetOf(t *testing.T, start string) packet {
	t.Helper()
	return packet(report(t, start))
}

func TestTheResetPassesOnlyWholeAndInOrder(t *testing.T) {
	reset := theReset()
	b, f := ready(t)
	for range 2 {
		for _, p := range reset {
			if err := b.send(packetOf(t, p)); err != nil {
				t.Fatalf("%s: %v", p, err)
			}
		}
	}
	wantSent(t, f, slices.Concat(reset, reset)...)

	for sent := 0; sent <= len(reset); sent++ {
		next := reset[sent%len(reset)]
		for _, p := range reset {
			b, f := ready(t)
			for _, before := range reset[:sent] {
				if err := b.send(packetOf(t, before)); err != nil {
					t.Fatal(err)
				}
			}
			err := b.send(packetOf(t, p))
			if (err == nil) != (p == next) || err != nil && !errors.Is(err, ErrRefused) {
				t.Errorf("%s after %d packets of the reset: %v", p, sent, err)
			}
			if err != nil && len(f.Sent) != sent {
				t.Errorf("%s reached the controller", p)
			}
		}
	}
}

func TestAnythingInBetweenEndsTheReset(t *testing.T) {
	for _, between := range []string{"cc 60", "cc 32", slotsRed, "cc 28 08"} {
		b, _ := ready(t)
		for _, p := range theReset()[:8] {
			if err := b.send(packetOf(t, p)); err != nil {
				t.Fatal(err)
			}
		}
		if err := b.send(packetOf(t, between)); err != nil {
			t.Fatal(err)
		}
		if err := b.send(packetOf(t, everyRegister)); !errors.Is(err, ErrRefused) {
			t.Errorf("%s after %s: %v", everyRegister, between, err)
		}
	}
	b, f := ready(t)
	f.SetErr, f.FailSet = errors.New("gone"), 8
	for _, p := range theReset()[:8] {
		_ = b.send(packetOf(t, p))
	}
	if err := b.send(packetOf(t, everyRegister)); !errors.Is(err, ErrRefused) {
		t.Errorf("%s after a packet that failed: %v", everyRegister, err)
	}
}

func TestEveryChangedByteOfTheResetIsRefused(t *testing.T) {
	reset := theReset()
	for n, start := range reset {
		p := packetOf(t, start)
		b, f := ready(t)
		for i := range p {
			for v := range 256 {
				q := p
				q[i] = byte(v)
				b.resetSent = n
				alone := check(q[:]) == nil
				if passed := b.send(q) == nil; passed != (q == p || alone) {
					t.Errorf("% x passed %v after %d packets of the reset", q, passed, n)
				}
			}
		}
		f.Sent = nil
	}
}

func TestABadLookIsRefusedBeforeTheReset(t *testing.T) {
	b := newBench(t, moving(t, "d_led", EffectCycle), ZoneLook{Zone: master(t).Zones[2], Look: Look{Effect: "wave", Brightness: 100, Speed: 3}})
	b.start()
	b.want(1, silent)
	b.wantLast("cc 60")
}
