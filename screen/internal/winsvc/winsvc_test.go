// SPDX-License-Identifier: GPL-2.0-or-later

package winsvc

import (
	"errors"
	"reflect"
	"testing"
)

// fakeBackend records what it is asked. No test of this package reaches a
// real service.
type fakeBackend struct {
	calls []string
	state State
}

func (f *fakeBackend) State(name string) (State, error) {
	f.calls = append(f.calls, "state "+name)
	return f.state, nil
}

func (f *fakeBackend) Off(name string) error {
	f.calls = append(f.calls, "off "+name)
	return nil
}

func (f *fakeBackend) On(name string) error {
	f.calls = append(f.calls, "on "+name)
	return nil
}

// TestTheTable keeps the table at its one entry: adding a service is a
// decision, and this test is where it shows.
func TestTheTable(t *testing.T) {
	want := []Service{{Name: "logi_lamparray_service", Display: "Logitech LampArray Service", Device: "g703"}}
	if got := Known(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the table is %+v, want %+v", got, want)
	}
	// What Known gives is a copy.
	Known()[0].Name = "other"
	if _, ok := Lookup("logi_lamparray_service"); !ok {
		t.Fatal("the table was changed through Known")
	}
	if s, ok := ForDevice("g703"); !ok || s.Name != "logi_lamparray_service" {
		t.Fatalf("ForDevice(g703) = %+v, %v", s, ok)
	}
	if _, ok := ForDevice("kb7"); ok {
		t.Fatal("the KB7 has a service")
	}
}

// TestUnknownNamesNeverReachTheBackend keeps the table the allow-list: a
// name outside it is refused before anything is asked of Windows.
func TestUnknownNamesNeverReachTheBackend(t *testing.T) {
	for _, name := range []string{
		"", "Spooler", "wuauserv", "WinDefend",
		"LOGI_LAMPARRAY_SERVICE", "logi_lamparray_service ", " logi_lamparray_service",
		"logi_lamparray_service\x00", "Logitech LampArray Service", "lghub_updater",
	} {
		f := &fakeBackend{}
		c := Control{Backend: f}
		if _, err := c.State(name); !errors.Is(err, ErrUnknown) {
			t.Errorf("State(%q): %v, want ErrUnknown", name, err)
		}
		if err := c.Off(name); !errors.Is(err, ErrUnknown) {
			t.Errorf("Off(%q): %v, want ErrUnknown", name, err)
		}
		if err := c.On(name); !errors.Is(err, ErrUnknown) {
			t.Errorf("On(%q): %v, want ErrUnknown", name, err)
		}
		if len(f.calls) != 0 {
			t.Errorf("%q reached the backend: %v", name, f.calls)
		}
	}
}

func TestKnownNamesReachTheBackend(t *testing.T) {
	f := &fakeBackend{state: State{Installed: true, Running: true, Start: StartAuto}}
	c := Control{Backend: f}
	const name = "logi_lamparray_service"
	st, err := c.State(name)
	if err != nil || st != f.state {
		t.Fatalf("State: %+v, %v", st, err)
	}
	if err := c.Off(name); err != nil {
		t.Fatal(err)
	}
	if err := c.On(name); err != nil {
		t.Fatal(err)
	}
	want := []string{"state " + name, "off " + name, "on " + name}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("the backend got %v, want %v", f.calls, want)
	}
}

func TestSwitchedOff(t *testing.T) {
	for _, c := range []struct {
		st   State
		want bool
	}{
		{State{}, false},
		{State{Installed: true, Start: StartManual}, true},
		{State{Installed: true, Running: true, Start: StartManual}, false},
		{State{Installed: true, Start: StartAuto}, false},
		{State{Installed: true, Start: StartDisabled}, false},
		{State{Installed: true, Start: StartOther}, false},
	} {
		if got := c.st.SwitchedOff(); got != c.want {
			t.Errorf("%+v: SwitchedOff %v, want %v", c.st, got, c.want)
		}
	}
}
