// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

const (
	pretendEnv    = "COMMANDER_PRETEND_EXE"
	toyKeyboardID = "razer-toy-keyboard"
	toyMouseID    = "razer-toy-mouse"
	plenty        = 30 * time.Second

	oneSecondOfLog = 1100 * time.Millisecond
)

type real struct {
	*rig
	file string
}

func withRealProgram(t *testing.T, names ...string) *real {
	t.Helper()
	path := os.Getenv(pretendEnv)
	if path == "" {
		t.Skipf("%s has no path", pretendEnv)
	}
	if !strings.HasPrefix(filepath.Base(path), "pretend") {
		t.Fatalf("%s isn't the pretend program, and another one opens the devices of this PC", path)
	}
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(text)
	r := &real{rig: &rig{T: t, dir: t.TempDir(), sw: gameswitch.New(gameswitch.LeadNone), running: map[string]bool{}}}
	r.file = filepath.Join(r.dir, "follow.txt")
	r.put("profiles/desktop.toml", "[devices]\nkb7 = 0\n")
	if r.reg, err = module.NewRegistry(nil, module.Settings{}, nil); err != nil {
		t.Fatal(err)
	}
	o := r.options()
	o.Program = func() (string, string, bool) { return path, hex.EncodeToString(sum[:]), true }
	o.Version, o.Args = "v0.4.0", append([]string{"--follow", r.file}, names...)
	o.Plugged = func([]uint16) ([]device.Plugged, error) {
		return []device.Plugged{{Vendor: 0x1532, Product: keyboard}, {Vendor: 0x1e71, Product: 0xff02}}, nil
	}
	r.d = New(o)
	r.reg.Start(context.Background(), r.host)
	r.reg.OnSwitch(r.d.Switched)
	r.d.Begin()
	t.Cleanup(func() {
		began := time.Now()
		if !r.d.Stop(guest.WhyQuit, StopWait) || !r.reg.Stop(module.StopWait) {
			t.Error("not everything stopped")
		}
		t.Logf("stopped after %v", time.Since(began))
	})
	return r
}

func (r *real) happens(what string) {
	r.Helper()
	f, err := os.OpenFile(r.file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		r.Fatal(err)
	}
	if _, err := f.WriteString(what + "\r\n"); err != nil {
		r.Fatal(err)
	}
	if err := f.Close(); err != nil {
		r.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	r.d.PluggedChanged()
}

func (r *real) until(what string, is func() bool) {
	r.Helper()
	for end := time.Now().Add(plenty); !is(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.Fatalf("still not: %s\n%s", what, strings.Join(r.lines, "\n"))
		}
	}
}

func (r *real) page(id string) unit.Status {
	i, ok := r.reg.Instance(module.ID(id)).(*unit.Instance)
	if !ok {
		return unit.Status{}
	}
	return i.View().Status
}

var frameRow = regexp.MustCompile(`"sent (\w+) (?:[0-9a-f]{2} ){7}0f 03 00 00 00 00 [0-9a-f]{2} ([0-9a-f]{2} [0-9a-f]{2} [0-9a-f]{2})`)

func (r *real) frames(name string) (n int, last string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, line := range r.lines {
		if m := frameRow.FindStringSubmatch(line); m != nil && m[1] == name {
			n, last = n+1, m[2]
		}
	}
	return n, last
}

func (r *real) isLit(name, color string) {
	r.Helper()
	r.until(name+" is "+color, func() bool { _, last := r.frames(name); return last == color })
}

func (r *real) turns(id string, on bool) {
	r.Helper()
	if err := r.reg.SetOn(module.ID(id), on, module.StopWait); err != nil {
		r.Fatal(err)
	}
}

func (r *real) lights(id, zone, color string) {
	r.Helper()
	r.put(fmt.Sprintf("devices/%s/profiles/desktop.toml", id), fmt.Sprintf("[[zone]]\nid = %q\neffect = \"color\"\ncolors = [%q]\nbrightness = 100\n", zone, color))
}

func TestARealDeviceIsTurnedOffAndOnTenTimes(t *testing.T) {
	r := withRealProgram(t, "keyboard", "mouse")
	r.lights(toyKeyboardID, "keys", "#FF8800")
	r.lights(toyMouseID, "logo", "#00FF11")
	r.isLit("keyboard", "ff 88 00")
	r.isLit("mouse", "00 ff 11")
	mice, _ := r.frames("mouse")
	for n := range 10 {
		before, _ := r.frames("keyboard")
		r.turns(toyKeyboardID, false)
		if phase := r.reg.Phase(toyKeyboardID); phase != module.Stopped {
			t.Fatalf("turned off %d times, and it is %s", n+1, phase)
		}
		r.turns(toyKeyboardID, true)
		r.until("lit again", func() bool { now, _ := r.frames("keyboard"); return now > before })
		time.Sleep(oneSecondOfLog)
	}
	if now, last := r.frames("mouse"); now != mice || last != "00 ff 11" {
		t.Errorf("the mouse got %d frames, and before that %d", now, mice)
	}
	if r.logged("devices: version") != 1 {
		t.Error("the program was started more than once")
	}
}

func TestARealDeviceThatHangsIsTurnedOff(t *testing.T) {
	r := withRealProgram(t, "keyboard", "mouse")
	r.lights(toyKeyboardID, "keys", "#FF8800")
	r.lights(toyMouseID, "logo", "#00FF11")
	r.isLit("keyboard", "ff 88 00")
	r.isLit("mouse", "00 ff 11")
	r.happens("hangs keyboard")
	r.lights(toyKeyboardID, "keys", "#0000FF")
	r.reg.Reload(toyKeyboardID)
	r.until("it is silent", func() bool { return r.page(toyKeyboardID).Refusal.Kind == device.Silent })
	began := time.Now()
	r.turns(toyKeyboardID, false)
	if took, phase := time.Since(began), r.reg.Phase(toyKeyboardID); took > module.StopWait+time.Second || phase != module.StillStopping {
		t.Errorf("after %v it is %s", took, phase)
	}
	r.lights(toyMouseID, "logo", "#123456")
	r.reg.Reload(toyMouseID)
	r.isLit("mouse", "12 34 56")
	r.happens("goes_on keyboard")
	r.until("it is let go", func() bool { return r.reg.Phase(toyKeyboardID) == module.Stopped })
	r.turns(toyKeyboardID, true)
	r.isLit("keyboard", "00 00 ff")
}

func TestARealProgramWhoseDeviceHangsEndsInTime(t *testing.T) {
	r := withRealProgram(t, "keyboard")
	r.lights(toyKeyboardID, "keys", "#FF8800")
	r.isLit("keyboard", "ff 88 00")
	r.happens("hangs keyboard")
	r.lights(toyKeyboardID, "keys", "#0000FF")
	r.reg.Reload(toyKeyboardID)
	r.until("it is silent", func() bool { return r.page(toyKeyboardID).Refusal.Kind == device.Silent })
	began := time.Now()
	if !r.d.Stop(guest.WhyQuit, StopWait) || time.Since(began) > StopWait {
		t.Errorf("not ended after %v", time.Since(began))
	}
	if !r.reg.Stop(time.Second) {
		t.Error("the device isn't free, and its program is gone")
	}
}

func TestARealMouseThatOnlyReads(t *testing.T) {
	r := withRealProgram(t, "read_only_mouse")
	const id = "razer-toy-read-only-mouse"
	r.until("it is ready", func() bool { return r.page(id).Ready() })
	if st := r.page(id); st.Read.Firmware != "1.2" {
		t.Errorf("%+v", st)
	}
	time.Sleep(2 * time.Second)
	if n, _ := r.frames("read_only_mouse"); n != 0 {
		t.Errorf("%d frames", n)
	}
}

func TestARealDeviceThatEndsTheProgramIsLeftOutAndTheOtherGoesOn(t *testing.T) {
	for _, words := range []string{"overflows keyboard", "panics_twice keyboard", "list_overflows keyboard"} {
		t.Run(words, func(t *testing.T) {
			r := withRealProgram(t, "keyboard", "mouse")
			r.lights(toyKeyboardID, "keys", "#FF8800")
			r.lights(toyMouseID, "logo", "#00FF11")
			r.isLit("keyboard", "ff 88 00")
			r.isLit("mouse", "00 ff 11")
			r.happens(words)
			r.lights(toyKeyboardID, "keys", "#0000FF")
			r.reg.Reload(toyKeyboardID)
			isOut := func() bool { return r.page(toyKeyboardID).Refusal.Kind == device.Failed }
			r.until("the keyboard is left out", isOut)
			r.until("the mouse is ready", func() bool { return r.page(toyMouseID).Ready() })
			time.Sleep(oneSecondOfLog)
			r.lights(toyMouseID, "logo", "#123456")
			r.reg.Reload(toyMouseID)
			r.isLit("mouse", "12 34 56")
			time.Sleep(3 * time.Second)
			const line = "devices: 1532:ff02 razer-toy-keyboard is left out: the program ended twice while it worked on it"
			if starts := r.logged("devices: version"); starts != 3 || r.logged(line) != 1 || !isOut() || !r.page(toyMouseID).Ready() {
				t.Errorf("%d starts, the keyboard is %+v, the mouse %+v, %q", starts, r.page(toyKeyboardID), r.page(toyMouseID), r.lines)
			}
			if err := os.Remove(r.file); err != nil {
				t.Fatal(err)
			}
			r.turns(toyKeyboardID, false)
			r.turns(toyKeyboardID, true)
			r.until("it ends the program once more", func() bool { return r.logged("devices: version") == 4 })
			r.until("both are ready", func() bool { return r.page(toyKeyboardID).Ready() && r.page(toyMouseID).Ready() })
		})
	}
}
