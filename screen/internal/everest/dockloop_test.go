// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

type fakeDock struct {
	t       *testing.T
	state   []byte
	queue   [][]byte
	writes  [][]byte
	silent  bool
	ignores bool
	readErr error
}

func (f *fakeDock) Write(r []byte) error {
	r = bytes.Clone(r[1:])
	f.writes = append(f.writes, r)
	switch {
	case r[0] == 0x11 && r[1] == 0x14 && r[3] == 0:
		f.queue = append(f.queue, bytes.Clone(f.state))
	case r[0] == 0x11 && r[1] == 0x14:
		if !dockAllowed(r, f.state) {
			f.t.Errorf("unsafe settings: %x after %x", r, f.state)
		}
		if f.silent {
			return nil
		}
		f.queue = append(f.queue, r)
		if !f.ignores {
			f.state = bytes.Clone(r)
			f.state[3] = 0
		}
	case r[0] == 0x14:
		f.queue = append(f.queue, r)
	}
	return nil
}

func (f *fakeDock) Read(wait time.Duration) ([]byte, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	if len(f.queue) == 0 {
		return nil, device.ErrTimeout
	}
	r := append([]byte{0}, f.queue[0]...)
	f.queue = f.queue[1:]
	return r, nil
}

func (f *fakeDock) Close() error { return nil }

func (f *fakeDock) sent(prefix ...byte) (out [][]byte) {
	for _, r := range f.writes {
		if bytes.HasPrefix(r, prefix) {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeDock) settings() int { return len(f.sent(0x11, 0x14, 0, 1)) }

type fakePC struct {
	percent map[byte]int
	volume  int
	asked   []string
}

func (f *fakePC) Percent(kind byte) (int, bool) {
	f.asked = append(f.asked, fmt.Sprint(kind))
	v, ok := f.percent[kind]
	return v, ok
}

func (f *fakePC) Volume() (int, bool) {
	f.asked = append(f.asked, "volume")
	return f.volume, f.volume >= 0
}

func (f *fakePC) Close() {}

type dockLoop struct {
	*loop
	t    *testing.T
	f    *fakeDock
	pc   *fakePC
	held bool
	now  time.Time
	gone bool
}

func newDockLoop(t *testing.T, saved *layout.EverestDock) *dockLoop {
	d := &dockLoop{t: t, f: &fakeDock{t: t, state: report(t, measuredState)}, pc: &fakePC{volume: -1}, now: time.Date(2026, 12, 29, 10, 42, 5, 0, time.UTC)}
	d.loop = newLoop(Deps{
		Open: func() (Transport, error) {
			if d.held {
				t.Error("opened while Base Camp runs")
			}
			if d.gone {
				return nil, ErrNotFound
			}
			return d.f, nil
		},
		Running: func([]string) (map[string]bool, error) { return map[string]bool{procs.BaseCamp[0]: d.held}, nil },
		PC:      d.pc,
		Local:   func() time.Time { return d.now },
	})
	d.cfg = &layout.Config{}
	d.dock = saved
	t.Cleanup(d.drop)
	return d
}

func (d *dockLoop) second() {
	d.t.Helper()
	d.openAt, d.askAt = time.Time{}, time.Time{}
	d.tick(context.Background())
}

func TestSettingsNeedTheAnswerJustRead(t *testing.T) {
	f := &fakeDock{t: t, state: report(t, measuredState)}
	p := port{io: f}
	r := dockCommand(f.state, *savedDock())
	if p.write(r) == nil {
		t.Fatal("wrote without an answer")
	}
	read := func() {
		t.Helper()
		if err := p.write(stateCommand()); err != nil {
			t.Fatal(err)
		}
		if _, err := p.read(0); err != nil {
			t.Fatal(err)
		}
	}
	read()
	other := bytes.Clone(r)
	other[22]++
	if p.write(other) == nil {
		t.Fatal("changed another byte")
	}
	if p.write(r) == nil {
		t.Fatal("used an answer twice")
	}
	read()
	if err := p.write(r); err != nil {
		t.Fatal(err)
	}
	if _, err := p.read(0); err != nil {
		t.Fatal(err)
	}
	if p.write(r) == nil || f.settings() != 1 {
		t.Fatal("wrote after the echo")
	}
}

func savedDock() *layout.EverestDock {
	d := measuredDock()
	d.Clock, d.MenuColor = "analog", "#00AAFF"
	return &d
}

func TestNoDockTableSendsOnlyTheQuestion(t *testing.T) {
	d := newDockLoop(t, nil)
	d.f.state[6], d.f.state[10] = 0x61, 0x91
	d.pc.percent = map[byte]int{0: 12}
	for range 3 {
		d.second()
	}
	if len(d.f.writes) != 3 || len(d.f.sent(stateCommand()...)) != 3 || len(d.pc.asked) != 0 {
		t.Fatalf("%x %v", d.f.writes, d.pc.asked)
	}
	if time.Until(d.askAt) < 4*time.Second {
		t.Error("asked more often than every five seconds")
	}
	if !d.status.DockRead || d.status.DockNow.MenuColor != "#F0CC20" {
		t.Errorf("%+v", d.status)
	}
}

func TestSettingsOncePerConnection(t *testing.T) {
	saved := savedDock()
	d := newDockLoop(t, saved)
	d.second()
	if d.f.settings() != 1 || !dockMatches(d.f.state, *saved) || !d.inSync() || time.Until(d.askAt) > time.Second {
		t.Fatalf("%x", d.f.writes)
	}
	if got := d.f.sent(0x11, 0x84); len(got) != 1 || !bytes.Equal(got[0], clockCommand(d.now, "analog")) {
		t.Fatalf("clock: %x", got)
	}
	d.f.state[7]++
	for range 5 {
		d.second()
	}
	if d.f.settings() != 1 {
		t.Fatal("wrote again without a save")
	}
	if d.status.DockNow.MenuColor == saved.MenuColor {
		t.Error("the status doesn't follow the dock")
	}
	d.take(Request{Resumed: true})
	d.dock = saved
	d.second()
	if d.f.settings() != 2 {
		t.Fatal("not written after a resume")
	}
	d.take(Request{Resumed: true})
	d.dock = saved
	d.second()
	if d.f.settings() != 2 {
		t.Fatal("written though the dock had it")
	}
	if got := len(d.f.sent(0x11, 0x84)); got != 3 {
		t.Errorf("%d times the clock, want 3", got)
	}
}

func TestSettingsWhenTheDockIsAttached(t *testing.T) {
	d := newDockLoop(t, savedDock())
	d.f.state[4] = 0
	d.second()
	d.second()
	if d.f.settings() != 0 || len(d.f.sent(0x11, 0x84)) != 0 || d.inSync() || time.Until(d.askAt) < 4*time.Second {
		t.Fatalf("%x", d.f.writes)
	}
	d.f.state[4] = 1
	d.second()
	if d.f.settings() != 1 || len(d.f.sent(0x11, 0x84)) != 1 || !d.inSync() {
		t.Fatalf("%x", d.f.writes)
	}
	d.f.state[4], d.f.state[7] = 0, 9
	d.second()
	d.f.state[4] = 2
	d.second()
	if d.f.settings() != 2 || len(d.f.sent(0x11, 0x84)) != 2 {
		t.Fatalf("%x", d.f.writes)
	}
}

func TestSettingsWithoutAnAnswerAreNotRepeated(t *testing.T) {
	d := newDockLoop(t, savedDock())
	d.f.silent = true
	for range 6 {
		d.second()
	}
	if d.f.settings() != 1 {
		t.Fatalf("%d writes without an answer", d.f.settings())
	}
	d.take(Request{Dock: true})
	d.dock = savedDock()
	d.second()
	d.second()
	if d.f.settings() != 2 || d.inSync() {
		t.Fatalf("%d writes after a save", d.f.settings())
	}
	d.f.silent, d.gone = false, true
	d.drop()
	d.second()
	d.gone = false
	d.second()
	if d.f.settings() != 3 || !d.inSync() {
		t.Fatalf("%d writes after it came back", d.f.settings())
	}
}

func TestADockThatIgnoresTheSettings(t *testing.T) {
	d := newDockLoop(t, savedDock())
	d.f.ignores = true
	for range 4 {
		d.second()
	}
	if d.f.settings() != 1 || d.inSync() || !d.status.Connected {
		t.Fatalf("%d writes, %+v", d.f.settings(), d.status)
	}
	d.drop()
	d.openAt = time.Now()
	d.failed(device.ErrTimeout)
	d.second()
	if d.f.settings() != 1 {
		t.Fatal("wrote again after a missed answer")
	}
	d.f.readErr = errors.New("gone")
	d.second()
	d.f.readErr = nil
	d.second()
	if d.f.settings() != 1 {
		t.Fatalf("%d writes after a read error", d.f.settings())
	}
	d.failed(ErrNotFound)
	d.second()
	if d.f.settings() != 1 {
		t.Fatal("sent again after an error on an open connection")
	}
	d.held = true
	d.second()
	d.held = false
	d.second()
	if d.f.settings() != 2 {
		t.Fatalf("%d writes after Base Camp closed", d.f.settings())
	}
}

func TestAFailedLookForBaseCampAllowsNoSecondWrite(t *testing.T) {
	d := newDockLoop(t, savedDock())
	d.f.ignores = true
	d.second()
	look := d.d.Running
	d.d.Running = func([]string) (map[string]bool, error) { return nil, errors.New("no list") }
	d.second()
	d.d.Running = look
	d.second()
	if d.f.settings() != 1 {
		t.Fatalf("%d writes", d.f.settings())
	}
}

func TestNothingForTheDockWhileBaseCampRuns(t *testing.T) {
	d := newDockLoop(t, savedDock())
	d.pc.percent, d.f.state[6] = map[byte]int{0: 5}, 0x61
	d.held = true
	d.second()
	d.second()
	if len(d.f.writes) != 0 || len(d.pc.asked) != 0 {
		t.Fatalf("%x", d.f.writes)
	}
	d.held = false
	d.second()
	if d.f.settings() != 1 || len(d.f.sent(0x11, 0x84)) != 1 || len(d.f.sent(0x11, 0x81)) != 1 {
		t.Fatalf("%x", d.f.writes)
	}
	d.d.Running = func(names []string) (map[string]bool, error) {
		return map[string]bool{procs.BaseCamp[0]: len(names) == len(procs.BaseCamp) && d.port != nil}, nil
	}
	n := len(d.f.writes)
	d.take(Request{Dock: true})
	d.dock = savedDock()
	d.second()
	if len(d.f.writes) != n {
		t.Fatalf("%x", d.f.writes[n:])
	}
}

func TestBaseCampBetweenDockCommands(t *testing.T) {
	for _, n := range []int{2, 3} {
		d := newDockLoop(t, savedDock())
		d.d.Running = func([]string) (map[string]bool, error) {
			return map[string]bool{procs.BaseCamp[0]: len(d.f.writes) >= n}, nil
		}
		d.d.Logf = func(format string, args ...any) { t.Errorf(format, args...) }
		d.second()
		if len(d.f.writes) != n || !d.status.Held || d.status.Connected {
			t.Errorf("held after %d reports: wrote %d, held %v", n, len(d.f.writes), d.status.Held)
		}
	}
}

func TestPartsChangeDuringTheFirstAnswer(t *testing.T) {
	d := newDockLoop(t, savedDock())
	change := make([]byte, reportLen)
	change[0], change[40] = 1, 128
	d.f.queue = [][]byte{change}
	d.lights = map[string]*layout.EverestLighting{"desktop.toml": {Effect: "off", Brightness: 75}}
	d.second()
	if len(d.f.writes) != 1 || d.status.DockRead {
		t.Fatalf("%d writes, read %v", len(d.f.writes), d.status.DockRead)
	}
	d.partsAt = time.Now()
	d.tick(context.Background())
	if d.f.settings() != 1 || !d.inSync() {
		t.Fatalf("%d writes after the parts settled", d.f.settings())
	}
}

func TestPartsChangeBeforeSettings(t *testing.T) {
	d := newDockLoop(t, savedDock())
	change := make([]byte, reportLen)
	change[0], change[40] = 1, 128
	d.f.queue = [][]byte{bytes.Clone(d.f.state), change}
	d.second()
	if d.f.settings() != 0 || !d.dockDue || d.partsAt.IsZero() {
		t.Fatalf("%d writes, due %v, parts %v", d.f.settings(), d.dockDue, d.partsAt)
	}
	d.partsAt = time.Now().Add(time.Second)
	d.askAt = time.Time{}
	d.tick(context.Background())
	if d.f.settings() != 0 || len(d.f.writes) != 2 {
		t.Fatal("sent before the parts settled")
	}
	d.partsAt = time.Now()
	d.tick(context.Background())
	if d.f.settings() != 1 || !d.inSync() {
		t.Fatalf("%d writes after the parts settled", d.f.settings())
	}
}

func TestClockIsSentAgain(t *testing.T) {
	saved := savedDock()
	saved.Clock = "digital"
	d := newDockLoop(t, saved)
	d.second()
	d.second()
	clocks := func() int { return len(d.f.sent(0x11, 0x84)) }
	if clocks() != 1 {
		t.Fatal(clocks())
	}
	d.now = d.now.Add(time.Hour)
	d.second()
	if clocks() != 2 {
		t.Error("not after a change of the time zone")
	}
	d.now = d.now.Add(-3 * time.Second)
	d.second()
	if clocks() != 3 {
		t.Error("not after a change of the clock")
	}
	d.now = d.now.Add(time.Second)
	d.second()
	if clocks() != 3 {
		t.Error("after nothing")
	}
	d.clockAt = time.Now()
	d.second()
	d.second()
	if clocks() != 4 || time.Until(d.clockAt) < 59*time.Minute {
		t.Error("not once an hour")
	}
}

func TestPCValuesOnlyWhileTheyShow(t *testing.T) {
	d := newDockLoop(t, savedDock())
	d.pc.percent = map[byte]int{0: 12, 2: 3}
	d.second()
	if len(d.pc.asked) != 0 {
		t.Fatal(d.pc.asked)
	}
	d.f.state[6] = 0x61
	d.second()
	d.second()
	if got := d.f.sent(0x11, 0x81); len(got) != 2 || !bytes.Equal(got[1], valueCommand(0, 12)) {
		t.Fatalf("%x", got)
	}
	d.askAt = time.Now().Add(time.Minute)
	d.tick(context.Background())
	if got := d.f.sent(0x11, 0x81); len(got) != 2 {
		t.Fatal("sent between two answers")
	}
	d.f.state[6] = 0x62
	d.second()
	if got := d.f.sent(0x11, 0x81); len(got) != 2 {
		t.Fatalf("sent a value that can't be read: %x", got)
	}
	d.f.state[6], d.pc.volume = 0x41, 94
	d.second()
	d.second()
	if got := d.f.sent(0x11, 0x83); len(got) != 1 || !bytes.Equal(got[0], volumeCommand(94)) {
		t.Fatalf("%x", got)
	}
	d.pc.volume = 90
	d.second()
	d.f.state[6] = 0
	d.second()
	d.f.state[6] = 0x41
	d.second()
	if got := d.f.sent(0x11, 0x83); len(got) != 3 {
		t.Fatalf("%x", got)
	}
	if d.f.settings() != 1 {
		t.Error("wrote the settings again")
	}
}

func TestLoadReadsTheDock(t *testing.T) {
	d := newDockLoop(t, nil)
	d.d.Dir = t.TempDir()
	path := folder.Path(d.d.Dir, layout.EverestSettingsFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := layout.EverestSettings{Dock: savedDock()}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	d.second()
	if d.take(Request{Reload: true}); d.dock == nil || *d.dock != *savedDock() {
		t.Fatal(d.dock)
	}
	d.second()
	if d.f.settings() != 0 {
		t.Fatal("a reload wrote the settings")
	}
	d.take(Request{Dock: true})
	d.second()
	if d.f.settings() != 1 {
		t.Fatal("a save didn't")
	}
	if err := os.WriteFile(path, []byte("[dock]\nclock = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if d.take(Request{Reload: true}); d.dock != nil {
		t.Fatal(d.dock)
	}
}
