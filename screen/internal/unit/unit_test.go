// SPDX-License-Identifier: GPL-2.0-or-later

package unit

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	redLogo   = "logo=color[#FF0000]@80 wheel=off"
	blueLogo  = "logo=color[#0000FF]@80 wheel=off"
	greenLogo = "logo=color[#00FF00]@80 wheel=off"
)

func (r *rig) red(file string)   { r.light(cometID, file, lit("logo", "#FF0000"), dark("wheel")) }
func (r *rig) blue(file string)  { r.light(cometID, file, lit("logo", "#0000FF"), dark("wheel")) }
func (r *rig) green(file string) { r.light(cometID, file, lit("logo", "#00FF00"), dark("wheel")) }

func (r *rig) wants(what string, p *pretend, want ...string) {
	r.t.Helper()
	if got := p.got(); got != strings.Join(want, " | ") {
		r.t.Errorf("%s: sent %q, want %q", what, got, strings.Join(want, " | "))
	}
}

func TestFoundThenRemembered(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		u := comet("logo", "wheel")
		r.found(u, r.link("one"))
		in := r.reg.Modules()
		if len(in) != 1 || in[0].ID != cometID || in[0].Name != "COMET" || in[0].Lead != "ACME COMET · mouse" || in[0].Order != 50 || in[0].Vendor.Name != "" {
			t.Fatalf("%+v", in)
		}
		if len(r.remembered) != 1 || r.remembered[0].ID != cometID {
			t.Fatalf("remembered %+v", r.remembered)
		}
		v := r.instance(cometID).View()
		if !v.Status.Connected || v.Game != "" || v.File != desktop || v.Unit.Name != "COMET" {
			t.Errorf("%+v", v)
		}
		r.found(u, r.link("two"))
		if r.rows() != cometID {
			t.Errorf("rows %q", r.rows())
		}
		r.reg.Stop(module.StopWait)

		reg, err := module.NewRegistry(nil, module.Settings{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.connect(reg)
		times := len(r.remembered)
		r.devs.Remembered([]layout.Unit{u, dataDevice("acme-keypad", "keypad", "a")})
		synctest.Wait()
		if v := r.instance(cometID).View(); r.rows() != cometID || v.Status != (Status{}) || v.File != "" {
			t.Errorf("after a restart: rows %q, %+v", r.rows(), v)
		}
		if len(r.remembered) != times {
			t.Error("a remembered device was written again")
		}
		link := r.link("three")
		r.red(desktop)
		r.found(u, link)
		if r.rows() != cometID || !r.instance(cometID).View().Status.Connected {
			t.Error("the remembered device didn't connect")
		}
		r.wants("after it's found", link, redLogo)
	})
}

func TestFoundRefusesABadDescription(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		u := comet("logo", "logo")
		if err := r.devs.Found(u, r.link("one")); err == nil || len(r.remembered) != 0 || r.rows() != "" {
			t.Errorf("%v, remembered %v, rows %q", err, r.remembered, r.rows())
		}
	})
}

func TestAFormWithoutAPage(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		u := comet("logo", "wheel")
		keypad := u
		keypad.Kind = "keypad"
		r.red(desktop)
		r.found(keypad, r.link("keypad"))
		if r.rows() != "" || len(r.remembered) != 0 || r.traced() != "" {
			t.Fatalf("rows %q, remembered %v, asked %q", r.rows(), r.remembered, r.traced())
		}
		if r.logged("no page yet") != 1 {
			t.Errorf("the log says nothing: %q", r.lines)
		}
		mouse := r.link("mouse")
		r.found(u, mouse)
		r.wants("a mouse", mouse, redLogo)
		r.found(keypad, r.link("keypad"))
		if r.rows() != "" || r.traced() != "use mouse, release mouse" {
			t.Errorf("rows %q, asked %q", r.rows(), r.traced())
		}
		again := r.link("again")
		r.found(u, again)
		if r.rows() != cometID {
			t.Errorf("rows %q", r.rows())
		}
		r.wants("a mouse again", again, redLogo)
	})
}

func TestADeviceThatOnlyReads(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		u := comet("logo", "wheel")
		bare := onlyReads(u)
		bare.Parts, bare.Wireless = nil, true
		r.red(desktop)
		reads := r.link("reads")
		reads.first.Read = Readings{Firmware: "1.04", ReportRate: 1000, HasBattery: true, Battery: battery.Level{Percent: 82}}
		r.found(bare, reads)
		in := r.reg.Modules()
		if len(in) != 1 || in[0].Lead != "ACME COMET · wireless mouse" || len(r.remembered) != 1 || r.remembered[0].Access != "read" {
			t.Fatalf("%+v, remembered %+v", in, r.remembered)
		}
		if v := r.instance(cometID).View(); v.Status != reads.first || v.Game != "" || v.File != "" {
			t.Errorf("%+v", v)
		}
		time.Sleep(time.Minute)
		r.wants("a device that only reads", reads)
		if sent, _ := r.send(cometID, desktop); sent {
			t.Error("something was sent")
		}
		before := len(r.reports)
		reads.says(Status{Connected: true, Read: Readings{Firmware: "1.04", HasBattery: true, Battery: battery.Level{Percent: 81}}})
		if len(r.reports) != before+1 {
			t.Errorf("%d reports of another battery level", len(r.reports)-before)
		}

		writes := r.link("writes")
		r.found(u, writes)
		r.wants("once it writes", writes, redLogo)
		again := r.link("again")
		r.found(onlyReads(u), again)
		r.blue(desktop)
		r.reg.ReloadAll()
		time.Sleep(time.Minute)
		r.wants("while it only reads again", writes, redLogo)
		r.wants("while it only reads again", again)
		if r.rows() != cometID || r.traced() != "use reads, release reads, use writes, release writes, use again" {
			t.Errorf("rows %q, asked %q", r.rows(), r.traced())
		}
		if v := r.instance(cometID).View(); v.File != "" {
			t.Errorf("%+v", v)
		}
	})
}

func TestRememberThatFails(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.rememberErr = errNo
		r.red(desktop)
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		if r.rows() != cometID || r.logged("not remembered") != 1 {
			t.Errorf("rows %q, log %q", r.rows(), r.lines)
		}
		r.wants("the lighting", l, redLogo)
	})
}

func TestTheLightingOfTheActiveProfile(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		time.Sleep(3 * time.Second)
		r.wants("no lighting at all", l)

		r.red(desktop)
		r.blue(sc)
		r.reg.ReloadAll()
		synctest.Wait()
		r.wants("Desktop's", l, redLogo)
		r.set(func() { r.running["sc.exe"] = true })
		time.Sleep(1100 * time.Millisecond)
		r.wants("its own", l, redLogo, blueLogo)
		if v := r.instance(cometID).View(); v.Game != "SC" || v.File != sc {
			t.Errorf("%+v", v)
		}
		if err := r.sw.SwitchTo("Desktop"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		r.wants("switched by hand", l, redLogo, blueLogo, redLogo)
		if err := r.sw.SwitchTo("SC"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		r.remove(cometID, sc)
		r.reg.ReloadAll()
		synctest.Wait()
		r.wants("none of its own", l, redLogo, blueLogo, redLogo, blueLogo, redLogo)
		if v := r.instance(cometID).View(); v.File != sc {
			t.Errorf("%+v", v)
		}

		r.green(desktop)
		r.put("devices/acme-comet/profiles/sc.toml", "[[zone]")
		r.reg.ReloadAll()
		time.Sleep(3 * time.Second)
		r.wants("a damaged file", l, redLogo, blueLogo, redLogo, blueLogo, redLogo)
		if r.logged("devices/acme-comet/profiles/sc.toml") == 0 {
			t.Errorf("the log says nothing: %q", r.lines)
		}
	})
}

func TestTheFirstLightingIsTheActiveProfiles(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		r.blue(sc)
		r.running["sc.exe"] = true
		r.runErr = errNo
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		time.Sleep(5 * time.Second)
		r.wants("while the programs can't be read", l)
		if n := r.logged("running programs"); n != 1 {
			t.Errorf("logged %d times", n)
		}
		r.set(func() { r.runErr = nil })
		time.Sleep(1100 * time.Millisecond)
		r.wants("the first lighting", l, blueLogo)
		r.set(func() { r.runErr, r.running = errNo, map[string]bool{} })
		time.Sleep(5 * time.Second)
		r.wants("the programs can't be read again", l, blueLogo)
	})
}

func TestEveryZoneIsSent(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		off := layout.UnitLight{ID: "wheel", Effect: "off", Colors: []string{"#112233"}, Brightness: 40}
		r.light(cometID, desktop, lit("gone", "#FF0000"), lit("logo", "#aabbcc"), off)
		l := r.link("one")
		r.found(comet("strip", "logo", "wheel"), l)
		r.wants("three parts", l, "strip=off logo=color[#AABBCC]@80 wheel=off")
		if rev := l.last().rev; rev != 1 {
			t.Errorf("the first rev is %d", rev)
		}
	})
}

func TestAppliesOnce(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		time.Sleep(time.Minute)
		r.light(cometID, desktop, lit("logo", "#FF0000"), layout.UnitLight{ID: "wheel", Effect: "off", Colors: []string{"#112233"}, Brightness: 9})
		r.reg.ReloadAll()
		time.Sleep(time.Minute)
		l.says(Status{Connected: true, Rev: 1})
		time.Sleep(time.Minute)
		r.wants("the same lighting", l, redLogo)
	})
}

func TestAnOldRevIsNotALoss(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		r.blue(desktop)
		r.send(cometID, desktop)
		l.says(Status{Connected: true, Rev: 1})
		time.Sleep(time.Minute)
		r.wants("an old status", l, redLogo, blueLogo)
	})
}

func TestAppliesAgainWhenTheDeviceHasNothing(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		time.Sleep(time.Minute)
		l.set(func() { l.quiet = true })
		l.says(Status{Connected: true})
		r.wants("the device lost it", l, redLogo, redLogo)
		if rev := l.last().rev; rev != 2 {
			t.Errorf("rev %d", rev)
		}
		began := time.Now()
		for range 20 {
			l.says(Status{Connected: true})
			time.Sleep(time.Second)
		}
		if n := l.times(); n < 5 || n > 6 {
			t.Errorf("%d sendings in %v while it keeps saying that it has nothing", n, time.Since(began))
		}
	})
}

func TestAFailedApplyWaits(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		l.applyErr = errNo
		r.found(comet("logo", "wheel"), l)
		time.Sleep(4900 * time.Millisecond)
		r.wants("before 5 s", l, redLogo)
		time.Sleep(200 * time.Millisecond)
		r.wants("after 5 s", l, redLogo, redLogo)
		if n := r.logged("the lighting was not sent"); n != 1 {
			t.Errorf("logged %d times", n)
		}
		if sent, st := r.send(cometID, desktop); sent || !st.Connected || l.times() != 3 {
			t.Errorf("after a save: sent %v, %+v, %d times", sent, st, l.times())
		}
		if err := r.sw.SwitchTo("SC"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if l.times() != 4 {
			t.Errorf("after a switch: %d times", l.times())
		}
		l.says(Status{})
		l.says(Status{Connected: true})
		if l.times() != 5 {
			t.Errorf("after a new connection: %d times", l.times())
		}
		l.set(func() { l.applyErr = nil })
		time.Sleep(6 * time.Second)
		if l.times() != 6 {
			t.Errorf("once it works: %d times", l.times())
		}
		time.Sleep(time.Minute)
		if l.times() != 6 {
			t.Errorf("sent again: %d times", l.times())
		}
	})
}

func TestAFailedApplyLeavesNothingCertain(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		r.blue(sc)
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		l.set(func() { l.applyErr = errNo })
		for _, to := range []string{"SC", "Desktop"} {
			if err := r.sw.SwitchTo(to); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		r.wants("back to what it had before", l, redLogo, blueLogo, redLogo)
	})
}

func TestAUseThatFails(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		l.useErr = errNo
		r.found(comet("logo", "wheel"), l)
		if v := r.instance(cometID).View(); v.Status != (Status{}) {
			t.Errorf("%+v", v.Status)
		}
		l.says(Status{Connected: true})
		time.Sleep(11 * time.Second)
		if r.traced() != "use one, use one, use one" || r.logged("could not be used") != 1 {
			t.Errorf("asked %q, log %q", r.traced(), r.lines)
		}
		r.wants("before it works", l)
		l.set(func() { l.useErr = nil })
		time.Sleep(5 * time.Second)
		r.wants("once it works", l, redLogo)
	})
}

func TestGoneAndBack(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		u := comet("logo", "wheel")
		first := r.link("first")
		r.found(u, first)
		r.devs.Gone("acme-other")
		r.devs.Gone(cometID)
		if v := r.instance(cometID).View(); v.Status != (Status{}) {
			t.Errorf("right after it's gone: %+v", v.Status)
		}
		synctest.Wait()
		if v := r.instance(cometID).View(); v.File != "" || r.rows() != cometID || r.traced() != "use first, release first" {
			t.Errorf("%+v, rows %q, asked %q", v, r.rows(), r.traced())
		}
		second := r.link("second")
		r.found(u, second)
		r.wants("once it's back", second, redLogo)
		if a, b := first.last().rev, second.last().rev; b <= a {
			t.Errorf("rev %d after %d", b, a)
		}
	})
}

func TestAnOldLinkIsNotHeard(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		u := comet("logo", "wheel")
		first, second := r.link("first"), r.link("second")
		r.found(u, first)
		r.found(u, second)
		if r.traced() != "use first, release first, use second" {
			t.Errorf("asked %q", r.traced())
		}
		first.says(Status{Held: true})
		if v := r.instance(cometID).View(); !v.Status.Connected || v.Status.Held {
			t.Errorf("%+v", v.Status)
		}
		time.Sleep(time.Minute)
		r.wants("the first", first, redLogo)
		r.wants("the second", second, redLogo)
	})
}

func TestANewLinkWaitsForTheOldOne(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		u := comet("logo", "wheel")
		first, second := r.link("first"), r.link("second")
		r.found(u, first)
		first.set(func() { first.keeps = true })
		r.found(u, second)
		time.Sleep(20 * time.Second)
		if r.traced() != "use first" {
			t.Errorf("asked %q while the first link still holds the device", r.traced())
		}
		first.set(func() { first.keeps = false })
		time.Sleep(10 * time.Second)
		if r.traced() != "use first, release first, use second" {
			t.Errorf("asked %q", r.traced())
		}
	})
}

func TestAnApplyEndsWithItsLink(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		u := comet("logo", "wheel")
		first, second := r.link("first"), r.link("second")
		first.takes = 9 * time.Second
		r.found(u, first)
		began := time.Now()
		r.found(u, second)
		r.wants("the second", second, redLogo)
		if wait := second.last().at.Sub(began); wait > time.Second {
			t.Errorf("the new link waited %v", wait)
		}
	})
}

func TestSentSaysWhatTheDeviceHas(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		check := func(what, file string, want bool, times int) {
			t.Helper()
			if sent, st := r.send(cometID, file); sent != want || !st.Connected || l.times() != times {
				t.Errorf("%s: sent %v, %+v, %d times, want %v and %d", what, sent, st, l.times(), want, times)
			}
		}
		r.red(desktop)
		check("Desktop's while Desktop is active", desktop, true, 1)
		check("the same again", desktop, true, 1)
		r.blue(sc)
		check("another profile's", sc, false, 1)
		r.set(func() { r.running["sc.exe"] = true })
		time.Sleep(1100 * time.Millisecond)
		r.green(sc)
		check("the active profile's", sc, true, 3)
		r.blue(desktop)
		check("Desktop's while the active one has its own", desktop, false, 3)
		r.remove(cometID, sc)
		check("Remove lighting for the active one", sc, true, 4)
		r.red(desktop)
		check("Desktop's while the active one has none", desktop, true, 5)
		r.remove(cometID, desktop)
		check("Remove lighting without Desktop's", desktop, false, 5)

		l.set(func() { l.takes = 8 * time.Second })
		r.green(sc)
		began := time.Now()
		check("one that takes long", sc, false, 6)
		if took := time.Since(began); took != 5*time.Second {
			t.Errorf("the answer took %v", took)
		}
		time.Sleep(5 * time.Second)
		check("once it's done", sc, true, 6)
		l.says(Status{})
		if sent, st := r.send(cometID, sc); sent || st.Connected {
			t.Errorf("away: %v, %+v", sent, st)
		}
	})
}

func TestASaveDuringALongApplyIsNotForgotten(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		l.takes = 8 * time.Second
		r.found(comet("logo", "wheel"), l)
		r.blue(desktop)
		if sent, _ := r.send(cometID, desktop); sent {
			t.Error("sent before the device had it")
		}
		time.Sleep(20 * time.Second)
		r.wants("in the end", l, redLogo, blueLogo)
	})
}

func TestTwoDevicesKeepApart(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		const slabID = "zenith-slab"
		r.red(desktop)
		r.light(slabID, desktop, lit("keys", "#00FF00"))
		a, b := r.link("a"), r.link("b")
		r.found(comet("logo", "wheel"), a)
		r.found(dataDevice(slabID, "keyboard", "keys"), b)
		if r.rows() != cometID+" "+slabID {
			t.Errorf("rows %q", r.rows())
		}
		r.blue(desktop)
		if sent, _ := r.send(cometID, desktop); !sent {
			t.Error("not sent")
		}
		a.says(Status{})
		time.Sleep(time.Minute)
		r.wants("the mouse", a, redLogo, blueLogo)
		r.wants("the keyboard", b, "keys=color[#00FF00]@80")
		if v := r.instance(slabID).View(); !v.Status.Connected {
			t.Errorf("%+v", v.Status)
		}
	})
}

func TestAPartThatGoes(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.light(cometID, desktop, lit("logo", "#FF0000"), lit("wheel", "#00FF00"), lit("strip", "#0000FF"))
		first, second := r.link("first"), r.link("second")
		r.found(comet("logo", "wheel", "strip"), first)
		r.found(comet("logo", "strip"), second)
		r.wants("without the wheel", second, "logo=color[#FF0000]@80 strip=color[#0000FF]@80")
		if part, _ := r.instance(cometID).View().Unit.Lighting(); len(part.Zones) != 2 {
			t.Errorf("%+v", part.Zones)
		}
	})
}

func TestHeldGetsNothing(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		r.blue(sc)
		l := r.link("one")
		for name, st := range map[string]Status{
			"held":            {Held: true},
			"held by Windows": {Held: true, ByWindows: true},
			"held and there":  {Connected: true, Held: true},
			"firmware":        {Refusal: device.Refusal{Kind: device.Firmware, Version: "2"}},
			"silent":          {Refusal: device.Refusal{Kind: device.Silent}},
			"not connected":   {},
		} {
			l.first = st
			r.found(comet("logo", "wheel"), l)
			if sent, got := r.send(cometID, desktop); sent || got != st {
				t.Errorf("%s: sent %v, %+v", name, sent, got)
			}
			time.Sleep(10 * time.Second)
			r.wants(name, l)
		}
		l.says(Status{Held: true})
		r.set(func() { r.running["sc.exe"] = true })
		time.Sleep(1100 * time.Millisecond)
		if v := r.instance(cometID).View(); v.File != sc || v.Game != "SC" {
			t.Errorf("while held: %+v", v)
		}
		l.says(Status{Connected: true})
		r.wants("once it's free", l, blueLogo)
		l.says(Status{Held: true})
		l.says(Status{Connected: true, Rev: l.last().rev})
		r.wants("held in between, and it still has the lighting", l, blueLogo)
		l.says(Status{Held: true})
		l.says(Status{Connected: true})
		r.wants("held in between, and it has nothing", l, blueLogo, blueLogo)
	})
}

func TestWhoHoldsItIsInTheLog(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		for text, st := range map[string]Status{"COMET: in use by Acme Studio": {Held: true}, "COMET: in use by Windows Dynamic Lighting": {Held: true, ByWindows: true}} {
			l.says(st)
			l.says(st)
			l.says(Status{Connected: true})
			if n := r.logged(text); n != 1 {
				t.Errorf("%s: %d times in %q", text, n, r.lines)
			}
		}
		u := comet("logo", "wheel")
		u.Software = ""
		l.first = Status{Held: true}
		r.found(u, l)
		if r.logged("COMET: in use by a program without a known name") != 1 {
			t.Errorf("%q", r.lines)
		}
	})
}

func TestEveryChangeIsReported(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.found(comet("logo", "wheel"), r.link("one"))
		l := r.link("two")
		said := func(what string, do func()) {
			t.Helper()
			before := len(r.reports)
			do()
			synctest.Wait()
			if len(r.reports) == before {
				t.Errorf("%s: not reported", what)
				return
			}
			if st, ok := r.reports[len(r.reports)-1].(Status); !ok || st != r.instance(cometID).View().Status {
				t.Errorf("%s: reported %+v", what, r.reports[len(r.reports)-1])
			}
		}
		said("another description", func() { r.found(comet("logo", "strip"), l) })
		said("held", func() { l.says(Status{Held: true}) })
		said("free", func() { l.says(Status{Connected: true}) })
		said("another game profile", func() {
			if err := r.sw.SwitchTo("SC"); err != nil {
				t.Fatal(err)
			}
		})
		said("gone", func() { r.devs.Gone(cometID) })
		said("only reads", func() { r.found(onlyReads(comet("logo", "strip")), r.link("three")) })
		before := len(r.reports)
		time.Sleep(time.Minute)
		if len(r.reports) != before {
			t.Error("reported without a change")
		}
		if err := r.reg.SetOn(cometID, false, module.StopWait); err != nil {
			t.Fatal(err)
		}
		before = len(r.reports)
		r.found(comet("logo", "strip"), r.link("four"))
		if len(r.reports) == before || r.rows() != cometID {
			t.Errorf("a device that is off has its row again: %d reports, rows %q", len(r.reports)-before, r.rows())
		}
	})
}

func TestStopWaitsForTheRelease(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		i := r.instance(cometID)
		l.set(func() { l.keeps = true })
		began := time.Now()
		if i.Stop(2 * time.Second) {
			t.Error("stopped while the link still holds the device")
		}
		if took := time.Since(began); took != 2*time.Second {
			t.Errorf("waited %v", took)
		}
		if i.Stop(0) {
			t.Error("stopped at once")
		}
		l.set(func() { l.keeps = false })
		if !i.Stop(time.Second) || !i.Stop(time.Second) || r.traced() != "use one, release one" {
			t.Errorf("asked %q", r.traced())
		}
		if _, _, err := i.Send(context.Background(), desktop); err == nil {
			t.Error("a stopped device took a save")
		}

		l.set(func() { l.takes = 3 * time.Second })
		if err := r.reg.SetOn(cometID, false, module.StopWait); err != nil {
			t.Fatal(err)
		}
		if r.reg.Instance(cometID) != nil {
			t.Error("still on")
		}
	})
}

func TestOffSendsNothing(t *testing.T) {
	withRig(t, module.Settings{Off: []string{cometID}}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		if r.rows() != cometID || r.reg.Instance(cometID) != nil || r.traced() != "" {
			t.Fatalf("rows %q, asked %q", r.rows(), r.traced())
		}
		on := func(on bool) {
			t.Helper()
			if err := r.reg.SetOn(cometID, on, module.StopWait); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		on(true)
		r.wants("turned on", l, redLogo)
		i := r.instance(cometID)
		on(false)
		l.says(Status{Held: true})
		if st := i.View().Status; st != (Status{}) {
			t.Errorf("while it's off: %+v", st)
		}
		on(true)
		r.wants("turned off and on", l, redLogo, redLogo)
		if a, b := l.sent[0].rev, l.sent[1].rev; b <= a {
			t.Errorf("rev %d after %d", b, a)
		}
		if r.traced() != "use one, release one, use one" {
			t.Errorf("asked %q", r.traced())
		}
	})
}

func TestWithoutASwitchOrPrograms(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &rig{t: t, dir: t.TempDir()}
		r.put("profiles/desktop.toml", "[devices]\nkb7 = 0\n")
		r.red(desktop)
		reg, err := module.NewRegistry(nil, module.Settings{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		devs := New(Host{Add: reg.Add})
		reg.Start(context.Background(), func(module.Info) module.Host { return module.Host{Dir: r.dir} })
		l := r.link("one")
		if err := devs.Found(comet("logo", "wheel"), l); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		r.wants("the lighting", l, redLogo)
		if !reg.Stop(module.StopWait) {
			t.Error("not stopped")
		}
	})
}
