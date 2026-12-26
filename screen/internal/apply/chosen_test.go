// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"context"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/ledger"
)

func TestApplyReportsAChoiceOnTheKeyboard(t *testing.T) {
	cfg := cfgOf(prof(1, "sc.toml", "", btn(3, "One")))
	for _, c := range []struct {
		name string
		at   string
		sent bool
		want int
		on   int
	}{
		{"nothing chosen", "", false, NoProfile, 1},
		{"while the pictures are sent", "upload 1", false, 3, 1},
		{"with nothing to send", "read25 1", true, 3, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, l := newFake(t), &ledger.Ledger{}
			if c.sent {
				mustApply(t, f, cfg, l, false)
			}
			f.active, f.seen = 1, -1
			f.hook = func(call string) {
				if call == c.at {
					f.userSwitch(3)
				}
			}
			rep, err := ApplyOn(context.Background(), f, cfg, l, false, nothingRuns, nil, 1)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Chosen != c.want || rep.On != c.on {
				t.Errorf("Chosen = %d, On = %d, want %d and %d", rep.Chosen, rep.On, c.want, c.on)
			}
		})
	}
}
