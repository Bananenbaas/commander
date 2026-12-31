// SPDX-License-Identifier: GPL-2.0-or-later

package unit

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

func onlyReadsNow(firmware string) Status {
	return Status{Connected: true, OnlyReads: true, Read: Readings{Firmware: firmware}}
}

func TestADeviceThatTurnsOutToOnlyRead(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		l.first = onlyReadsNow("1.5")
		r.found(comet("logo", "wheel"), l)
		r.blue(desktop)
		if sent, st := r.send(cometID, desktop); sent || !st.Ready() {
			t.Errorf("sent %v, %+v", sent, st)
		}
		for _, st := range []Status{{Held: true, OnlyReads: true}, {Refusal: device.Refusal{Kind: device.Silent}, OnlyReads: true}, onlyReadsNow("1.5")} {
			l.says(st)
			time.Sleep(time.Minute)
			v := r.instance(cometID).View()
			if !v.Unit.ReadOnly() || v.Unit.Access != "read" || v.File != "" || v.Game != "" || v.Status != st {
				t.Errorf("%+v", v)
			}
		}
		r.wants("nothing changes it", l)
		if len(r.remembered) != 1 || r.remembered[0].Access != "write" {
			t.Errorf("remembered %+v", r.remembered)
		}
	})
}

func TestItGetsItsSettingsOnceItMayChange(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		r.found(comet("logo", "wheel"), l)
		r.wants("before the update", l, redLogo)
		l.says(onlyReadsNow("1.5"))
		began := time.Now()
		l.says(Status{Connected: true, Read: Readings{Firmware: "1.6"}})
		r.wants("after it", l, redLogo, redLogo)
		if took := l.last().at.Sub(began); took != 0 {
			t.Errorf("sent after %v", took)
		}
		if v := r.instance(cometID).View(); v.Unit.ReadOnly() || v.File != desktop {
			t.Errorf("%+v", v)
		}
	})
}

func refusedLook() Status {
	return Status{Refusal: device.Refusal{Kind: device.Failed}, TakesOther: true}
}

func TestOtherSettingsAfterANo(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		r.blue(sc)
		l := r.link("one")
		l.applyErr = errNo
		r.found(comet("logo", "wheel"), l)
		l.says(refusedLook())
		time.Sleep(time.Minute)
		r.send(cometID, desktop)
		r.wants("the same look", l, redLogo)
		l.set(func() { l.applyErr = nil })
		r.set(func() { r.running["sc.exe"] = true })
		time.Sleep(1100 * time.Millisecond)
		r.wants("another game profile", l, redLogo, blueLogo)
		l.says(refusedLook())
		r.green(sc)
		if sent, st := r.send(cometID, sc); !sent || !st.Ready() {
			t.Errorf("another color: sent %v, %+v", sent, st)
		}
		r.wants("another color", l, redLogo, blueLogo, greenLogo)
	})
}

func TestADeviceThatSaysNoBeforeItGotAnythingIsAskedOnce(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		l.first, l.applyErr = refusedLook(), errNo
		r.found(comet("logo", "wheel"), l)
		for range 10 {
			time.Sleep(10 * time.Second)
			l.says(refusedLook())
		}
		r.wants("asked once", l, redLogo)
	})
}

func TestALostDeviceKeepsItsReason(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		failed := device.Refusal{Kind: device.Failed}
		u := comet("logo", "wheel")
		l := r.link("one")
		r.devs.Lost("acme-other", failed)
		r.found(u, l)
		r.devs.Lost(cometID, failed)
		wants := func(what string, want Status) {
			t.Helper()
			synctest.Wait()
			if got := r.instance(cometID).View().Status; got != want {
				t.Errorf("%s: %+v, want %+v", what, got, want)
			}
			if got := r.reports[len(r.reports)-1]; got != want {
				t.Errorf("%s: reported %+v, want %+v", what, got, want)
			}
		}
		wants("lost", Status{Refusal: failed})
		if r.traced() != "use one, release one" {
			t.Errorf("asked %q", r.traced())
		}
		before := len(r.reports)
		r.devs.Lost(cometID, failed)
		synctest.Wait()
		if len(r.reports) != before {
			t.Error("the same reason is reported again")
		}
		for _, on := range []bool{false, true} {
			if err := r.reg.SetOn(cometID, on, module.StopWait); err != nil {
				t.Fatal(err)
			}
		}
		wants("off and on", Status{Refusal: failed})
		r.found(u, r.link("two"))
		wants("found again", Status{Connected: true})
		r.devs.Lost(cometID, failed)
		r.devs.Gone(cometID)
		wants("gone", Status{})
	})
}

func TestARememberedDeviceCanBeLostToo(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.devs.Remembered([]layout.Unit{comet("logo", "wheel")})
		r.devs.Lost(cometID, device.Refusal{Kind: device.Failed})
		synctest.Wait()
		if got := r.instance(cometID).View().Status.Refusal.Kind; got != device.Failed {
			t.Errorf("%v", got)
		}
	})
}

func TestTurningOffDuringAnApply(t *testing.T) {
	withRig(t, module.Settings{}, func(r *rig) {
		r.red(desktop)
		l := r.link("one")
		l.takes = callWait
		r.found(comet("logo", "wheel"), l)
		r.wants("under way", l, redLogo)
		began := time.Now()
		if err := r.reg.SetOn(cometID, false, module.StopWait); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(began); took > 100*time.Millisecond || r.traced() != "use one, release one" {
			t.Errorf("it took %v, asked %q", took, r.traced())
		}
	})
}
