// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// pluginButton shows the plugin value "shields" of "sc" at pos, without a
// step.
func pluginButton(pos int) layout.Button {
	return layout.Button{Page: 1, Position: pos, Color: red, Shows: &layout.PluginValue{Plugin: "sc", Value: "shields", Text: "{value}"}}
}

// TestValueRedrawsItsKey: a changed plugin value sends again only the key
// that shows it, at most once per KeyGap; a value that did not change
// sends nothing.
func TestValueRedrawsItsKey(t *testing.T) {
	var mu sync.Mutex
	value := "74"
	set := func(v string) {
		mu.Lock()
		value = v
		mu.Unlock()
	}
	h := start(t, setupWith(map[string][]layout.Button{"desktop.toml": {tapButton(0, "a.exe"), pluginButton(4)}}), func(h *harness) {
		h.values = make(chan struct{}, 1)
		h.look = func(b layout.Button) layout.Button {
			if b.Shows != nil {
				mu.Lock()
				b.Title = value
				mu.Unlock()
			}
			return b
		}
	})
	signal := func() {
		select {
		case h.values <- struct{}{}:
		default:
		}
	}
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	before := len(h.pad.writes())
	signal() // nothing changed
	time.Sleep(100 * time.Millisecond)
	if n := keysSent(h.pad.writes()[before:]); n != 0 {
		t.Fatalf("%d keys sent for a value that did not change", n)
	}
	set("50")
	signal()
	h.until("the changed key", func() bool { return keysSent(h.pad.writes()[before:]) == 1 })
	first := time.Now()
	set("40")
	signal()
	time.Sleep(20 * time.Millisecond)
	set("30")
	signal()
	h.until("the key again", func() bool { return keysSent(h.pad.writes()[before:]) == 2 })
	if gap := time.Since(first); gap < KeyGap-50*time.Millisecond {
		t.Errorf("sent again after %v, want at least %v", gap, KeyGap)
	}
	time.Sleep(2 * KeyGap)
	if got := commands(h.pad.writes()[before:]); !reflect.DeepEqual(got, [][]byte{keyCommand(4), keyCommand(4)}) {
		t.Fatalf("after the values % x", got)
	}
}

// TestPluginButtonTellsThePlugin: pressing and releasing a key whose
// button shows a plugin value tells the plugin where it is; a button
// without steps runs none.
func TestPluginButtonTellsThePlugin(t *testing.T) {
	var mu sync.Mutex
	var told []string
	h := start(t, setupWith(map[string][]layout.Button{"desktop.toml": {pluginButton(4), tapButton(5, "b.exe")}}), func(h *harness) {
		h.pressed = func(v layout.PluginValue, button string, down bool) {
			mu.Lock()
			defer mu.Unlock()
			told = append(told, fmt.Sprintf("%s %s %s %v", v.Plugin, v.Value, button, down))
		}
	})
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	h.pad.press(4)
	h.pad.press()
	h.pad.press(5)
	h.pad.press()
	h.until("the other key's steps", func() bool { return len(h.runner.list()) == 1 })
	mu.Lock()
	defer mu.Unlock()
	want := []string{"sc shields displaypad/Desktop/4 true", "sc shields displaypad/Desktop/4 false"}
	if !reflect.DeepEqual(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
	if got := h.runner.list(); !reflect.DeepEqual(got, []string{"tap b.exe at DisplayPad position 5"}) {
		t.Errorf("steps %q", got)
	}
}

// TestPluginButtonOfRenamedDesktop: a renamed Desktop's buttons are told
// by its name, as the sidebar shows it.
func TestPluginButtonOfRenamedDesktop(t *testing.T) {
	var mu sync.Mutex
	var told []string
	setup := setupWith(map[string][]layout.Button{"desktop.toml": {pluginButton(4)}})
	setup.Desktop = &layout.Game{Name: "Home", File: "profiles/desktop.toml"}
	h := start(t, setup, func(h *harness) {
		h.pressed = func(v layout.PluginValue, button string, down bool) {
			mu.Lock()
			defer mu.Unlock()
			told = append(told, button)
		}
	})
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	h.pad.press(4)
	h.pad.press()
	h.until("the release", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(told) == 2
	})
	mu.Lock()
	defer mu.Unlock()
	if want := []string{"displaypad/Home/4", "displaypad/Home/4"}; !reflect.DeepEqual(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
}
