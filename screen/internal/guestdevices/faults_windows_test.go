// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	childEnv  = "COMMANDER_CHILD_OF_GUESTDEVICES"
	realPause = 250 * time.Millisecond
	realSlow  = 10 * time.Millisecond
)

func TestMain(m *testing.M) {
	if os.Getenv(childEnv) == "1" && len(os.Args) == 2 {
		beChild(os.Args[1])
		os.Exit(3)
	}
	os.Setenv(childEnv, "1")
	os.Exit(m.Run())
}

func beChild(mode string) {
	if mode == "ends" {
		return
	}
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var call struct {
			ID   int
			Call string
		}
		if err := json.Unmarshal(in.Bytes(), &call); err != nil {
			return
		}
		switch {
		case mode == "deaf":
			continue
		case call.Call == "hello":
			fmt.Printf("{\"id\":%d,\"result\":{\"protocol\":1,\"version\":\"child\",\"families\":[]}}\n", call.ID)
			if mode == "stuck" {
				select {}
			}
		case call.Call == "ping":
			fmt.Printf("{\"id\":%d,\"result\":{\"units\":0,\"critical_ms\":0}}\n", call.ID)
		default:
			fmt.Printf("{\"id\":%d,\"result\":{}}\n", call.ID)
		}
		if call.Call == "stop" {
			os.Exit(0)
		}
	}
	if mode == "deaf" {
		select {}
	}
}

var tookLong = regexp.MustCompile(` took ([0-9.]+m?s)$`)

func (f *five) order(t *testing.T) (out []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	byModule := map[string][]string{}
	for _, line := range f.calls {
		_, what, _ := strings.Cut(strings.TrimSpace(line), "  ")
		if m := tookLong.FindStringSubmatch(what); m != nil {
			if took, err := time.ParseDuration(m[1]); err != nil || took > module.StopWait/2 {
				t.Errorf("%s, %v", what, err)
			}
			continue
		}
		who, _, _ := strings.Cut(what, " ")
		byModule[who] = append(byModule[who], what)
	}
	for _, id := range []string{"kb7", "g703", "displaypad", "everest", "motherboard", "the"} {
		out = append(out, byModule[id]...)
	}
	return out
}

func toldForReal(t *testing.T, program func() (string, string, bool), mode string) (order []string, ended bool, lines string) {
	t.Helper()
	f := &five{began: time.Now()}
	r := &rig{T: t, dir: t.TempDir(), sw: gameswitch.New(gameswitch.LeadNone), running: map[string]bool{}}
	reg, err := module.NewRegistry(f.modules(realSlow), module.Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.reg = reg
	s := &story{T: t, f: f, reg: reg, d: noProgram{}, host: r.host, pause: realPause, inUse: func() {}}
	if program != nil {
		o := r.options()
		o.Program, o.Version, o.Args = program, "v0.4.0", []string{mode}
		o.Plugged = func([]uint16) ([]device.Plugged, error) {
			return []device.Plugged{{Vendor: 0x1532, Product: keyboard}}, nil
		}
		s.d = New(o)
	}
	ended = s.runs()
	r.mu.Lock()
	defer r.mu.Unlock()
	return f.order(t), ended, strings.Join(r.lines, "\n")
}

func TestTheOtherDevicesNoticeNothingOfARealProcess(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(text)
	good := hex.EncodeToString(sum[:])
	alone, _, _ := toldForReal(t, nil, "")
	gone := filepath.Join(t.TempDir(), "gone.exe")
	for name, c := range map[string]struct {
		path, sum, mode, says string
	}{
		"missing":             {gone, good, "", "the file is missing"},
		"another file":        {self, strings.Repeat("0", 64), "", "the file is another one"},
		"never answers hello": {self, good, "deaf", ""},
		"ends at once":        {self, good, "ends", "it ended"},
		"stops answering":     {self, good, "stuck", `version "child" runs`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			order, ended, lines := toldForReal(t, func() (string, string, bool) { return c.path, c.sum, true }, c.mode)
			if !slices.Equal(order, alone) {
				t.Errorf("the others notice it\n%s\nand alone\n%s", strings.Join(order, "\n"), strings.Join(alone, "\n"))
			}
			if !ended || !strings.Contains(lines, c.says) {
				t.Errorf("the stop says %v, and the log\n%s", ended, lines)
			}
		})
	}
}
