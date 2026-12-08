// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// TestDetailedGameProfileReason: at Detailed the KB7's loop says which game
// profile is active and why: Desktop as no game runs, then the game profile
// whose KB7 profile was chosen on the keyboard. At Normal it says nothing
// of it.
func TestDetailedGameProfileReason(t *testing.T) {
	for _, level := range []string{appdata.LogNormal, appdata.LogDetailed} {
		var mu sync.Mutex
		var lines []string
		appdata.SetDetailLog(func(f string, a ...any) {
			mu.Lock()
			defer mu.Unlock()
			lines = append(lines, fmt.Sprintf(f, a...))
		})
		appdata.SetLogDetail(level)
		test(t, func(h *harness) {
			h.sw = gameswitch.New(gameswitch.LeadKB7)
			h.scripts = [][]item{script(event(proto.ProfileChanged{Profile: 2}), tap(3))}
			h.onPoll[2] = h.cancel
			h.run(testConfig())
		})
		appdata.SetDetailLog(nil)
		appdata.SetLogDetail(appdata.LogNormal)
		mu.Lock()
		got := strings.Join(lines, "\n")
		mu.Unlock()
		if level == appdata.LogNormal {
			if got != "" {
				t.Fatalf("at Normal: %q", got)
			}
			continue
		}
		want := "KB7: the active game profile is Desktop: no game profile's program runs\n" +
			"KB7: the active game profile is " + game + ": switched by hand, on the KB7 itself"
		if got != want {
			t.Fatalf("detailed lines:\n%s\nwant:\n%s", got, want)
		}
	}
}
