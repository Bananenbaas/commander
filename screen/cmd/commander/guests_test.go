// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/secondfile"
)

type endFake struct {
	mu     *sync.Mutex
	began  time.Time
	takes  time.Duration
	hangs  bool
	frees  bool
	events []string
	name   string
	all    *[]string
}

func (f *endFake) event(what string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	*f.all = append(*f.all, fmt.Sprintf("%s %s after %v", f.name, what, time.Since(f.began)))
}

func (f *endFake) end(wait time.Duration) bool {
	f.event(fmt.Sprintf("asked for %v", wait))
	if f.hangs && !(f.frees && time.Since(f.began) >= guestdevices.StopWait/8) || f.takes > wait {
		time.Sleep(wait)
		return false
	}
	time.Sleep(f.takes)
	return true
}

func (f *endFake) Pause(wait time.Duration) bool { return f.end(wait) }
func (f *endFake) Resume()                       { f.event("starts") }
func (f *endFake) IsRunning() bool               { return true }

func TestTheProgramAndTheDevicesEndTogether(t *testing.T) {
	for name, c := range map[string]struct {
		devices, program *endFake
		isRunning        bool
		want             bool
		took             time.Duration
		asked            int
	}{
		"all well":                            {&endFake{takes: 200 * time.Millisecond}, &endFake{takes: 300 * time.Millisecond}, true, true, 300 * time.Millisecond, 1},
		"the program is slow":                 {&endFake{}, &endFake{takes: 7 * time.Second}, true, true, 7 * time.Second, 1},
		"a device hangs and the program ends": {&endFake{hangs: true, frees: true}, &endFake{takes: time.Second}, true, true, 5 * time.Second, 2},
		"one of the others hangs":             {&endFake{hangs: true}, &endFake{}, true, false, 6 * time.Second, 2},
		"one hangs and no program runs":       {&endFake{hangs: true}, &endFake{}, false, false, 5 * time.Second, 1},
		"the program never ends":              {&endFake{}, &endFake{hangs: true}, true, false, 8 * time.Second, 1},
		"nothing ends":                        {&endFake{hangs: true}, &endFake{hangs: true}, true, false, 8 * time.Second, 1},
	} {
		synctest.Test(t, func(t *testing.T) {
			var asked []string
			c.devices.mu, c.program.mu = &sync.Mutex{}, &sync.Mutex{}
			c.devices.began, c.program.began = time.Now(), time.Now()
			c.devices.name, c.devices.all = "devices", &asked
			c.program.name, c.program.all = "program", new([]string)
			got := guestdevices.StopTogether(c.devices.end, func() bool { return c.program.end(guestdevices.StopWait) }, c.isRunning)
			if took := time.Since(c.devices.began); got != c.want || took != c.took || took > guestdevices.TogetherWait {
				t.Errorf("%s: %v after %v, want %v after %v", name, got, took, c.want, c.took)
			}
			if len(asked) != c.asked || asked[0] != "devices asked for 5s after 0s" {
				t.Errorf("%s: %q", name, asked)
			}
		})
	}
}

func TestAPauseStopsBothAndAResumeStartsBoth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var seen []string
		mu := &sync.Mutex{}
		devices := &endFake{mu: mu, began: time.Now(), name: "devices", all: &seen}
		program := &endFake{mu: mu, began: time.Now(), name: "program", all: &seen, takes: time.Second}
		both := pausesBoth{devices, program}
		if !both.Pause(module.StopWait) || time.Since(devices.began) != time.Second {
			t.Errorf("after %v", time.Since(devices.began))
		}
		both.Resume()
		if len(seen) != 4 || seen[2] != "program starts after 1s" || seen[3] != "devices starts after 1s" {
			t.Errorf("%q", seen)
		}
	})
}

func TestWhatTheWindowHearsOfAFetch(t *testing.T) {
	for outcome, want := range map[secondfile.Outcome]string{
		secondfile.Fetched: "", secondfile.NoInternet: noInternetText, secondfile.Busy: logReason,
		secondfile.CantSave: logReason, secondfile.Gone: logReason, secondfile.Failed: logReason,
	} {
		var logged []string
		there := 0
		life, end := context.WithCancel(context.Background())
		window, closes := context.WithCancel(context.Background())
		fetch := fetchFor(life, func(ctx context.Context) secondfile.Outcome {
			closes()
			if ctx.Err() != nil {
				t.Error("closing the window ends the download")
			}
			return outcome
		}, func(context.Context) { there++ }, func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) })
		text := ""
		if err := fetch(window); err != nil {
			text = err.Error()
		}
		if text != want || there != map[bool]int{true: 1}[outcome == secondfile.Fetched] {
			t.Errorf("%s: %q, want %q, and told %d times that it is there", outcome, text, want, there)
		}
		if isLogged := len(logged) == 1; isLogged != (outcome == secondfile.Busy) {
			t.Errorf("%s: logged %q", outcome, logged)
		}
		end()
	}
}

func TestACommanderWithoutTheFileDoesNothingNew(t *testing.T) {
	useSettings(t)
	for _, built := range []struct{ version, devices string }{{"dev", ""}, {"dev", "0.5.0:" + sumOf(oldProgram)}, {oldTag, ""}, {oldTag, "nonsense"}} {
		beCommander(t, built.version, built.devices)
		g, end := newPretendGithub(t.Logf)
		dir := t.TempDir()
		reg, err := module.NewRegistry(nil, module.Settings{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		second := newSecondFile(beside(dir, "commander.exe"), g.client, &updater{}, t.Logf)
		o := guestOptions(second, dir, reg, func() { t.Error("the window is told") }, func(format string, args ...any) { t.Errorf(format, args...) })
		o.Plugged = func([]uint16) ([]device.Plugged, error) { t.Error("USB is listed"); return nil, nil }
		o.Remember = nil
		guests := guestdevices.New(o)
		guests.Begin()
		guests.PluggedChanged()
		guests.Switched()
		guests.Sleep()
		guests.Wake()
		time.Sleep(20 * time.Millisecond)
		if guests.NeedsFile(t.Context()) || guests.Missing() != "" || !guests.Stop(guest.WhyQuit, 0) || len(g.requests()) != 0 {
			t.Errorf("%+v: it did something, and asked for %q", built, g.requests())
		}
		end()
	}
}

func TestWhyTheProgramIsStopped(t *testing.T) {
	for _, c := range []struct {
		sessionEnds, restarts bool
		want                  guest.Why
	}{{false, false, guest.WhyQuit}, {false, true, guest.WhyUpdate}, {true, false, guest.WhySessionEnd}, {true, true, guest.WhySessionEnd}} {
		if got := whyStopped(c.sessionEnds, c.restarts); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

func TestTheOptionsOfTheProgramAreThisCommanders(t *testing.T) {
	useSettings(t)
	beCommander(t, oldTag, "0.5.0:"+sumOf(oldProgram))
	dir := t.TempDir()
	reg, err := module.NewRegistry(nil, module.Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	o := guestOptions(newSecondFile(beside(dir, "commander.exe"), nil, &updater{}, t.Logf), dir, reg, nil, t.Logf)
	path, sum, ok := o.Program()
	if !ok || !strings.HasSuffix(path, oldSecond) || sum != sumOf(oldProgram) || o.Version != oldTag || slices.Contains(o.Args, "--echo") {
		t.Errorf("%s %s %v, %+v", path, sum, ok, o)
	}
	if units, errs := o.Units(); len(units)+len(errs) != 0 {
		t.Errorf("%v %v", units, errs)
	}
}
