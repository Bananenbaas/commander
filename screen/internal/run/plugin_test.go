// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/light"
)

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
