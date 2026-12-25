// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"reflect"
	"sync"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestTheValuesInViewAreTold(t *testing.T) {
	var mu sync.Mutex
	var told [][]layout.PluginValue
	last := func() []layout.PluginValue {
		mu.Lock()
		defer mu.Unlock()
		if len(told) == 0 {
			return nil
		}
		return told[len(told)-1]
	}
	other := pluginButton(2)
	other.Shows = &layout.PluginValue{Plugin: "sc", Value: "fuel", Text: "{value}"}
	setup := setupWith(map[string][]layout.Button{
		"desktop.toml": {tapButton(0, "a.exe"), pluginButton(4)},
		"sc.toml":      {pluginButton(1), other},
	})
	setup.Games = []layout.Game{{Name: "SC", File: "profiles/sc.toml", Program: "sc.exe"}}
	h := start(t, setup, func(h *harness) {
		h.inView = func(v []layout.PluginValue) {
			mu.Lock()
			defer mu.Unlock()
			told = append(told, v)
		}
	})
	shields, fuel := *pluginButton(0).Shows, *other.Shows
	is := func(want ...layout.PluginValue) func() bool {
		return func() bool {
			got := last()
			return len(got) == len(want) && (len(want) == 0 || reflect.DeepEqual(got, want))
		}
	}
	h.until("the value on the desktop", is(shields))
	h.rounds(5)
	mu.Lock()
	if len(told) != 1 {
		t.Errorf("told %d times while nothing changed", len(told))
	}
	mu.Unlock()
	h.setRunning("sc.exe", true)
	h.until("the values of the game", is(shields, fuel))
	h.locks <- true
	h.until("nothing while Windows is locked", is())
	h.locks <- false
	h.until("the values after the lock", is(shields, fuel))
	h.stop()
	if got := last(); len(got) != 0 {
		t.Errorf("after the end %v is still in view", got)
	}
}
