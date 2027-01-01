// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	readerID   = "razer-reader"
	livesOfOne = 60
	lives      = 150
)

var theReader = toy("reader", "mouse")

type living struct {
	*rig
	r      *rand.Rand
	seed   uint64
	colors map[string]map[string]string
	saves  int
	paused bool
	asleep bool
	did    []string
	bad    []string
}

func (l *living) chance(percent int) bool { return l.r.IntN(100) < percent }

func (l *living) wrong(format string, args ...any) {
	l.bad = append(l.bad, fmt.Sprintf(format, args...))
}

func (l *living) save(id, file string) {
	l.saves++
	color := fmt.Sprintf("#%06X", l.saves)
	l.light(id, file, color)
	l.p.set(func() { l.colors[id][file] = strings.ToLower(color) })
}

func (l *living) checks(f guest.Found, colors string) {
	if f.Access == guest.AccessRead || l.isOnlyRead(f.Key) {
		l.wrong("%s only reads, and gets %s", f.Key, colors)
	}
	for id, files := range l.colors {
		for _, color := range files {
			if id != f.Key && strings.Contains(colors, color) {
				l.wrong("%s gets %s of %s", f.Key, colors, id)
			}
		}
	}
}

func (l *living) isOnlyRead(id string) bool {
	first, set := l.p.firsts[id]
	return set && len(first.Reasons) == 1 && first.Reasons[0].Reason == guest.ReasonFirmware
}

func (l *living) within(what string, most time.Duration, do func()) {
	began := time.Now()
	do()
	if took := time.Since(began); took > most {
		l.wrong("%s took %v, and may take %v", what, took, most)
	}
}

func (l *living) looksAtPages(when string) {
	synctest.Wait()
	l.p.mu.Lock()
	ready := map[string]bool{}
	for _, u := range l.p.uses {
		ready[l.p.units[u.at.Unit].Key] = u.last.State == guest.StateReady
	}
	l.p.mu.Unlock()
	for _, id := range []string{keyboardID, mouseID, readerID} {
		if l.status(id).Ready() && !ready[id] {
			l.wrong("%s: the page of %s shows ready, and it isn't", when, id)
		}
	}
}

func (l *living) tellsOneDevice() {
	l.p.mu.Lock()
	defer l.p.mu.Unlock()
	if len(l.p.uses) == 0 {
		return
	}
	u := l.p.uses[l.r.IntN(len(l.p.uses))]
	id := l.p.units[u.at.Unit].Key
	if id == l.p.bad {
		return
	}
	states := []guest.Status{
		says("held", "maker_software"), says("held", "windows_lighting"), says("silent", ""), says("refused", "two_alike"),
		says("refused", ""), says("opening", ""), says("failed", ""),
	}
	s := states[l.r.IntN(len(states))]
	l.did = append(l.did, fmt.Sprintf("%s says %s", id, s.State))
	u.says(s)
}

func (l *living) settlesDevices() {
	l.p.mu.Lock()
	defer l.p.mu.Unlock()
	for _, u := range l.p.uses {
		u.isStuck = false
		if u.last.State == guest.StateReady || l.p.units[u.at.Unit].Key == l.p.bad {
			continue
		}
		first, set := l.p.firsts[l.p.units[u.at.Unit].Key]
		if !set {
			first = says("ready", "")
		}
		u.says(first)
	}
}

func (l *living) acts() {
	ids := []string{keyboardID, mouseID}
	id := ids[l.r.IntN(2)]
	file := []string{desktop, sc}[l.r.IntN(2)]
	n := l.r.IntN(17)
	l.did = append(l.did, fmt.Sprintf("%v: %d %s %s", time.Since(l.began), n, id, file))
	switch n {
	case 0, 1, 2:
		f := []guest.Found{theKeyboard, theMouse, theReader}[l.r.IntN(3)]
		if l.chance(50) {
			l.p.plugsIn(f)
		} else {
			l.p.unplugs(f)
		}
		l.p.set(func() {
			if delete(l.p.firsts, f.Key); l.chance(25) {
				l.p.firsts[f.Key] = says("ready", "firmware")
			}
		})
		l.p.set(func() { l.forgets(f) })
		l.within("a USB change", 0, l.d.PluggedChanged)
	case 3, 4:
		l.tellsOneDevice()
	case 5, 6:
		l.save(id, file)
		l.within("a reload", 0, l.reg.ReloadAll)
	case 7, 8:
		l.mu.Lock()
		l.running["sc.exe"] = !l.running["sc.exe"]
		l.mu.Unlock()
	case 9:
		l.p.dies(guest.CauseEnded, l.chance(40))
	case 10, 11:
		if l.reg.Known(module.ID(id)) {
			go l.reg.SetOn(module.ID(id), l.chance(60), module.StopWait)
		}
	case 12:
		if l.asleep {
			l.within("a wake", 0, l.d.Wake)
		} else {
			l.within("going to sleep", 1500*time.Millisecond, l.d.Sleep)
		}
		l.asleep = !l.asleep
	case 13:
		if l.paused {
			l.within("a resume", 0, l.d.Resume)
			go l.reg.Resume()
		} else {
			l.within("a pause", StopWait, func() { l.d.Pause(StopWait) })
			go l.reg.Pause(module.StopWait)
		}
		l.paused = !l.paused
	case 14:
		l.p.set(func() { l.p.noFile = l.chance(60) })
		if l.chance(50) {
			l.p.set(func() { l.p.noFile = false })
			l.within("a file that came", answerWait, func() { l.d.FileIsThere(context.Background()) })
		}
	case 15:
		l.p.set(func() {
			l.p.hangs, l.p.slow = l.chance(40), time.Duration(l.r.IntN(1500))*time.Millisecond
			for _, u := range l.p.uses {
				u.isStuck = l.chance(30)
			}
		})
	case 16:
		l.mu.Lock()
		l.slowDisk, l.lookFails = time.Duration(l.r.IntN(3))*time.Second, l.chance(30)
		l.slowUSB = []time.Duration{0, 0, time.Second, 2 * lookWait}[l.r.IntN(4)]
		l.mu.Unlock()
	}
}

func (l *living) forgets(f guest.Found) {
	for n, there := range l.p.units {
		if there.Key == f.Key {
			delete(l.p.units, n)
			l.p.closes(func(u *used) bool { return u.at.Unit == n }, guest.StateClosed)
			e := guest.Event{Name: guest.EventGone, Use: guest.Use{Unit: n}, Data: guest.Nothing{}, Run: l.p.run}
			l.p.news <- func() { l.p.o.Event(e) }
		}
	}
}

func (l *living) isQuiet() {
	l.p.set(func() { l.p.hangs, l.p.noFile, l.p.slow = false, false, 0 })
	l.mu.Lock()
	l.slowDisk, l.slowUSB, l.lookFails = 0, 0, false
	l.mu.Unlock()
	l.settlesDevices()
	time.Sleep(time.Minute)
	if l.paused {
		l.d.Resume()
		l.reg.Resume()
	}
	l.d.FileIsThere(context.Background())
	l.d.PluggedChanged()
	time.Sleep(time.Minute)
	l.settlesDevices()
	time.Sleep(5 * time.Minute)
	l.looksAtPages("in the end")
	if n := len(l.p.plugged); n == 0 && l.p.Now().Phase != module.Stopped {
		l.wrong("in the end nothing is plugged in, and the program is %s", l.p.Now().Phase)
	}
	active := desktop
	if l.running["sc.exe"] {
		active = sc
	}
	for id, f := range map[string]guest.Found{keyboardID: theKeyboard, mouseID: theMouse, readerID: theReader} {
		_, plugged := l.p.plugged[f.Name]
		used := plugged && l.reg.On(module.ID(id))
		if used && (l.p.bad == id || l.p.bad == f.USB) {
			wasFound := l.logged("("+id+", ") > 0
			if st := l.status(id); wasFound != (st.Refusal.Kind == device.Failed) {
				l.wrong("in the end %s ends the program, and its page says %+v", id, st)
			}
			continue
		}
		if st := l.status(id); st.Ready() != used {
			l.wrong("in the end %s is plugged in: %v, on: %v, and its page says %+v", id, plugged, l.reg.On(module.ID(id)), st)
		}
		if !used || id == readerID || l.isOnlyRead(id) {
			continue
		}
		want := l.colors[id][active]
		if want == "" {
			want = l.colors[id][desktop]
		}
		if got := l.p.got(id); want != "" && (len(got) == 0 || !strings.Contains(got[len(got)-1], want)) {
			l.wrong("in the end %s has %q, and the active game profile says %s", id, got[max(0, len(got)-3):], want)
		}
	}
}

func liveOnce(t *testing.T, seed uint64) (bad []string, did []string) {
	synctest.Test(t, func(t *testing.T) {
		l := &living{rig: newRig(t), r: rand.New(rand.NewPCG(seed, 5)), seed: seed, colors: map[string]map[string]string{keyboardID: {}, mouseID: {}}}
		l.p.checks = l.checks
		for _, id := range []string{keyboardID, mouseID} {
			for _, file := range []string{desktop, sc} {
				if file == desktop || l.chance(50) {
					l.save(id, file)
				}
			}
		}
		if l.chance(70) {
			l.p.plugsIn(theKeyboard)
		}
		for _, f := range []guest.Found{theKeyboard, theMouse} {
			if l.chance(50) {
				l.remembers(f)
			}
		}
		if l.chance(40) {
			l.p.bad = []string{keyboardID, mouseID, readerID, keyboardUSB}[l.r.IntN(4)]
		}
		l.within("the start", 0, func() {
			l.reg.Start(context.Background(), l.host)
			l.reg.OnSwitch(l.d.Switched)
			l.d.Begin()
		})
		for range livesOfOne {
			l.acts()
			l.looksAtPages("at " + l.did[len(l.did)-1])
			time.Sleep(time.Duration(l.r.Int64N(int64([]time.Duration{time.Millisecond, time.Second, 10 * time.Second, 90 * time.Second}[l.r.IntN(4)]))))
		}
		if l.chance(80) {
			l.isQuiet()
		}
		hangs := l.p.hangs
		l.within("the end", StopWait, func() {
			if l.d.Stop(guest.WhyQuit, StopWait) == hangs {
				l.wrong("the end says %v, and it hangs: %v", !hangs, hangs)
			}
		})
		starts := l.p.started()
		l.p.set(func() { l.p.hangs = false })
		l.d.PluggedChanged()
		time.Sleep(time.Hour)
		if l.p.started() != starts {
			l.wrong("it was started after the end")
		}
		if !l.d.Stop(guest.WhyQuit, StopWait) || !l.reg.Stop(module.StopWait) {
			l.wrong("not everything stopped")
		}
		time.Sleep(2 * time.Hour)
		bad, did = l.bad, l.did
	})
	return bad, did
}

func TestAWholeLifeInAnyOrder(t *testing.T) {
	first, most, until := uint64(1), uint64(lives), time.Time{}
	if text := os.Getenv(seedEnv); text != "" {
		seed, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		first, most = seed, 1
	}
	if text := os.Getenv(timeEnv); text != "" {
		d, err := time.ParseDuration(text)
		if err != nil {
			t.Fatal(err)
		}
		first, most, until = rand.Uint64()>>1, 1<<40, time.Now().Add(d)
	}
	n := uint64(0)
	for ; n < most && (until.IsZero() || time.Now().Before(until)); n++ {
		bad, did := liveOnce(t, first+n)
		if len(bad) > 0 {
			t.Fatalf("seed %d, run it again with %s=%d\n%s\n%s", first+n, seedEnv, first+n, strings.Join(slices.Compact(bad), "\n"), strings.Join(did, "\n"))
		}
	}
	t.Logf("%d lives from seed %d", n, first)
}
