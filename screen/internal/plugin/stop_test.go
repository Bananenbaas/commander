// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

var gearOfFake = action.Plugin{Plugin: "fake", Action: "gear"}

func stopping(t *testing.T, m *Manager, lg *logs) (stopped <-chan error) {
	t.Helper()
	waitFor(t, "the hello", lg, func() bool { _, notNow := m.Danger(gearOfFake); return notNow == nil })
	off := make(chan error, 1)
	go func() { off <- setOn(m, false, false) }()
	waitFor(t, "the switch", lg, func() bool { return info(m, "fake").Status == StatusOff })
	return off
}

func TestARefreshLeavesAPluginThatIsStoppingAlone(t *testing.T) {
	dir := fakeDir(t, "deaf", true)
	m, lg := start(t, dir, Options{Grace: time.Second})
	stopped := stopping(t, m, lg)
	path := filepath.Join(pluginDir(dir), ManifestFile)
	if err := os.WriteFile(path, []byte(strings.Replace(read(t, path), "Fake game", "Later", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	m.Refresh()
	name := info(m, "fake").Name
	select {
	case err := <-stopped:
		t.Fatalf("it stopped before the refresh, %v", err)
	default:
	}
	if name != "Fake game" {
		t.Errorf("the name became %q while its program was still stopping", name)
	}
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if m.Refresh(); info(m, "fake").Name != "Later" {
		t.Errorf("after the stop the name is %q", info(m, "fake").Name)
	}
}

func TestSwitchingOnWhileItStopsStartsItAfterTheStop(t *testing.T) {
	m, lg := start(t, fakeDir(t, "deaf", true), Options{Grace: time.Second})
	stopped := stopping(t, m, lg)
	if err := setOn(m, true, false); err != nil {
		t.Fatal(err)
	}
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the second run", lg, func() bool { _, notNow := m.Danger(gearOfFake); return notNow == nil })
	if in := info(m, "fake"); !in.On || in.Status != StatusRunning || lg.count("plugin fake: started") != 2 {
		t.Errorf("info %+v; log:\n%s", in, lg)
	}
}

func TestAnActionThatCannotReachThePluginIsAnError(t *testing.T) {
	m, lg := start(t, fakeDir(t, "closedin", true), Options{Grace: 300 * time.Millisecond})
	waitFor(t, "the value", lg, func() bool { return m.Fill(button("{value}")).Title == "74" })
	m.Press("fake", "shields", "displaypad/Desktop/0", true)
	waitFor(t, "the refusal", lg, func() bool { return errors.Is(m.Action(gearOfFake, false, nil), errNotReading) })
	if got := m.Fill(button("{value}")).Title; got != "74" {
		t.Errorf("a plugin that only sends lost its value: %q", got)
	}
	waitFor(t, "the line about it", lg, func() bool { return lg.count("no longer reads what Commander sends") == 1 })
}

func TestStoppingHasOneDeadline(t *testing.T) {
	const grace = time.Second
	for name, args := range map[string]string{
		"standard output closed at once":                  "leaveserr 0s",
		"standard output closed just before the deadline": "leaveserr 800ms",
	} {
		t.Run(name, func(t *testing.T) {
			m, lg := start(t, fakeDir(t, args, true), Options{Grace: grace})
			waitFor(t, "the hello", lg, func() bool { _, notNow := m.Danger(gearOfFake); return notNow == nil })
			began := time.Now()
			if err := setOn(m, false, false); err != nil {
				t.Fatal(err)
			}
			if took := time.Since(began); took < grace || took >= 2*grace {
				t.Errorf("stopping took %v, want %v and hardly more", took, grace)
			}
			if n := lg.count("did not end within"); n != 1 {
				t.Errorf("%d lines about the kill, want 1:\n%s", n, lg)
			}
		})
	}
}

func TestAPluginThatQuitIsNotKilledForWhatItsOwnProgramHoldsOpen(t *testing.T) {
	dir := fakeDir(t, "leaveschild", true)
	m, lg := start(t, dir, Options{Grace: 300 * time.Millisecond, RestartWait: 10 * time.Millisecond, Restarts: 1})
	t.Cleanup(func() { stopChildren(t, pluginDir(dir), lg) })
	waitFor(t, "the last stop", lg, func() bool { return lg.count("stopped after 1 restarts") == 1 })
	waitFor(t, "the status", lg, func() bool { return info(m, "fake").Status != StatusStopped })
	if got := info(m, "fake").Status; got != StatusQuit || lg.count("did not end within") != 0 {
		t.Errorf("status %q; log:\n%s", got, lg)
	}
}

func stopChildren(t *testing.T, dir string, lg *logs) {
	t.Helper()
	wait := watchChildren(t, filepath.Join(dir, DataFolder), lg)
	if err := os.Remove(filepath.Join(dir, ManifestFile)); err != nil {
		t.Error(err)
	}
	wait()
}
