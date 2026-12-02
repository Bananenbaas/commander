// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

// plugins is a fake Options.Fill: the button at page 1 position 0 of
// profile 0 shows value.
type plugins struct {
	mu    sync.Mutex
	value string
}

func (p *plugins) set(v string) {
	p.mu.Lock()
	p.value = v
	p.mu.Unlock()
}

func (p *plugins) fill(cfg *layout.Config) *layout.Config {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := *cfg
	out.Profiles = []layout.Profile{{Number: 0, Buttons: []layout.Button{{
		Page: 1, Position: 0, Title: p.value,
		Shows: &layout.PluginValue{Plugin: "sc", Value: "shields", Text: layout.ValueMark},
	}}}}
	return &out
}

func redrawSetup(t *testing.T, status run.Status) (*fake, *plugins, *Supervisor, *[]time.Time) {
	f := newFake()
	f.status = &status
	var at []time.Time
	f.onApply = func() {
		f.mu.Lock()
		at = append(at, time.Now())
		f.mu.Unlock()
	}
	p := &plugins{value: "-"}
	o := f.options()
	o.Fill = p.fill
	s, err := New(t.TempDir(), o)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "the loop", func() bool { return f.nStarts() == 1 })
	return f, p, s, &at
}

// TestRedrawSendsChangedPluginPictures: a changed value is applied quietly
// with the filled configuration and the loop runs it afterwards; an
// unchanged one is not applied, and two redraws are RedrawGap apart.
func TestRedrawSendsChangedPluginPictures(t *testing.T) {
	f, p, s, at := redrawSetup(t, run.Status{Profile: 0})
	s.Redraw() // nothing applied in this process yet: the KB7 may show anything
	eventually(t, "the first redraw", func() bool { return f.nApplies() == 1 && f.nStarts() == 2 })
	sawRedraw := false
	f.set(func() {
		for _, st := range f.states {
			if st.Phase == Applying && st.Redraw {
				sawRedraw = true
			}
			if st.Note != "" || st.Err != "" {
				t.Errorf("a redraw left %q %q", st.Note, st.Err)
			}
		}
		if got := f.starts[1].Profiles[0].Buttons[0].Title; got != "-" {
			t.Errorf("the loop runs %q", got)
		}
	})
	if !sawRedraw {
		t.Error("no Applying state with Redraw")
	}
	s.Redraw() // the same value
	time.Sleep(100 * time.Millisecond)
	if n := f.nApplies(); n != 1 {
		t.Fatalf("%d applies for a value that did not change", n)
	}
	p.set("74")
	s.Redraw()
	s.Redraw()
	eventually(t, "the second redraw", func() bool { return f.nApplies() == 2 && f.nStarts() == 3 })
	f.set(func() {
		if gap := (*at)[1].Sub((*at)[0]); gap < RedrawGap-50*time.Millisecond {
			t.Errorf("redraws %v apart, want %v", gap, RedrawGap)
		}
		if got := f.starts[2].Profiles[0].Buttons[0].Title; got != "74" {
			t.Errorf("the loop runs %q", got)
		}
		for _, full := range f.fulls {
			if full {
				t.Error("a redraw sent every picture")
			}
		}
	})
}

// TestRedrawWaitsForTheKB7: asked while the KB7 is not in use, the redraw
// comes once the loop reports it in use.
func TestRedrawWaitsForTheKB7(t *testing.T) {
	f, _, s, _ := redrawSetup(t, run.Status{Profile: -1, Waiting: "keyboard"})
	eventually(t, "the status", func() bool { return f.last().Run.Waiting == "keyboard" })
	s.Redraw()
	time.Sleep(100 * time.Millisecond)
	if n := f.nApplies(); n != 0 {
		t.Fatalf("%d applies while the KB7 is not connected", n)
	}
	f.set(func() { f.status = &run.Status{Profile: 1} })
	s.Reload()
	eventually(t, "the redraw", func() bool { return f.nApplies() == 1 })
}

// TestRedrawWithoutPluginsDoesNothing: without Fill nothing is applied.
func TestRedrawWithoutPluginsDoesNothing(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 0}
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "the loop", func() bool { return f.nStarts() == 1 })
	s.Redraw()
	time.Sleep(100 * time.Millisecond)
	if n := f.nApplies(); n != 0 {
		t.Fatalf("%d applies", n)
	}
}
