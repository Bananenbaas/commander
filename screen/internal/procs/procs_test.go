// SPDX-License-Identifier: GPL-2.0-or-later

package procs

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	cases := []struct {
		name    string
		running []string
		wanted  string
		want    bool
	}{
		{"case", []string{"starcitizen.exe"}, "StarCitizen.exe", true},
		{"exe on wanted only", []string{"game"}, "Game.exe", true},
		{"exe on running only", []string{"Game.exe"}, "game", true},
		{"exe upper case", []string{"GAME.EXE"}, "game.exe", true},
		{"spaces with exe", []string{"Turtle Beach Device Service.exe"}, "Turtle Beach Device Service", true},
		{"spaces without exe", []string{"turtle beach device service"}, "Turtle Beach Device Service.exe", true},
		{"backslash path", []string{`C:\Games\Star Citizen\StarCitizen.exe`}, "StarCitizen.exe", true},
		{"slash path", []string{"/opt/games/StarCitizen.exe"}, "starcitizen", true},
		{"mixed path", []string{`Z:/home/x\game.exe`}, "game.exe", true},
		{"comm truncated to 15", []string{"turtle beach sw"}, "Turtle Beach Swarm II.exe", true},
		{"comm exactly 15 with exe", []string{"StarCitizen.exe"}, "StarCitizen.exe", true},
		{"comm truncated, wrong prefix", []string{"turtle beach sx"}, "Turtle Beach Swarm II.exe", false},
		{"short comm is not a prefix match", []string{"turtle"}, "Turtle Beach Swarm II.exe", false},
		{"prefix of 14 chars no match", []string{"turtle beach s"}, "Turtle Beach Swarm II.exe", false},
		{"absent", []string{"bash", "init"}, "StarCitizen.exe", false},
		{"empty running", nil, "StarCitizen.exe", false},
		{"substring is no match", []string{"mygame.exe"}, "game.exe", false},
		{"Base Camp with a space", []string{"Base Camp.exe"}, BaseCamp[0], true},
		{"Base Camp's service", []string{"BaseCamp.Service.exe"}, "basecamp.service.exe", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := match(c.running, []string{c.wanted})
			v, ok := got[c.wanted]
			if !ok || v != c.want {
				t.Fatalf("match(%q, %q) = %v, want %v", c.running, c.wanted, got, c.want)
			}
		})
	}
}

func TestGHubNames(t *testing.T) {
	if len(GHub) != 2 || GHub[0] != "lghub.exe" || GHub[1] != "lghub_agent.exe" {
		t.Fatalf("GHub = %q", GHub)
	}
	got := match([]string{"lghub.exe", "lghub_updater.exe", "logi_lamparray_service.exe"}, GHub)
	if !got["lghub.exe"] || got["lghub_agent.exe"] {
		t.Fatalf("G HUB open: %v", got)
	}
	got = match([]string{"lghub_updater.exe"}, GHub)
	if got["lghub.exe"] || got["lghub_agent.exe"] {
		t.Fatalf("G HUB closed: %v", got)
	}
}

func TestRGBFusionNames(t *testing.T) {
	if want := []string{"RGBFusion.exe", "SelLed.exe", "SelLedV2.exe"}; !slices.Equal(RGBFusion, want) {
		t.Fatalf("RGBFusion = %q, want %q", RGBFusion, want)
	}
	if RGBFusionApp != "RGBFusion.exe" {
		t.Errorf("RGBFusionApp = %q", RGBFusionApp)
	}
	for _, name := range RGBFusion {
		if !match([]string{strings.ToLower(name)}, RGBFusion)[name] {
			t.Errorf("%s runs and isn't seen", name)
		}
	}
	for name, on := range match([]string{"RunLed.exe", "GvLedServices.exe"}, RGBFusion) {
		if on {
			t.Errorf("%s counts as running", name)
		}
	}
}

func TestMatchKeysAndMultiple(t *testing.T) {
	wanted := []string{"A.exe", "b", "Missing"}
	got := match([]string{"a", "B.EXE"}, wanted)
	if len(got) != 3 || !got["A.exe"] || !got["b"] || got["Missing"] {
		t.Fatalf("got %v", got)
	}
	if _, ok := got["Missing"]; !ok {
		t.Fatal("absent name must still have an entry")
	}
	if len(match(nil, nil)) != 0 {
		t.Fatal("no wanted names must give an empty map")
	}
}

func TestSwarmNames(t *testing.T) {
	if len(Swarm) != 2 || Swarm[0] != "Turtle Beach Swarm II.exe" || Swarm[1] != "Turtle Beach Device Service.exe" {
		t.Fatalf("Swarm = %q", Swarm)
	}
}

func TestListFindsTheTestProcess(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the test binary has no .exe name here")
	}
	got, err := List()
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range got {
		if p.Name == "" {
			t.Fatalf("a process without a name: %+v", p)
		}
		if strings.EqualFold(p.Name, filepath.Base(self)) {
			if !strings.EqualFold(p.Path, self) {
				t.Fatalf("path = %q, want %q", p.Path, self)
			}
			return
		}
	}
	t.Fatalf("%s not in %d processes", filepath.Base(self), len(got))
}
