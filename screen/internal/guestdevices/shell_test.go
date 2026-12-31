// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

const (
	red  = "keys=color[#ff0000]"
	blue = "keys=color[#0000ff]"
)

func TestADeviceIsFoundLitAndLeftAlone(t *testing.T) {
	onRig(t, func(r *rig) {
		r.light(keyboardID, desktop, "#FF0000")
		r.light(keyboardID, sc, "#0000FF")
		r.light(mouseID, desktop, "#00FF00")
		r.p.plugsIn(theKeyboard)
		r.p.plugsIn(theMouse)
		r.begins()
		r.wants("found", keyboardID, red)
		r.wants("found", mouseID, "logo=color[#00ff00] wheel=off[]")
		if len(r.reg.Modules()) != 2 || len(r.remembered) != 2 || !r.status(keyboardID).Ready() {
			t.Errorf("%+v, remembered %+v, %+v", r.reg.Modules(), r.remembered, r.status(keyboardID))
		}
		r.mu.Lock()
		r.running["sc.exe"] = true
		r.mu.Unlock()
		time.Sleep(1100 * time.Millisecond)
		r.wants("another game profile", keyboardID, red, blue)
		r.plugs(func() { r.p.unplugs(theKeyboard) })
		if st := r.status(keyboardID); st != (unit.Status{}) {
			t.Errorf("unplugged: %+v", st)
		}
		r.plugs(func() { r.p.plugsIn(theKeyboard) })
		r.wants("plugged in again", keyboardID, red, blue, blue)
		if got := r.p.called(); got != "start, list, list, list" {
			t.Errorf("%s", got)
		}
	})
}

func TestARememberedDeviceHasItsRowBeforeAnythingRuns(t *testing.T) {
	onRig(t, func(r *rig) {
		r.put("devices/razer-keyboard/settings.toml", "[device]\nmaker = \"Razer\"\nname = \"Toy keyboard\"\nkind = \"keyboard\"\naccess = \"write\"\n\n[[device.part]]\npart = \"lighting\"\nv = 1\nscope = \"profile\"\n\n[[device.part.zone]]\nid = \"keys\"\nlabel = \"Keys\"\n\n[[device.part.effect]]\nid = \"color\"\ncolors = 1\nbrightness = true\n\n[[device.part.effect]]\nid = \"off\"\n")
		r.p.set(func() { r.p.noFile = true })
		s := serviceOf(t, r)
		defer s.Close()
		r.begins()
		for _, when := range []string{"at the start", "ten minutes later"} {
			if entry, _ := entryOf(t, s); entry["status"] != "not connected" || entry["failed"] != nil || entry["missing"] != nil {
				t.Errorf("%s: the page says %v", when, entry)
			}
			if r.p.started() != 0 || r.d.Missing() != "" || r.d.NeedsFile(context.Background()) {
				t.Errorf("%s: %d starts, missing %q", when, r.p.started(), r.d.Missing())
			}
			time.Sleep(10 * time.Minute)
		}
		r.plugs(func() { r.p.plugsIn(theKeyboard) })
		if len(r.reg.Modules()) != 1 || r.d.Missing() != "devices.exe" || r.changed == 0 {
			t.Errorf("%+v, missing %q, told %d times", r.reg.Modules(), r.d.Missing(), r.changed)
		}
		if !r.d.NeedsFile(context.Background()) {
			t.Error("it doesn't need its file")
		}
		r.plugs(func() { r.p.unplugs(theKeyboard) })
		if entry, _ := entryOf(t, s); entry["status"] != "not connected" || entry["missing"] != nil || r.d.NeedsFile(context.Background()) {
			t.Errorf("just unplugged: the page says %v", entry)
		}
		r.plugs(func() { r.p.plugsIn(theKeyboard) })
		if entry, _ := entryOf(t, s); entry["status"] != "error" || entry["missing"] != "devices.exe" || !r.d.NeedsFile(context.Background()) {
			t.Errorf("plugged in again: the page says %v", entry)
		}
		r.p.set(func() { r.p.noFile = false })
		began := time.Now()
		r.d.FileIsThere(context.Background())
		if r.d.Missing() != "" || !r.status(keyboardID).Ready() || time.Since(began) != 0 {
			t.Errorf("missing %q, %+v, after %v", r.d.Missing(), r.status(keyboardID), time.Since(began))
		}
	})
}

func TestARememberedDeviceIsLitWhenTheFirstLookHangs(t *testing.T) {
	onRig(t, func(r *rig) {
		r.light(keyboardID, desktop, "#FF0000")
		r.remembers(theKeyboard)
		r.p.plugsIn(theKeyboard)
		r.slowUSB = time.Hour
		r.begins()
		time.Sleep(lookWait)
		r.wants("the look hangs", keyboardID, red)
		if !r.status(keyboardID).Ready() || !r.d.NeedsFile(context.Background()) || r.looks != 1 {
			t.Errorf("%+v, %d looks", r.status(keyboardID), r.looks)
		}
		r.mu.Lock()
		r.slowUSB = 0
		r.mu.Unlock()
		time.Sleep(time.Hour)
		if !r.status(keyboardID).Ready() || r.p.started() != 1 || r.looks != 2 {
			t.Errorf("after the late answer: %+v, %d looks, %d starts", r.status(keyboardID), r.looks, r.p.started())
		}
	})
}

func TestWithoutAProgramNothingHappens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.p.Close()
		o := r.options()
		o.Program = func() (string, string, bool) { return "", "", false }
		d := newDevices(o, func(guest.Options) program { t.Error("a program was made"); return nil })
		r.reg.Start(context.Background(), r.host)
		r.reg.OnSwitch(d.Switched)
		began := time.Now()
		d.Begin()
		d.Switched()
		d.PluggedChanged()
		d.Sleep()
		d.Wake()
		d.FileIsThere(context.Background())
		if d.NeedsFile(context.Background()) || d.Missing() != "" || !d.Pause(time.Hour) || !d.Stop(guest.WhyQuit, time.Hour) {
			t.Error("it did something")
		}
		d.Resume()
		time.Sleep(time.Hour)
		if took := time.Since(began); took != time.Hour || r.looks != 0 || len(r.lines) != 0 {
			t.Errorf("%v, %d looks, %q", took, r.looks, r.lines)
		}
	})
}

func TestAStopDoesNotWaitForASlowDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.slowDisk = time.Minute
		r.p.plugsIn(theKeyboard)
		r.begins()
		began := time.Now()
		if !r.d.Stop(guest.WhyQuit, 8*time.Second) || time.Since(began) != 0 {
			t.Errorf("after %v", time.Since(began))
		}
		if !r.d.Stop(guest.WhyQuit, 0) || !r.d.Pause(0) {
			t.Error("a second stop says no")
		}
		r.d.Resume()
		r.d.PluggedChanged()
		time.Sleep(time.Hour)
		if r.p.started() != 1 || !r.reg.Stop(module.StopWait) {
			t.Errorf("%d starts", r.p.started())
		}
	})
}

func TestNothingStartsBehindAStopThatIsWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.slowDisk = 5 * time.Second
		r.p.plugsIn(theKeyboard)
		r.begins()
		r.p.dies(guest.CauseEnded, true)
		r.plugs(func() { r.p.plugsIn(theMouse) })
		if !r.d.Stop(guest.WhyQuit, 8*time.Second) {
			t.Error("not stopped")
		}
		r.p.called()
		time.Sleep(time.Minute)
		if got := r.p.called(); got != "" {
			t.Errorf("after the stop: %s", got)
		}
		r.reg.Stop(module.StopWait)
	})
}

func TestNothingStartsDuringAPauseThatIsNotHandledYet(t *testing.T) {
	onRig(t, func(r *rig) {
		r.p.plugsIn(theKeyboard)
		r.begins()
		r.mu.Lock()
		r.slowDisk = 5 * time.Second
		r.mu.Unlock()
		r.plugs(func() { r.p.plugsIn(theMouse) })
		r.p.dies(guest.CauseEnded, true)
		synctest.Wait()
		go r.d.FileIsThere(context.Background())
		synctest.Wait()
		if !r.d.Pause(StopWait) {
			t.Error("not stopped")
		}
		r.p.called()
		time.Sleep(time.Minute)
		if got := r.p.called(); got != "stop quit" || r.p.started() != 1 {
			t.Errorf("during the pause: %s", got)
		}
	})
}

func TestAProgramThatDoesNotEndSaysSoInTime(t *testing.T) {
	onRig(t, func(r *rig) {
		r.p.plugsIn(theKeyboard)
		r.begins()
		r.p.set(func() { r.p.hangs = true })
		began := time.Now()
		if r.d.Pause(8 * time.Second) {
			t.Error("stopped")
		}
		if took := time.Since(began); took != 8*time.Second {
			t.Errorf("after %v", took)
		}
		r.d.Resume()
		time.Sleep(time.Minute)
		if r.p.started() != 1 {
			t.Errorf("%d starts while the old one is there", r.p.started())
		}
		r.p.set(func() { r.p.hangs = false })
		time.Sleep(time.Minute)
		if r.p.started() != 2 || !r.status(keyboardID).Ready() {
			t.Errorf("%d starts, %+v", r.p.started(), r.status(keyboardID))
		}
	})
}

func TestAPauseAndAResume(t *testing.T) {
	onRig(t, func(r *rig) {
		r.light(keyboardID, desktop, "#FF0000")
		r.p.plugsIn(theKeyboard)
		r.begins()
		if !r.d.Pause(8*time.Second) || !r.reg.Pause(module.StopWait) {
			t.Error("not stopped")
		}
		time.Sleep(time.Hour)
		if r.p.started() != 1 {
			t.Errorf("%d starts during the pause", r.p.started())
		}
		r.d.Resume()
		r.reg.Resume()
		synctest.Wait()
		if r.p.started() != 2 {
			t.Errorf("%d starts after it", r.p.started())
		}
		time.Sleep(10 * time.Second)
		r.wants("after it", keyboardID, red, red)
	})
}

func TestSleepIsInTimeAlsoWhileTheDiskIsSlow(t *testing.T) {
	onRig(t, func(r *rig) {
		r.p.plugsIn(theKeyboard)
		r.begins()
		r.p.set(func() { r.p.slow = 1500 * time.Millisecond })
		r.mu.Lock()
		r.slowDisk = time.Minute
		r.mu.Unlock()
		r.plugs(func() { r.p.plugsIn(theMouse) })
		began := time.Now()
		r.d.Sleep()
		if took := time.Since(began); took != 1500*time.Millisecond {
			t.Errorf("after %v", took)
		}
		began = time.Now()
		r.d.Wake()
		if took := time.Since(began); took != 0 {
			t.Errorf("the wake took %v", took)
		}
		time.Sleep(2 * time.Minute)
	})
}

func TestADeviceThatIsLostKeepsItsReasonAndTurningItOnTriesAgain(t *testing.T) {
	onRig(t, func(r *rig) {
		r.p.plugsIn(theKeyboard)
		r.begins()
		r.p.dies(guest.CauseEnded, false)
		if st := r.status(keyboardID); st.Refusal.Kind != device.Silent {
			t.Errorf("a crash: %+v", st)
		}
		r.p.dies(guest.CauseEnded, true)
		if st := r.status(keyboardID); st.Refusal.Kind != device.Failed {
			t.Errorf("off: %+v", st)
		}
		for _, on := range []bool{false, true} {
			if err := r.reg.SetOn(keyboardID, on, module.StopWait); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		if st := r.status(keyboardID); !st.Ready() || r.p.started() != 2 {
			t.Errorf("turned on again: %+v, %d starts", st, r.p.started())
		}
	})
}

func TestThePageOfAnUnpluggedDeviceSaysSoWhileTheProgramIsOff(t *testing.T) {
	onRig(t, func(r *rig) {
		r.p.plugsIn(theKeyboard)
		r.p.plugsIn(theMouse)
		r.begins()
		r.plugs(func() { r.p.unplugs(theKeyboard) })
		time.Sleep(time.Hour)
		r.p.dies(guest.CauseEnded, true)
		if st := r.status(keyboardID); st != (unit.Status{}) {
			t.Errorf("unplugged an hour ago: %+v", st)
		}
		if st := r.status(mouseID); st.Refusal.Kind != device.Failed {
			t.Errorf("plugged in: %+v", st)
		}
		r.plugs(func() { r.p.unplugs(theMouse) })
		if st := r.status(mouseID); st != (unit.Status{}) {
			t.Errorf("unplugged now: %+v", st)
		}
	})
}

func TestADeviceThatHangsHoldsUpNoOther(t *testing.T) {
	onRig(t, func(r *rig) {
		r.light(mouseID, desktop, "#00FF00")
		r.p.plugsIn(theKeyboard)
		r.p.plugsIn(theMouse)
		r.begins()
		r.p.set(func() {
			for _, u := range r.p.uses {
				u.isStuck = r.p.units[u.at.Unit].Key == keyboardID
			}
		})
		began := time.Now()
		if err := r.reg.SetOn(keyboardID, false, module.StopWait); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(began); took != module.StopWait || r.reg.Phase(keyboardID) != module.StillStopping {
			t.Errorf("after %v it is %s", took, r.reg.Phase(keyboardID))
		}
		r.light(mouseID, desktop, "#FFFFFF")
		r.reg.ReloadAll()
		r.wants("the mouse", mouseID, "logo=color[#00ff00] wheel=off[]", "logo=color[#ffffff] wheel=off[]")
	})
}

func TestWhatADeviceTellsIsOnItsPage(t *testing.T) {
	onRig(t, func(r *rig) {
		firmware := "1.5"
		r.light(keyboardID, desktop, "#FF0000")
		r.p.firsts[keyboardID] = guest.Status{State: guest.StateReady, Firmware: &firmware, Reasons: []guest.Reason{{Reason: guest.ReasonFirmware}}}
		r.p.plugsIn(theKeyboard)
		r.begins()
		if st := r.status(keyboardID); !st.OnlyReads || st.Read.Firmware != firmware {
			t.Errorf("%+v", st)
		}
		time.Sleep(time.Minute)
		r.wants("it only reads", keyboardID)
		for range 3 {
			r.p.uses[0].report(guest.Status{State: guest.StateHeld, Reasons: []guest.Reason{{Reason: guest.ReasonMakerSoftware}}})
			r.p.uses[0].report(r.p.firsts[keyboardID])
			synctest.Wait()
		}
		if n := r.logged("firmware 1.5 was never tried, so nothing is changed on it"); n != 1 {
			t.Errorf("logged %d times: %q", n, r.lines)
		}
	})
}
