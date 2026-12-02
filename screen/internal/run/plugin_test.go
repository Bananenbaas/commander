// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/light"
)

// TestPluginButtonTellsThePlugin: a touch and its release of a button that
// shows a plugin value reach the plugin, with where the button is, and its
// steps still run; other buttons tell nobody.
func TestPluginButtonTellsThePlugin(t *testing.T) {
	test(t, func(h *harness) {
		b := tapButton(3, chord(action.A))
		b.Shows = &layout.PluginValue{Plugin: "sc", Value: "shields", Text: "{value}"}
		cfg := &layout.Config{Profiles: []layout.Profile{{Number: 0, Buttons: []layout.Button{b, tapButton(4, chord(action.B))}}}}
		h.scripts = [][]item{script(tap(3), tap(4))}
		h.onPoll[1] = h.cancel
		var got []string
		d := h.deps()
		d.Pressed = func(v layout.PluginValue, button string, down bool) {
			got = append(got, fmt.Sprintf("%s %s %s %v", v.Plugin, v.Value, button, down))
		}
		if err := Run(h.ctx, cfg, d); err != nil {
			t.Fatal(err)
		}
		h.want("poll", "open", "notify", "fresh 0", "down A", "up A", "down B", "up B", "poll", "close")
		want := []string{"sc shields kb7/Desktop/1.3 true", "sc shields kb7/Desktop/1.3 false"}
		if !slices.Equal(got, want) {
			t.Errorf("told %q, want %q", got, want)
		}
	})
}

// TestSignalsLightTheirState: a state named after a plugin signal is lit
// while the plugin says the signal is on.
func TestSignalsLightTheirState(t *testing.T) {
	test(t, func(h *harness) {
		cfg := testConfig()
		s, err := light.Build(light.Config{FPS: 20, Layers: []light.LayerConfig{
			{Effect: "static", Settings: map[string]any{"color": "#C80000"}},
			{Effect: "state", Keys: []string{"N"}, Settings: map[string]any{
				"name": "sc.shields_low", "start": "on", "color": "#00FF00"}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		for i := range cfg.Profiles {
			if cfg.Profiles[i].Number == 0 {
				cfg.Profiles[i].Light = s
			}
		}
		h.lit(cfg)
		h.onPoll[3] = h.cancel
		d := h.deps()
		d.Signals = func() map[string]bool {
			return map[string]bool{"sc.shields_low": time.Since(h.start) >= 4*time.Second}
		}
		if err := Run(h.ctx, cfg, d); err != nil {
			t.Fatal(err)
		}
		if h.gearAt(3900 * time.Millisecond) {
			t.Error("lit before the signal was on")
		}
		if !h.gearAt(5 * time.Second) {
			t.Error("not lit while the signal is on")
		}
	})
}
