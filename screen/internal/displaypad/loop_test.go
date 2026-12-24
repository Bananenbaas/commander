// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"bytes"
	"context"
	"image/color"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

var red = color.NRGBA{R: 0xff, A: 0xff}

func tapButton(pos int, program string) layout.Button {
	return layout.Button{Page: 1, Position: pos, Title: "T", Color: red, Action: []action.Step{action.Run{Program: program}}}
}

const patience = time.Minute

// harness runs the loop over a fake DisplayPad.
type harness struct {
	t      *testing.T
	pad    *fakePad
	runner *fakeRunner
	reload chan struct{}
	locks  chan bool
	cancel context.CancelFunc
	done   chan struct{}

	mu       sync.Mutex
	running  map[string]bool
	setup    *Setup
	statuses []Status
	polled   int

	// Plugins, set by prepare; nil without them.
	look    func(layout.Button) layout.Button
	values  chan struct{}
	pressed func(layout.PluginValue, string, bool)

	// The game profile switched to by hand, set by prepare; nil: none.
	sw *gameswitch.Switch
	// steps runs the buttons' steps when prepare sets it; nil: runner.
	steps Runner
	// logf is the loop's log when prepare sets it; nil: the test's.
	logf  func(string, ...any)
	open  func() (Transport, error)
	judge *device.Judge
	poll  time.Duration
}

func start(t *testing.T, setup *Setup, prepare func(h *harness)) *harness {
	t.Helper()
	h := &harness{
		t: t, pad: newFakePad(), runner: &fakeRunner{},
		reload: make(chan struct{}, 1), locks: make(chan bool, 4),
		running: map[string]bool{}, setup: setup, done: make(chan struct{}),
	}
	if prepare != nil {
		prepare(h)
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	var steps Runner = h.runner
	logf := h.logf
	if logf == nil {
		logf = t.Logf
	}
	if h.steps != nil {
		steps = h.steps
	}
	if h.open == nil {
		h.open = h.pad.Open
	}
	if h.poll == 0 {
		h.poll = 20 * time.Millisecond
	}
	d := Deps{
		Open: h.open,
		Load: func() (*Setup, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.setup, nil
		},
		Running: func(names []string) (map[string]bool, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.polled++
			out := map[string]bool{}
			for _, n := range names {
				out[n] = h.running[n]
			}
			return out, nil
		},
		Steps:  steps,
		Reload: h.reload,
		Locks:  h.locks,
		Status: func(s Status) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.statuses = append(h.statuses, s)
		},
		Logf:    logf,
		Poll:    h.poll,
		Retry:   60 * time.Millisecond,
		Answer:  patience,
		Look:    h.look,
		Values:  h.values,
		Pressed: h.pressed,
		Switch:  h.sw,
		Judge:   h.judge,
	}
	go func() {
		defer close(h.done)
		if err := Run(ctx, d); err != nil {
			t.Error(err)
		}
	}()
	t.Cleanup(h.stop)
	return h
}

// stop ends the loop and fails the test when it does not end at once.
func (h *harness) stop() {
	h.cancel()
	select {
	case <-h.done:
	case <-time.After(patience):
		h.t.Fatal("the loop did not stop")
	}
}

func (h *harness) status() Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.statuses) == 0 {
		return Status{}
	}
	return h.statuses[len(h.statuses)-1]
}

func (h *harness) setRunning(name string, on bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.running[name] = on
}

func (h *harness) polls() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.polled
}

func (h *harness) rounds(n int) {
	h.t.Helper()
	end := h.polls() + n
	h.until("the loop's next polls", func() bool { return h.polls() >= end })
}

func (h *harness) quiet() {
	h.t.Helper()
	h.rounds(2)
}

func (h *harness) pressesRead() {
	h.t.Helper()
	h.until("the key reports to be read", func() bool { return len(h.pad.in) == 0 })
	h.quiet()
}

func (h *harness) until(what string, cond func() bool) {
	h.t.Helper()
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	h.t.Fatalf("waited in vain for %s", what)
}

// commands are the command reports among ws.
func commands(ws []wrote) [][]byte {
	var out [][]byte
	for _, w := range ws {
		if !w.data {
			out = append(out, w.r)
		}
	}
	return out
}

// keysSent counts the key announces among ws.
func keysSent(ws []wrote) int {
	n := 0
	for _, c := range commands(ws) {
		if c[0] == 0x21 && c[3] == 0x00 {
			n++
		}
	}
	return n
}

// picturesComplete reports whether all twelve key pictures are in ws in full:
// the last announce is followed by all of its data reports.
func picturesComplete(ws []wrote) bool {
	if keysSent(ws) != Keys {
		return false
	}
	last := 0
	for i, w := range ws {
		if !w.data && w.r[0] == 0x21 && w.r[3] == 0x00 {
			last = i
		}
	}
	return len(ws)-1-last >= keyImageLen/DataLen
}

func setupWith(buttons map[string][]layout.Button, games ...layout.Game) *Setup {
	return &Setup{Games: games, Pad: &layout.Pad{Brightness: 40, Buttons: buttons}}
}

var starCitizen = layout.Game{Name: "Star Citizen", Program: "StarCitizen.exe", File: "profiles/star-citizen.toml"}

func TestStartThenImagesInOrder(t *testing.T) {
	h := start(t, setupWith(map[string][]layout.Button{"desktop.toml": {tapButton(0, "a.exe")}}), nil)
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	h.until("the status", func() bool { return h.status().Connected })
	h.stop()
	ws := h.pad.writes()
	want := [][]byte{startCommand(), brightnessCommand(40)}
	for k := 0; k < Keys; k++ {
		want = append(want, keyCommand(k))
	}
	if got := commands(ws); !reflect.DeepEqual(got, want) {
		t.Fatalf("commands:\n% x\nwant\n% x", got, want)
	}
	// Each announce is followed by exactly 31 data reports before the next
	// command: one key at a time.
	run := -1
	for i, w := range ws {
		switch {
		case !w.data && w.r[0] == 0x21:
			if run >= 0 && run != 31 {
				t.Fatalf("write %d: an announce after %d data reports", i, run)
			}
			run = 0
		case !w.data:
			if run >= 0 {
				t.Fatalf("write %d: a command inside an image", i)
			}
		default:
			if run < 0 {
				t.Fatalf("write %d: data before an announce", i)
			}
			run++
		}
	}
	if run != 31 {
		t.Fatalf("the last image had %d data reports", run)
	}
	// Key 0's image: 306 zero bytes, then blue, green, red pixels; the red
	// frame of the built-in style is in it.
	first := ws[3].r
	if !bytes.Equal(first[:keyImageSkip], make([]byte, keyImageSkip)) {
		t.Fatal("the first 306 bytes of an image are not zero")
	}
	var data []byte
	for _, w := range ws[3 : 3+31] {
		data = append(data, w.r...)
	}
	sawRed := false
	for i := keyImageSkip; i < keyImageSkip+Side*Side*3; i += 3 {
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 0xff {
			sawRed = true
		}
	}
	if !sawRed {
		t.Fatal("no red pixel in key 0's image")
	}
}

func TestNothingOutsideTheProtocol(t *testing.T) {
	setup := setupWith(map[string][]layout.Button{
		"desktop.toml":      {tapButton(0, "a.exe")},
		"star-citizen.toml": {tapButton(5, "b.exe")},
	}, starCitizen)
	h := start(t, setup, nil)
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	h.locks <- true
	h.until("the panel", func() bool { return len(commands(h.pad.writes())) >= 2+Keys+2 })
	h.locks <- false
	h.until("the pictures again", func() bool { return keysSent(h.pad.writes()) == 2*Keys })
	h.setRunning(starCitizen.Program, true)
	h.until("the game's pictures", func() bool { return keysSent(h.pad.writes()) == 3*Keys })
	h.mu.Lock()
	h.setup = setupWith(map[string][]layout.Button{"star-citizen.toml": {tapButton(5, "c.exe")}}, starCitizen)
	h.setup.Pad.Brightness = 90
	h.mu.Unlock()
	h.reload <- struct{}{}
	h.until("the brightness", func() bool {
		for _, c := range commands(h.pad.writes()) {
			if bytes.Equal(c, brightnessCommand(90)) {
				return true
			}
		}
		return false
	})
	h.stop()
	for i, w := range h.pad.writes() {
		if w.data {
			if len(w.r) != DataLen {
				t.Errorf("write %d: a data report of %d bytes", i, len(w.r))
			}
			continue
		}
		if !Allowed(w.r) {
			t.Errorf("write %d: % x is not in docs/DISPLAYPAD.md", i, w.r)
		}
	}
}

func TestAllowed(t *testing.T) {
	for _, c := range [][]byte{startCommand(), brightnessCommand(0), brightnessCommand(100), keyCommand(0), keyCommand(11), panelCommand()} {
		if !Allowed(c) {
			t.Errorf("% x refused", c[:13])
		}
	}
	wrong := [][]byte{
		command(0x11, 0x00, 0x00, 0x00, 0x00), // the version read: observed, never sent
		brightnessCommand(101),
		keyCommand(12),
		command(0x11, 0x80, 0x00, 0x00, 0x01, 0x01),
		startCommand()[:5],
		nil,
	}
	for _, c := range wrong {
		if Allowed(c) {
			t.Errorf("% x allowed", c)
		}
	}
}

func TestStartNotAnsweredIsTriedAgainAlone(t *testing.T) {
	h := start(t, setupWith(nil), func(h *harness) { h.pad.silent = true })
	h.until("three starts", func() bool { return len(commands(h.pad.writes())) >= 3 })
	h.stop()
	for i, c := range commands(h.pad.writes()) {
		if !bytes.Equal(c, startCommand()) {
			t.Fatalf("command %d is % x; only the start may be sent", i, c[:5])
		}
	}
	for _, w := range h.pad.writes() {
		if w.data {
			t.Fatal("data was sent to a DisplayPad that did not start")
		}
	}
	if h.status().Connected {
		t.Fatal("a DisplayPad that does not answer counts as connected")
	}
	if n := h.pad.openCount(); n < 3 {
		t.Fatalf("opened %d times", n)
	}
}

func TestPicturesNotTakenDoNotHang(t *testing.T) {
	h := start(t, setupWith(nil), func(h *harness) { h.pad.noTake = true })
	h.until("the failure", func() bool { return h.status().PicturesFailed })
	h.until("a second start", func() bool {
		n := 0
		for _, c := range commands(h.pad.writes()) {
			if bytes.Equal(c, startCommand()) {
				n++
			}
		}
		return n >= 2
	})
	h.cancel()
	before := len(commands(h.pad.writes()))
	h.stop()
	// After the first image went unanswered, the next command is a start.
	cs := commands(h.pad.writes())
	if n := len(cs) - before; n > 3 {
		t.Fatalf("%d commands sent after the stop", n)
	}
	if !bytes.Equal(cs[2], keyCommand(0)) || !bytes.Equal(cs[3], startCommand()) {
		t.Fatalf("commands % x", cs[:4])
	}
	h.pad.set(func(f *fakePad) { f.noTake = false })
}

func TestPicturesFailedEndsWhenTheyGoThrough(t *testing.T) {
	h := start(t, setupWith(nil), func(h *harness) { h.pad.noTake = true })
	h.until("the failure", func() bool { return h.status().PicturesFailed })
	h.pad.set(func(f *fakePad) { f.noTake = false })
	h.until("the pictures", func() bool { s := h.status(); return s.Connected && !s.PicturesFailed })
}

func TestBaseCampMakesItLetGo(t *testing.T) {
	h := start(t, setupWith(nil), nil)
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	h.setRunning(procs.BaseCamp[3], true)
	h.until("Base Camp", func() bool { s := h.status(); return s.BaseCamp && !s.Connected })
	if h.pad.isOpen() {
		t.Fatal("the DisplayPad is still open while Base Camp runs")
	}
	n := len(h.pad.writes())
	h.rounds(5)
	if len(h.pad.writes()) != n {
		t.Fatal("something was sent while Base Camp runs")
	}
	h.setRunning(procs.BaseCamp[3], false)
	h.until("the pictures again", func() bool { return keysSent(h.pad.writes()) == 2*Keys })
	if s := h.status(); s.BaseCamp || !s.Connected {
		t.Fatalf("status %+v after Base Camp closed", s)
	}
}

func TestBaseCampAtTheStartOpensNothing(t *testing.T) {
	h := start(t, setupWith(nil), func(h *harness) { h.running["Base Camp.exe"] = true })
	h.until("Base Camp", func() bool { return h.status().BaseCamp })
	h.rounds(3)
	if h.pad.openCount() != 0 {
		t.Fatal("the DisplayPad was opened while Base Camp runs")
	}
}

func TestLockAndUnlock(t *testing.T) {
	dir := t.TempDir()
	lock := writePNG(t, dir, "lock.png", 40, 12)
	setup := setupWith(nil)
	setup.Pad.LockPicture = lock
	h := start(t, setup, nil)
	h.until("twelve pictures", func() bool { return picturesComplete(h.pad.writes()) })
	before := len(h.pad.writes())
	h.locks <- true
	h.until("the lock picture", func() bool { return len(h.pad.writes()[before:]) >= 3+2*panelLen/DataLen })
	h.quiet()
	locked := h.pad.writes()[before:]
	if got, want := commands(locked), [][]byte{startCommand(), panelCommand(), panelCommand()}; !reflect.DeepEqual(got, want) {
		t.Fatalf("on lock:\n% x\nwant\n% x", got, want)
	}
	if n := len(locked); n != 3+2*panelLen/DataLen {
		t.Fatalf("on lock %d reports, want %d", n, 3+2*panelLen/DataLen)
	}
	for _, w := range locked[2 : 2+panelLen/DataLen] {
		if !bytes.Equal(w.r, make([]byte, DataLen)) {
			t.Fatal("the black panel is not all zero")
		}
	}
	// A key press while locked does nothing.
	h.mu.Lock()
	h.setup.Pad.Buttons = map[string][]layout.Button{"desktop.toml": {tapButton(1, "a.exe")}}
	h.mu.Unlock()
	h.pad.press(1)
	h.pad.press()
	h.pressesRead()
	if got := h.runner.list(); len(got) != 0 {
		t.Fatalf("steps run while locked: %q", got)
	}

	before = len(h.pad.writes())
	h.locks <- false
	h.until("the pictures again", func() bool { return keysSent(h.pad.writes()[before:]) == Keys })
	unlocked := commands(h.pad.writes()[before:])
	want := [][]byte{panelCommand()}
	for k := 0; k < Keys; k++ {
		want = append(want, keyCommand(k))
	}
	if !reflect.DeepEqual(unlocked, want) {
		t.Fatalf("on unlock:\n% x\nwant\n% x", unlocked, want)
	}
}

func TestLockWithoutPictureIsBlack(t *testing.T) {
	h := start(t, setupWith(nil), nil)
	h.until("twelve pictures", func() bool { return picturesComplete(h.pad.writes()) })
	before := len(h.pad.writes())
	h.locks <- true
	h.until("the black panel", func() bool { return len(commands(h.pad.writes()[before:])) == 2 })
	h.quiet()
	if got := commands(h.pad.writes()[before:]); !reflect.DeepEqual(got, [][]byte{startCommand(), panelCommand()}) {
		t.Fatalf("on lock % x", got)
	}
}

func TestGameProfileSwitchSendsTwelve(t *testing.T) {
	setup := setupWith(map[string][]layout.Button{
		"desktop.toml":      {tapButton(0, "a.exe")},
		"star-citizen.toml": {tapButton(0, "b.exe")},
	}, starCitizen)
	h := start(t, setup, nil)
	h.until("twelve pictures", func() bool { return picturesComplete(h.pad.writes()) })
	before := len(h.pad.writes())
	h.setRunning(starCitizen.Program, true)
	h.until("the game's pictures", func() bool { return keysSent(h.pad.writes()[before:]) == Keys })
	h.quiet()
	if n := keysSent(h.pad.writes()[before:]); n != Keys {
		t.Fatalf("%d pictures on the switch, want %d", n, Keys)
	}
	h.pad.press(0)
	h.until("the game's step", func() bool { return len(h.runner.list()) == 1 })
	if got := h.runner.list()[0]; got != "tap b.exe at DisplayPad position 0" {
		t.Fatalf("ran %q", got)
	}
	// Back to Desktop: twelve again.
	before = len(h.pad.writes())
	h.setRunning(starCitizen.Program, false)
	h.until("Desktop's pictures", func() bool { return keysSent(h.pad.writes()[before:]) == Keys })
}

var dayZ = layout.Game{Name: "DayZ", Program: "DayZ_x64.exe", File: "profiles/dayz.toml"}

// sawRedAt reports whether the image sent after the first announce of key k
// in ws has a red pixel.
func sawRedAt(ws []wrote, k int) bool {
	for i, w := range ws {
		if w.data || !bytes.Equal(w.r, keyCommand(k)) || i+1+31 > len(ws) {
			continue
		}
		var data []byte
		for _, d := range ws[i+1 : i+1+31] {
			data = append(data, d.r...)
		}
		for j := keyImageSkip; j+2 < len(data); j += 3 {
			if data[j] == 0 && data[j+1] == 0 && data[j+2] == 0xff {
				return true
			}
		}
		return false
	}
	return false
}

func TestGameProfileWithoutButtonsShowsDesktops(t *testing.T) {
	setup := setupWith(map[string][]layout.Button{"desktop.toml": {tapButton(0, "a.exe")}}, starCitizen)
	h := start(t, setup, func(h *harness) { h.running[starCitizen.Program] = true })
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	if !sawRedAt(h.pad.writes(), 0) {
		t.Fatal("key 0 does not show Desktop's button while Star Citizen runs")
	}
	h.pad.press(0)
	h.until("Desktop's step", func() bool { return len(h.runner.list()) == 1 })
	if got := h.runner.list()[0]; got != "tap a.exe at DisplayPad position 0" {
		t.Fatalf("ran %q", got)
	}
}

func TestOwnButtonShowsOnlyItsOwn(t *testing.T) {
	setup := setupWith(map[string][]layout.Button{
		"desktop.toml":      {tapButton(0, "a.exe"), tapButton(1, "a.exe")},
		"star-citizen.toml": {tapButton(5, "b.exe")},
	}, starCitizen)
	h := start(t, setup, nil)
	h.until("twelve pictures", func() bool { return picturesComplete(h.pad.writes()) })
	before := len(h.pad.writes())
	h.setRunning(starCitizen.Program, true)
	h.until("the game's pictures", func() bool { return keysSent(h.pad.writes()[before:]) == Keys })
	ws := h.pad.writes()[before:]
	if sawRedAt(ws, 0) || sawRedAt(ws, 1) || !sawRedAt(ws, 5) {
		t.Fatal("the game profile's keys do not show only its own button")
	}
	h.pad.press(0)
	h.pad.press()
	h.pad.press(5)
	h.until("the game's step", func() bool { return len(h.runner.list()) == 1 })
	h.pressesRead()
	if got := h.runner.list(); !reflect.DeepEqual(got, []string{"tap b.exe at DisplayPad position 5"}) {
		t.Fatalf("ran %q", got)
	}
	// Its last button removed: back to Desktop's, all twelve.
	before = len(h.pad.writes())
	h.mu.Lock()
	h.setup = setupWith(map[string][]layout.Button{"desktop.toml": {tapButton(0, "a.exe"), tapButton(1, "a.exe")}}, starCitizen)
	h.mu.Unlock()
	h.reload <- struct{}{}
	h.until("Desktop's pictures", func() bool { return keysSent(h.pad.writes()[before:]) == Keys })
	if !sawRedAt(h.pad.writes()[before:], 0) {
		t.Fatal("key 0 does not show Desktop's button again")
	}
}

func TestSwitchBetweenProfilesOnDesktopsButtonsSendsNothing(t *testing.T) {
	setup := setupWith(map[string][]layout.Button{"desktop.toml": {tapButton(0, "a.exe")}}, starCitizen, dayZ)
	h := start(t, setup, nil)
	h.until("twelve pictures", func() bool { return picturesComplete(h.pad.writes()) })
	before := len(h.pad.writes())
	h.setRunning(starCitizen.Program, true)
	h.game("Star Citizen", "Star Citizen")
	h.setRunning(dayZ.Program, true)
	h.game("DayZ", "DayZ")
	h.pad.press(0)
	h.until("Desktop's step", func() bool { return len(h.runner.list()) == 1 })
	h.pad.press()
	h.setRunning(dayZ.Program, false)
	h.game("Star Citizen again", "Star Citizen")
	h.quiet()
	if n := len(h.pad.writes()[before:]); n != 0 {
		t.Fatalf("%d reports sent on switches that keep Desktop's buttons", n)
	}
	// The control: the loop did follow the switches. Star Citizen is
	// active; once it has a button of its own all twelve go.
	h.mu.Lock()
	h.setup = setupWith(map[string][]layout.Button{
		"desktop.toml":      {tapButton(0, "a.exe")},
		"star-citizen.toml": {tapButton(3, "b.exe")},
	}, starCitizen, dayZ)
	h.mu.Unlock()
	h.reload <- struct{}{}
	h.until("Star Citizen's pictures", func() bool { return keysSent(h.pad.writes()[before:]) == Keys })
	if !sawRedAt(h.pad.writes()[before:], 3) {
		t.Fatal("key 3 does not show Star Citizen's button")
	}
}

func TestReloadSendsWhatChanged(t *testing.T) {
	h := start(t, setupWith(map[string][]layout.Button{"desktop.toml": {tapButton(0, "a.exe")}}), nil)
	h.until("twelve pictures", func() bool { return picturesComplete(h.pad.writes()) })
	before := len(h.pad.writes())
	changed := tapButton(4, "a.exe")
	changed.Title = "New"
	h.mu.Lock()
	h.setup = setupWith(map[string][]layout.Button{"desktop.toml": {tapButton(0, "a.exe"), changed}})
	h.mu.Unlock()
	h.reload <- struct{}{}
	h.until("the changed key", func() bool { return keysSent(h.pad.writes()[before:]) == 1 })
	h.quiet()
	if got := commands(h.pad.writes()[before:]); !reflect.DeepEqual(got, [][]byte{keyCommand(4)}) {
		t.Fatalf("after the reload % x", got)
	}
}

func TestPressed(t *testing.T) {
	for k := 0; k < Keys; k++ {
		r := make([]byte, CommandLen)
		r[0] = 0x01
		if k < 7 {
			r[42] = []byte{0x02, 0x04, 0x08, 0x10, 0x20, 0x40, 0x80}[k]
		} else {
			r[47] = []byte{0x01, 0x02, 0x04, 0x08, 0x10}[k-7]
		}
		down, ok := Pressed(r)
		if !ok {
			t.Fatalf("key %d: not a key report", k)
		}
		for j := 0; j < Keys; j++ {
			if down[j] != (j == k) {
				t.Fatalf("bits of position %d read as %v", k, down)
			}
		}
	}
	if _, ok := Pressed(command(0x21, 0x00, 0xff, 0xff)); ok {
		t.Fatal("an answer read as a key report")
	}
	if _, ok := Pressed([]byte{0x01, 0x00}); ok {
		t.Fatal("a short report read as a key report")
	}
}

func TestKeyPressRunsTheSteps(t *testing.T) {
	hold := layout.Button{Page: 1, Position: 7, Color: red, Mode: layout.Hold, Action: []action.Step{action.Chord{Keys: []action.Key{4}}}}
	confirm := tapButton(11, "late.exe")
	confirm.Confirm = 80 * time.Millisecond
	h := start(t, setupWith(map[string][]layout.Button{"desktop.toml": {tapButton(2, "a.exe"), hold, confirm}}), nil)
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	h.pad.press(2)
	h.pad.press()
	h.pad.press(7)
	h.pad.press(7, 3) // key 3 has no button
	h.pad.press()
	h.pad.press(11)
	want := []string{
		"tap a.exe at DisplayPad position 2",
		"down at DisplayPad position 7",
		"up at DisplayPad position 7",
		"tap late.exe at DisplayPad position 11",
	}
	h.until("the steps", func() bool { return len(h.runner.list()) == len(want) })
	h.rounds(8)
	if got := h.runner.list(); !reflect.DeepEqual(got, want) {
		t.Fatalf("steps %q, want %q", got, want)
	}
}

func TestReleaseBeforeConfirmRunsNothing(t *testing.T) {
	b := tapButton(11, "late.exe")
	b.Confirm = time.Hour
	p := showKeys(t, nil, b)
	p.pad.press(11)
	p.read(patience)
	if p.confirm == nil {
		t.Fatal("the press does not wait for its Confirm")
	}
	p.pad.press()
	p.read(patience)
	if p.confirm != nil {
		t.Error("the press still waits for its Confirm after the release")
	}
	if got := p.runner.list(); len(got) != 0 {
		t.Errorf("steps %q", got)
	}
}

func TestHeldKeysAreLetGoWhenItCloses(t *testing.T) {
	hold := layout.Button{Page: 1, Position: 0, Color: red, Mode: layout.Hold, Action: []action.Step{action.Chord{Keys: []action.Key{4}}}}
	h := start(t, setupWith(map[string][]layout.Button{"desktop.toml": {hold}}), nil)
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	h.pad.press(0)
	h.until("the hold", func() bool { return len(h.runner.list()) == 1 })
	h.setRunning("Base Camp.exe", true)
	h.until("the release", func() bool { return len(h.runner.list()) == 2 })
	if got := h.runner.list()[1]; got != "up at DisplayPad position 0" {
		t.Fatalf("got %q", got)
	}
}
