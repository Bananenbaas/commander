// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/battery"
)

func listed(r *Registry) string {
	var ids []string
	for _, in := range r.Modules() {
		ids = append(ids, string(in.ID))
	}
	return strings.Join(ids, " ")
}

func TestReorder(t *testing.T) {
	var saved []Settings
	keep := func(s Settings) error { saved = append(saved, s); return nil }
	mods := []Module{mod("a", 10), mod("b", 20), mod("c", 30)}
	r, err := NewRegistry(mods, Settings{Off: []string{"b"}, Names: map[string]string{"a": "Ann"}}, keep)
	if err != nil {
		t.Fatal(err)
	}
	told := 0
	r.OnOrder(func() { told++ })
	if err := r.Reorder([]string{"c", "a"}); err != nil {
		t.Fatal(err)
	}
	if got := listed(r); got != "c b a" || told != 1 {
		t.Errorf("listed %q, told %d times", got, told)
	}
	if s := saved[0]; strings.Join(s.Order, " ") != "c b a" || len(s.Off) != 1 || s.Names["a"] != "Ann" {
		t.Errorf("saved %+v", s)
	}
	if err := r.SetOn("b", true, 0); err != nil {
		t.Fatal(err)
	}
	if err := r.Rename("a", "Bob"); err != nil {
		t.Fatal(err)
	}
	if s := saved[len(saved)-1]; len(saved) != 3 || strings.Join(s.Order, " ") != "c b a" || strings.Join(saved[1].Order, " ") != "c b a" {
		t.Errorf("after a switch and a new name %+v", saved)
	}
	r, err = NewRegistry(append(mods, mod("d", 5)), saved[2], keep)
	if err != nil {
		t.Fatal(err)
	}
	if got := listed(r); got != "c b a d" {
		t.Errorf("read back with a new device: %q", got)
	}
}

func TestReorderKeepsWhatIsNotThere(t *testing.T) {
	var saved Settings
	r, err := NewRegistry([]Module{mod("a", 10), mod("b", 20)}, Settings{Order: []string{"b", "board", "b", "a"}}, func(s Settings) error { saved = s; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if got := listed(r); got != "b a" {
		t.Fatalf("listed %q", got)
	}
	if err := r.Reorder([]string{"a", "evil", "b"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(saved.Order, " "); got != "a board b" {
		t.Errorf("saved %q", got)
	}
}

func TestReorderOfTheDevicesThatShow(t *testing.T) {
	var saved Settings
	mods := []Module{mod("a", 10), mod("b", 20), mod("c", 30), mod("d", 40)}
	r, err := NewRegistry(mods, Settings{}, func(s Settings) error { saved = s; return nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ shown, want string }{{"c a d", "c b a d"}, {"d c a", "d b c a"}, {"b a", "d b c a"}, {"a b", "d a c b"}} {
		if err := r.Reorder(strings.Fields(c.shown)); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(saved.Order, " "); got != c.want || listed(r) != c.want {
			t.Errorf("after %q: saved %q, listed %q; want %q", c.shown, got, listed(r), c.want)
		}
	}
}

func TestReorderThatIsNotSaved(t *testing.T) {
	full := errors.New("the disk is full")
	r, err := NewRegistry([]Module{mod("a", 10), mod("b", 20)}, Settings{}, func(Settings) error { return full })
	if err != nil {
		t.Fatal(err)
	}
	r.OnOrder(func() { t.Error("told of an order that was not saved") })
	if err := r.Reorder([]string{"b", "a"}); !errors.Is(err, full) {
		t.Errorf("error %v", err)
	}
	if got := listed(r); got != "a b" {
		t.Errorf("listed %q", got)
	}
}

type poweredModule struct{ Module }

type poweredInstance struct {
	Instance
	id string
}

func (p poweredInstance) BatteryDevice() battery.Device { return battery.Device{ID: p.id} }

func (m poweredModule) Start(ctx context.Context, h Host) (Instance, error) {
	i, err := m.Module.Start(ctx, h)
	return poweredInstance{i, string(m.Info().ID)}, err
}

func TestOrderOfTheBatteriesAndOfTheStart(t *testing.T) {
	r, err := NewRegistry([]Module{poweredModule{mod("a", 10)}, poweredModule{mod("b", 20)}}, Settings{Order: []string{"b", "a"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var started []string
	r.Start(context.Background(), func(in Info) Host { started = append(started, string(in.ID)); return host(in) })
	defer r.Stop(StopWait)
	if got := strings.Join(started, " "); got != "a b" {
		t.Errorf("started %q: the order the user chose is for lists only", got)
	}
	var ids []string
	for _, d := range r.Batteries() {
		ids = append(ids, d.ID)
	}
	if got := strings.Join(ids, " "); got != "b a" {
		t.Errorf("batteries %q", got)
	}
}
