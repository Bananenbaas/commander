// SPDX-License-Identifier: GPL-2.0-or-later

package light

import (
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

func TestIsSignal(t *testing.T) {
	for name, want := range map[string]bool{
		"sc.shields_low": true, "star-citizen.gear": true,
		"gear": false, "sc.": false, ".gear": false, "a.b.c": false, "sc.shields low": false,
	} {
		if got := IsSignal(name); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
}

// TestEngineSignals: a state named after a plugin signal is lit while the
// signal is on, whatever its start value and its toggle, and off without
// one; other states keep their own value.
func TestEngineSignals(t *testing.T) {
	st := build(t, Config{Layers: []LayerConfig{
		staticLayer("#000000"),
		stateLayer("sc.shields_low", "M", "on", "N", "#00FF00"),
		stateLayer("gear", "", "on", "B", "#00FF00"),
	}})
	e := NewEngine(map[byte]*Stack{1: st}, engineStart)
	e.SetActive(1)
	if lit(t, e, action.N, at(time.Second)) {
		t.Error("the signal is on before the plugin said so")
	}
	if !lit(t, e, action.B, at(time.Second)) {
		t.Error("an own state lost its start value")
	}
	e.SetSignals(map[string]bool{"sc.shields_low": true})
	if !lit(t, e, action.N, at(time.Second)) {
		t.Error("the signal is on and the state is not lit")
	}
	e.Key(action.M, true, at(2*time.Second)) // its toggle does not override the plugin
	if !lit(t, e, action.N, at(2*time.Second)) {
		t.Error("the toggle switched off a signal that is on")
	}
	e.SetSignals(nil)
	if lit(t, e, action.N, at(3*time.Second)) {
		t.Error("the signal is off and the state is lit")
	}
}
