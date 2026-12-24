// SPDX-License-Identifier: GPL-2.0-or-later

package procs

import "strings"

var Swarm = []string{"Turtle Beach Swarm II.exe", "Turtle Beach Device Service.exe"}

var GHub = []string{"lghub.exe", "lghub_agent.exe"}

var BaseCamp = []string{"Base Camp.exe", "BaseCamp.UI.exe", "BaseCamp.Service.exe", "MountainDisplayPadWorker.exe", "Makalu Monitor.exe"}

// Source: github.com/elgatosf/cli, src/stream-deck.ts (MIT)
var StreamDeck = []string{"StreamDeck.exe"}

const RGBFusionApp = "RGBFusion.exe"

var RGBFusion = []string{RGBFusionApp, "SelLed.exe", "SelLedV2.exe"}

const commLen = 15

type Proc struct {
	Name string
	Path string
}

func List() ([]Proc, error) {
	return listProcs()
}

func Running(names []string) (map[string]bool, error) {
	running, err := list()
	if err != nil {
		return nil, err
	}
	return match(running, names), nil
}

func match(running, wanted []string) map[string]bool {
	norm := make(map[string]bool, len(running))
	raw := make(map[string]bool, len(running))
	for _, r := range running {
		r = strings.ToLower(base(r))
		raw[r] = true
		norm[strings.TrimSuffix(r, ".exe")] = true
	}
	out := make(map[string]bool, len(wanted))
	for _, w := range wanted {
		lw := strings.ToLower(base(w))
		found := norm[strings.TrimSuffix(lw, ".exe")]
		if !found && len(lw) > commLen {
			found = raw[lw[:commLen]]
		}
		out[w] = found
	}
	return out
}

func base(s string) string {
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		return s[i+1:]
	}
	return s
}
