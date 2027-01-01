// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	keyboardUSB = "1532:ff02"
	mouseUSB    = "1532:ff01"

	outLine     = "devices: 1532:ff02 razer-keyboard is left out: the program ended twice while it worked on it"
	keyboardOut = "lose razer-keyboard 3"
	skipsIt     = `skip ["1532:ff02"]`
	skipsNone   = `skip []`
)

func (p *play) endsBy(off bool, usb string) {
	p.Helper()
	if p.c.listing {
		p.happens(listed{p.run, errNo})
	}
	p.becomes(module.Stopping, guest.CauseEnded, false)
	p.happens(blamed{usb})
	p.becomes(module.Stopped, guest.CauseEnded, off)
}

func (p *play) findsAll(units ...guest.Unit) {
	p.Helper()
	p.runs()
	for _, unit := range units {
		p.finds(unit, map[guest.Unit]guest.Found{"u1": theKeyboard, "u2": theMouse, "u3": thePad}[unit])
	}
	p.lists()
}

func withThree(t *testing.T) *play {
	t.Helper()
	p := newPlay(t)
	p.happens(begun{})
	p.sees(keyboard, mouse, pad)
	p.findsAll("u1", "u2", "u3")
	p.turns(true, keyboardID, mouseID, padID)
	p.did = nil
	return p
}

func withKeyboardOut(t *testing.T) *play {
	t.Helper()
	p := withThree(t)
	p.endsBy(false, keyboardUSB)
	p.findsAll("u1", "u2", "u3")
	p.did = nil
	p.endsBy(false, keyboardUSB)
	p.want("the second end", skipsIt, "again")
	p.findsAll("u2", "u3")
	p.want("without it", "list", "put razer-mouse 3.u2", "put razer-pad 3.u3", keyboardOut)
	if p.noted(outLine) != 1 || p.noted("left out") != 1 {
		t.Errorf("%q", p.notes)
	}
	return p
}

func TestADeviceThatIsNamedTwiceIsLeftOutAndTheOthersGoOn(t *testing.T) {
	p := withKeyboardOut(t)
	p.changes(keyboard, mouse, pad)
	p.lists()
	p.lists()
	p.passes(24 * time.Hour)
	p.want("a day later", "look", "list", "look", "list")
}

func TestOneEndOfADeviceLeavesNothingOut(t *testing.T) {
	p := withThree(t)
	for n, usb := range []string{keyboardUSB, mouseUSB, "1532:ff04"} {
		p.endsBy(false, usb)
		p.want("one end")
		p.findsAll("u1", "u2", "u3")
		if p.did = p.did[1:]; len(p.did) != 3 {
			t.Errorf("after %d ends: %q", n+1, p.did)
		}
		p.did = nil
	}
	if p.noted("left out") != 0 {
		t.Errorf("%q", p.notes)
	}
}

func TestTheTwoEndsCanBeFarApart(t *testing.T) {
	p := withThree(t)
	p.endsBy(false, keyboardUSB)
	p.findsAll("u1", "u2", "u3")
	p.passes(30 * 24 * time.Hour)
	p.did = nil
	p.endsBy(false, keyboardUSB)
	p.want("a month later", skipsIt, "again")
}

func TestTwoBadDevicesAreBothLeftOut(t *testing.T) {
	p := withThree(t)
	p.endsBy(false, keyboardUSB)
	p.findsAll("u1", "u2", "u3")
	p.endsBy(false, mouseUSB)
	p.runs()
	p.endsBy(false, mouseUSB)
	p.findsAll("u1", "u3")
	p.did = nil
	p.endsBy(false, keyboardUSB)
	p.findsAll("u3")
	p.want("only the third one is left", `skip ["1532:ff01" "1532:ff02"]`, "again", "list", "put razer-pad 5.u3", keyboardOut)
}

func TestTheOthersAreNotLostWhenTheSecondEndPutsTheProgramOff(t *testing.T) {
	p := withThree(t)
	p.endsBy(false, keyboardUSB)
	p.findsAll("u1", "u2", "u3")
	p.did = nil
	p.endsBy(true, keyboardUSB)
	p.want("off, and named twice", skipsIt, "again")
	p.dies(guest.CauseEnded, true)
	p.want("off without a name", keyboardOut, "lose razer-mouse 3", "lose razer-pad 3")
}

func TestLeftOutStaysSo(t *testing.T) {
	p := withKeyboardOut(t)
	p.dies(guest.CauseEnded, false)
	p.findsAll("u2", "u3")
	p.want("another end", "list", "put razer-mouse 4.u2", "put razer-pad 4.u3")
	p.turns(false, mouseID, keyboardID)
	p.turns(true, mouseID)
	p.happens(pluggedChanged{})
	p.passes(changeWait)
	p.happens(plugged{nil, errNo})
	p.lists()
	p.want("others change, and a look fails", "look", "list")
	p.happens(pauseAsked{})
	p.happens(stopEnded{true})
	p.happens(resumed{})
	p.did = nil
	p.findsAll("u2", "u3")
	p.want("a pause", "list", keyboardOut, "put razer-mouse 5.u2", "put razer-pad 5.u3")
}

func TestLeftOutIsTriedAgainForFourReasons(t *testing.T) {
	for name, c := range map[string]struct {
		happens func(p *play)
		want    []string
	}{
		"off and on": {func(p *play) { p.turns(false, keyboardID); p.turns(true, keyboardID) }, []string{skipsNone, "list"}},
		"a new file": {func(p *play) { p.happens(fileThere{}) }, []string{skipsNone, "list", "done"}},
		"unplugged and back": {func(p *play) { p.sees(mouse, pad); p.lists(); p.sees(keyboard, mouse, pad) },
			[]string{skipsNone, "list", "take razer-keyboard", "list"}},
		"unplugged and back while nothing runs": {func(p *play) {
			p.dies(guest.CauseEnded, false)
			p.sees(mouse, pad)
			p.sees(keyboard, mouse, pad)
			p.runs()
		}, []string{skipsNone, "take razer-keyboard", "list"}},
		"off and on while everything is off": {func(p *play) {
			p.dies(guest.CauseEnded, true)
			p.turns(false, keyboardID)
			p.turns(true, keyboardID)
			p.runs()
		}, []string{keyboardOut, "lose razer-mouse 3", "lose razer-pad 3", skipsNone, "again", "list"}},
	} {
		p := withKeyboardOut(t)
		c.happens(p)
		p.want(name, c.want...)
		p.finds("u5", theKeyboard)
		p.want(name+", and found", text(put{p.c.there.units[p.at("u5")], p.at("u5")}))
		p.endsBy(false, keyboardUSB)
		if p.noted("left out") != 1 {
			t.Errorf("%s: it doesn't begin with a clean count: %q", name, p.notes)
		}
	}
}

func TestADeviceThatIsTriedAgainAndIsNotFoundIsNotLost(t *testing.T) {
	p := withKeyboardOut(t)
	p.turns(false, keyboardID)
	p.turns(true, keyboardID)
	p.lists()
	p.want("the program doesn't find it", skipsNone, "list", "take razer-keyboard")
}

func TestADeviceThatWasNeverFoundIsLeftOutToo(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{})
	p.sees(keyboard, mouse)
	p.runs()
	p.endsBy(false, keyboardUSB)
	p.runs()
	p.did = nil
	p.endsBy(false, keyboardUSB)
	p.findsAll("u2")
	p.want("the other one is used", skipsIt, "again", "list", "put razer-mouse 3.u2")
}

func TestARememberedDeviceThatWasNeverFoundIsTriedAgainAfterOffAndOn(t *testing.T) {
	onRig(t, func(r *rig) {
		r.remembers(theKeyboard)
		r.p.plugsIn(theKeyboard)
		r.p.plugsIn(theMouse)
		r.p.set(func() { r.p.bad = keyboardUSB })
		r.begins()
		time.Sleep(time.Minute)
		if !r.status(mouseID).Ready() || r.logged("devices: 1532:ff02 is left out") != 1 {
			t.Errorf("%+v, %q", r.status(mouseID), r.lines)
		}
		r.p.set(func() { r.p.bad = "" })
		for _, on := range []bool{false, true} {
			if err := r.reg.SetOn(keyboardID, on, module.StopWait); err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Minute)
		}
		if st := r.status(keyboardID); !st.Ready() || r.p.started() != 3 {
			t.Errorf("%+v, %d starts", st, r.p.started())
		}
	})
}

func TestADeviceThatWasGoneWhenItWasLeftOutIsTriedAgainWhenItIsBack(t *testing.T) {
	p := withThree(t)
	p.endsBy(false, keyboardUSB)
	p.findsAll("u1", "u2", "u3")
	p.becomes(module.Stopping, guest.CauseEnded, false)
	p.sees(mouse, pad)
	p.did = nil
	p.happens(blamed{keyboardUSB})
	p.becomes(module.Stopped, guest.CauseEnded, false)
	p.findsAll("u2", "u3")
	p.want("left out", skipsIt, "again", "list", "put razer-mouse 3.u2", "put razer-pad 3.u3")
	p.sees(keyboard, mouse, pad)
	p.want("and back", skipsNone, "list")
}

func TestADeviceThatDropsOffUSBWhenItEndsTheProgramIsLeftOutForGood(t *testing.T) {
	for _, away := range []time.Duration{200 * time.Millisecond, 2 * time.Second, 5 * time.Second} {
		onRig(t, func(r *rig) {
			ends, tells := 0, r.p.o.Blamed
			r.p.o.Blamed = func(usb string) {
				ends++
				r.p.unplugs(theKeyboard)
				r.d.PluggedChanged()
				time.AfterFunc(away, func() { r.p.plugsIn(theKeyboard); r.d.PluggedChanged() })
				tells(usb)
			}
			r.p.plugsIn(theKeyboard)
			r.p.plugsIn(theMouse)
			r.p.set(func() { r.p.bad = keyboardID })
			r.begins()
			time.Sleep(time.Hour)
			if st := r.status(keyboardID); ends > 4 || !r.status(mouseID).Ready() || st.Refusal.Kind != device.Failed {
				t.Errorf("away for %v: %d ends, %+v", away, ends, st)
			}
			r.p.set(func() { r.p.bad = "" })
			r.plugs(func() { r.p.unplugs(theKeyboard) })
			r.plugs(func() { r.p.plugsIn(theKeyboard) })
			if st := r.status(keyboardID); !st.Ready() {
				t.Errorf("away for %v, and plugged in again an hour later: %+v", away, st)
			}
		})
	}
}

func TestALookTriesADeviceAgainOnceInTenMinutes(t *testing.T) {
	p := withKeyboardOut(t)
	goesAndIsBack := func() {
		p.sees(mouse, pad)
		p.lists()
		p.sees(keyboard, mouse, pad)
	}
	goesAndIsBack()
	p.finds("u5", theKeyboard)
	p.lists()
	p.endsBy(false, keyboardUSB)
	p.findsAll("u1", "u2", "u3")
	p.endsBy(false, keyboardUSB)
	p.findsAll("u2", "u3")
	p.did = nil
	goesAndIsBack()
	p.lists()
	p.want("at once", "list", "take razer-keyboard", "list", keyboardOut)
	p.sees(mouse, pad)
	p.lists()
	p.passes(10 * time.Minute)
	p.did = nil
	p.sees(keyboard, mouse, pad)
	p.want("ten minutes later", skipsNone, "list")
}

func TestADeviceThatTheOldListStillFindsIsUsedUntilTheNextList(t *testing.T) {
	foundTooLate := func() *play {
		p := withThree(t)
		p.endsBy(false, keyboardUSB)
		p.findsAll("u1", "u2", "u3")
		p.endsBy(false, keyboardUSB)
		p.did = nil
		p.runs()
		p.finds("u1", theKeyboard)
		p.want("it began before it was told", "list", "put razer-keyboard 3.u1")
		return p
	}
	p := foundTooLate()
	p.loses("u1")
	p.want("the next list", "take razer-keyboard", keyboardOut)
	p = foundTooLate()
	p.turns(false, keyboardID)
	p.turns(true, keyboardID)
	p.want("tried again before that", skipsNone)
	p = foundTooLate()
	p.endsBy(false, keyboardUSB)
	p.findsAll("u2", "u3")
	p.want("a third end", "list", "put razer-mouse 4.u2", "put razer-pad 4.u3", keyboardOut)
	if p.noted("left out") != 1 {
		t.Errorf("%q", p.notes)
	}
}

func TestTheSameDeviceUnderAnotherNumberIsStillUsed(t *testing.T) {
	p := newPlay(t)
	p.happens(begun{})
	p.sees(keyboard, twin)
	for range 2 {
		p.runs()
		p.finds("u1", theKeyboard)
		p.finds("u2", theTwin())
		p.lists()
		p.did = nil
		p.endsBy(false, keyboardUSB)
	}
	p.want("the second end", skipsIt, "again")
	p.runs()
	p.finds("u1", theTwin())
	p.lists()
	p.want("by its other number", "list", "put razer-keyboard 3.u1")
	p.loses("u1")
	p.want("and that goes", "take razer-keyboard", keyboardOut)
}

func TestAnEndDuringAPauseIsNobodys(t *testing.T) {
	p := withThree(t)
	p.happens(pauseAsked{})
	p.did = nil
	for range 4 {
		p.endsBy(false, keyboardUSB)
	}
	p.want("the news of an end comes during a pause")
	if p.noted("left out") != 0 {
		t.Errorf("%q", p.notes)
	}
}

func TestLeftOutWhileNothingIsPluggedInAsksForNoOtherTry(t *testing.T) {
	p := withThree(t)
	p.endsBy(false, keyboardUSB)
	p.findsAll("u1", "u2", "u3")
	p.becomes(module.Stopping, guest.CauseEnded, false)
	p.sees()
	p.happens(blamed{keyboardUSB})
	p.did = nil
	p.becomes(module.Stopped, guest.CauseEnded, true)
	if slices.Contains(p.did, "again") {
		t.Errorf("%q", p.did)
	}
	p.did = nil
	p.sees(mouse)
	p.want("and one is plugged in", skipsNone, "again")
}
func TestADeviceThatIsLeftOutSaysSoOnItsPageAndNothingIsSaved(t *testing.T) {
	for _, bad := range []string{keyboardID, keyboardUSB} {
		onRig(t, func(r *rig) {
			r.light(keyboardID, desktop, "#FF0000")
			r.light(mouseID, desktop, "#00FF00")
			r.p.plugsIn(theKeyboard)
			r.p.plugsIn(theMouse)
			s := serviceOf(t, r)
			defer s.Close()
			r.begins()
			r.p.set(func() { r.p.bad = bad })
			before := r.files()
			r.p.dies(guest.CauseEnded, false)
			time.Sleep(time.Minute)
			if entry, _ := entryOf(t, s); entry["failed"] != true || entry["status"] != "error" || entry["missing"] != nil {
				t.Errorf("%s: the page says %v", bad, entry)
			}
			if st := r.status(mouseID); !st.Ready() || r.p.started() != 4 || r.logged(outLine) != 1 || r.logged("left out") != 1 {
				t.Errorf("%s: the mouse is %+v, %d starts, %q", bad, st, r.p.started(), r.lines)
			}
			if !maps.Equal(r.files(), before) {
				t.Errorf("%s: something was written: %v", bad, r.files())
			}
			r.p.set(func() { r.p.bad = "" })
			time.Sleep(time.Hour)
			if r.status(keyboardID).Ready() {
				t.Errorf("%s: tried again without a reason", bad)
			}
			for _, on := range []bool{false, true} {
				if err := r.reg.SetOn(keyboardID, on, module.StopWait); err != nil {
					t.Fatal(err)
				}
			}
			if st := r.status(keyboardID); !st.Ready() || r.p.started() != 4 {
				t.Errorf("%s: off and on, and it is well now: %+v, %d starts", bad, st, r.p.started())
			}
		})
	}
}

func TestAQuickOffAndOnIsSeenWhileTheDiskIsSlow(t *testing.T) {
	onRig(t, func(r *rig) {
		r.p.plugsIn(theKeyboard)
		r.p.set(func() { r.p.bad = keyboardID })
		r.begins()
		time.Sleep(time.Minute)
		r.p.set(func() { r.p.bad = "" })
		r.mu.Lock()
		r.slowDisk = 3 * time.Second
		r.mu.Unlock()
		r.plugs(func() { r.p.plugsIn(theMouse) })
		for _, on := range []bool{false, true} {
			if err := r.reg.SetOn(keyboardID, on, module.StopWait); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(10 * time.Second)
		if st := r.status(keyboardID); !st.Ready() {
			t.Errorf("%+v, %q", st, r.lines)
		}
	})
}

func (r *rig) files() map[string]string {
	r.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(r.dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		out[path] = string(text)
		return err
	})
	if err != nil {
		r.Fatal(err)
	}
	return out
}
