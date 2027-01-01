// SPDX-License-Identifier: GPL-2.0-or-later

package unit

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

func threeChannels() layout.Unit { return comet("one", "two", "three") }

func withLights(zones ...string) Status {
	return Status{Connected: true, Read: Readings{Lights: &Lights{Zones: zones}}}
}

func emptyOf(u layout.Unit) string {
	var out []string
	part, _ := u.Lighting()
	for _, z := range part.Zones {
		if z.Empty {
			out = append(out, z.ID)
		}
	}
	return strings.Join(out, " ")
}

func (r *rig) empty(what, want string) {
	r.t.Helper()
	if got := emptyOf(r.instance(cometID).View().Unit); got != want {
		r.t.Errorf("%s: %q have no lights, want %q", what, got, want)
	}
}

func (r *rig) kept(what string, times int, want string) {
	r.t.Helper()
	synctest.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.remembered) != times {
		r.t.Fatalf("%s: remembered %d times, want %d", what, len(r.remembered), times)
	}
	if got := emptyOf(r.remembered[times-1]); got != want {
		r.t.Errorf("%s: remembered that %q have no lights, want %q", what, got, want)
	}
}

func TestChannelsWithoutLights(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		first := r.link("one")
		first.first = Status{}
		r.found(threeChannels(), first)
		r.empty("nobody knows yet", "")
		r.kept("nobody knows yet", 1, "")
		before := r.instance(cometID).View()
		first.says(withLights("one"))
		r.empty("ready with one", "two three")
		r.kept("ready with one", 2, "two three")
		if got := emptyOf(before.Unit); got != "" {
			t.Errorf("a view from before changed: %q", got)
		}
		first.says(withLights("one"))
		r.kept("the same again", 2, "two three")

		first.says(Status{Held: true})
		r.empty("held", "two three")
		first.says(Status{Refusal: device.Refusal{Kind: device.Silent}})
		r.empty("silent", "two three")
		r.devs.Gone(cometID)
		r.empty("away", "two three")

		second := r.link("two")
		second.first = Status{}
		r.found(threeChannels(), second)
		r.empty("found again", "two three")
		r.kept("found again", 3, "two three")
		second.says(withLights("one", "two", "three", "nine"))
		r.empty("lights on all", "")
		r.kept("lights on all", 4, "")
		second.says(withLights())
		r.empty("lights on none", "one two three")
		r.kept("lights on none", 5, "one two three")
	})
}

func TestChannelsWithoutLightsAfterARestart(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		link := r.link("one")
		link.first = withLights("two")
		r.found(threeChannels(), link)
		r.empty("ready", "one three")
		last := r.remembered[len(r.remembered)-1]
		times := len(r.remembered)
		r.reg.Stop(module.StopWait)

		reg, err := module.NewRegistry(nil, module.Settings{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.connect(reg)
		r.devs.Remembered([]layout.Unit{last})
		time.Sleep(time.Minute)
		r.empty("after a restart", "one three")
		r.kept("after a restart", times, "one three")
		again := r.link("two")
		again.first = Status{Held: true}
		r.found(threeChannels(), again)
		r.empty("held after a restart", "one three")
	})
}

func TestAFirstStartWithTheMakersProgramOpen(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		link := r.link("one")
		link.first = Status{Held: true}
		r.found(threeChannels(), link)
		r.empty("held from the start", "")
		r.kept("held from the start", 1, "")
	})
}

func TestADeviceThatNeverTellsAboutItsLights(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.found(threeChannels(), r.link("one"))
		r.empty("ready", "")
		r.kept("ready", 1, "")
	})
}

func (r *rig) untilStopped() (stopped bool, after time.Duration) {
	r.t.Helper()
	in, start := r.instance(cometID), time.Now()
	stopped = in.Stop(module.StopWait)
	return stopped, time.Since(start)
}

func TestASlowDiskHoldsUpNoLighting(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.light(cometID, desktop, lit("one", "#FF0000"))
		link := r.link("one")
		link.first = Status{}
		r.found(dataDevice(cometID, "lighting_controller", "one", "two", "three"), link)
		r.set(func() { r.rememberTakes = 20 * time.Second })
		start := time.Now()
		link.says(withLights("one"))
		r.light(cometID, desktop, lit("one", "#00FF00"))
		sent, _ := r.send(cometID, desktop)
		if took := time.Since(start); !sent || took != 0 {
			t.Errorf("a save while the disk is slow: sent %v after %v", sent, took)
		}
		r.wants("while the disk is slow", link, "one=color[#FF0000]@80", "one=color[#00FF00]@80")
		if stopped, after := r.untilStopped(); !stopped || after > time.Second {
			t.Errorf("turned off while the disk is slow: %v after %v", stopped, after)
		}
		time.Sleep(time.Minute)
		r.kept("once the disk is done", 2, "two three")
	})
}

func TestTheLightsAreKeptBeforeADeviceHasStopped(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		link := r.link("one")
		link.first = Status{}
		r.found(threeChannels(), link)
		r.set(func() { r.rememberTakes = 300 * time.Millisecond })
		link.says(withLights("one"))
		if stopped, after := r.untilStopped(); !stopped || after != 300*time.Millisecond {
			t.Errorf("turned off during the write: %v after %v", stopped, after)
		}
		r.kept("when it has stopped", 2, "two three")
	})
}

func TestLightsThatAreNotRemembered(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		link := r.link("one")
		link.first = Status{}
		r.found(threeChannels(), link)
		r.set(func() { r.rememberErr = errNo })
		link.says(withLights("one"))
		r.empty("while the file can't be written", "two three")
		if n := r.logged("not remembered"); n != 1 {
			t.Errorf("logged %d times", n)
		}
	})
}
