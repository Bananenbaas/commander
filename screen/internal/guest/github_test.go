// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"os"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	realEnv   = "COMMANDER_DEVICES_EXE"
	githubEnv = "GITHUB_ACTIONS"
)

func TestTheRealProgramSaysHelloPingsAndStops(t *testing.T) {
	path := os.Getenv(realEnv)
	if path == "" || os.Getenv(githubEnv) != "true" {
		t.Skipf("only on GitHub, with the program in %s, because it lists the devices of the computer", realEnv)
	}
	p := New(Options{Path: path, SHA256: sumOf(t, path), Version: "v0.4.0", Families: []string{"razer"}, Logf: t.Logf})
	p.Start()
	p.became(t, Now{Phase: module.Running})
	for range 3 {
		if got, err := p.ask("ping", Use{}, Nothing{}, 0); err != nil || got != (Alive{}) {
			t.Errorf("%+v, %v", got, err)
		}
	}
	if !p.Stop(WhyQuit, plenty) || !p.Close() {
		t.Fatal("it still runs")
	}
}
