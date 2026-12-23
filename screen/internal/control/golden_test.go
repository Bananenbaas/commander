// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// updateGolden writes testdata/golden.json anew from what the calls answer
// now: go test ./internal/control -run TestGolden -update-golden.
var updateGolden = flag.Bool("update-golden", false, "write testdata/golden.json anew")

// goldenFile pins what the window gets today for a configuration with the
// KB7, the G703 and the DisplayPad: the state and the answers of the device
// calls. The moves of docs/design/device-modules.md must keep it, except for
// the fields that design adds (goldenAdded).
const goldenFile = "testdata/golden.json"

// goldenAdded are the fields the moves add: per device of the sidebar its
// status and tone, the list of modules, in the settings the devices that
// "Follow the profile of" offers, and the active game profile with the
// device that reports it. They are left out of the comparison; tests of
// their own pin them.
var goldenAdded = map[string]bool{"status": true, "tone": true, "modules": true, "followDevices": true, "activeGame": true}

// goldenStep is one entry of the golden file: a call and its answer, or its
// error.
type goldenStep struct {
	Name   string `json:"name"`
	Args   string `json:"args,omitempty"`
	Answer any    `json:"answer,omitempty"`
	Error  string `json:"error,omitempty"`
}

type goldenRun struct {
	t     *testing.T
	s     *Service
	dir   string
	steps []goldenStep
}

// call records the answer of one call.
func (g *goldenRun) call(name, args string) {
	g.t.Helper()
	var raw json.RawMessage
	if args != "" {
		raw = json.RawMessage(args)
	}
	v, err := g.s.Handle(context.Background(), name, raw)
	step := goldenStep{Name: name, Args: args}
	if err != nil {
		step.Error = g.clean(err.Error())
	} else {
		step.Answer = g.value(v)
	}
	g.steps = append(g.steps, step)
}

// state records the state the window gets for st. It is made directly and
// not by the state call, whose check of the mouse runs on its own.
func (g *goldenRun) state(name string, st supervisor.State) {
	g.steps = append(g.steps, goldenStep{Name: name, Answer: g.value(g.s.state(st))})
}

// value is v as plain JSON values, with the folder written as $DIR, each
// PNG as its SHA-256 and the added fields left out.
func (g *goldenRun) value(v any) any {
	g.t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		g.t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		g.t.Fatal(err)
	}
	return g.walk(out)
}

func (g *goldenRun) walk(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if goldenAdded[k] {
				delete(x, k)
				continue
			}
			x[k] = g.walk(e)
		}
	case []any:
		for i, e := range x {
			x[i] = g.walk(e)
		}
	case string:
		if rest, ok := strings.CutPrefix(x, "data:image/png;base64,"); ok {
			sum := sha256.Sum256([]byte(rest))
			return "png sha256 " + hex.EncodeToString(sum[:])
		}
		return g.clean(x)
	}
	return v
}

// clean writes the test's folder as $DIR, in either kind of slash, and a
// path in it with forward slashes, so the file is the same on every system.
func (g *goldenRun) clean(s string) string {
	s = strings.ReplaceAll(s, g.dir, "$DIR")
	s = strings.ReplaceAll(s, filepath.ToSlash(g.dir), "$DIR")
	if strings.HasPrefix(s, "$DIR") {
		s = strings.ReplaceAll(s, `\`, "/")
	}
	return s
}

// TestGolden: the state and the answers of the device calls for the KB7,
// the G703 and the DisplayPad, and for a Commander without a DisplayPad,
// are those of testdata/golden.json.
func TestGolden(t *testing.T) {
	checkGolden(t, goldenSteps(t, false))
}

// TestGoldenWithModules: with the G703 and the DisplayPad as device
// modules, both switched on, the window gets the same.
func TestGoldenWithModules(t *testing.T) {
	if *updateGolden {
		t.Skip("the file is written by TestGolden")
	}
	checkGolden(t, goldenSteps(t, true))
}

// goldenSteps makes the calls of the golden file. With modules, the G703
// and the DisplayPad are device modules in a registry that runs; without,
// Commander has them built in, as before the moves.
func goldenSteps(t *testing.T, modules bool) []goldenStep {
	fm := mousetest.Measured(t, mouseTestdata)
	d := (&fake{}).deps(writeFolder(t))
	if modules {
		d.Modules = runningModules(t, d.Dir, fm)
	} else {
		o := mousetest.Owner(t, fm)
		o.Dir = d.Dir
		d.Mouse = o
	}
	d.PadReload = func() {}
	g := &goldenRun{t: t, s: newService(t, d), dir: d.Dir}

	g.state("state before anything", running)
	g.call("mouse", "")
	g.s.SetPad(displaypad.Status{Connected: true})
	g.state("state, all connected", running)
	g.call("settings", "")
	g.call("deviceProfile", `{"device":"kb7","profile":0}`)
	g.call("deviceProfile", `{"device":"displaypad","profile":"desktop"}`)
	g.call("deviceProfile", `{"device":"displaypad","profile":"profiles/sc.toml"}`)
	g.call("gameProfile", `{"id":"desktop"}`)
	g.call("gameProfile", `{"id":"profiles/sc.toml"}`)
	g.call("gameProfile", `{"id":""}`)
	button := `{"page":1,"position":0,"title":"Gear","label":"","color":"#FF0000","symbol":"","picture":"","steps":[{"keys":["N"]}],"hold":false,"confirmMs":0,"state":""}`
	g.call("renderButton", `{"device":"displaypad","button":`+button+`}`)
	g.call("renderButton", `{"device":"kb7","button":`+button+`}`)
	kb7 := g.steps[4].Answer.(map[string]any)
	source, err := json.Marshal(kb7["buttons"])
	if err != nil {
		t.Fatal(err)
	}
	g.call("placeButton", `{"mode":"copy","device":"kb7","profile":0,"page":1,"position":0,"source":`+string(source)+
		`,"to":{"device":"displaypad","profile":"desktop"}}`)
	g.call("saveDisplayPad", `{"brightness":40,"lockPicture":""}`)
	g.call("saveDisplayPad", `{"brightness":400,"lockPicture":""}`)
	pad := g.steps[5].Answer.(map[string]any)
	g.call("saveDeviceProfile", `{"device":"displaypad","profile":"desktop","version":"`+pad["version"].(string)+`","buttons":[`+button+`]}`)
	g.call("gameProfile", `{"id":"profiles/sc.toml"}`)
	g.s.SetPad(displaypad.Status{BaseCamp: true})
	g.state("state after the saves, Base Camp running", running)

	// The same folder without a DisplayPad loop.
	d.PadReload = nil
	g.s = newService(t, d)
	g.state("state without a DisplayPad", running)
	g.call("deviceProfile", `{"device":"displaypad","profile":"desktop"}`)
	g.call("saveDisplayPad", `{"brightness":40,"lockPicture":""}`)
	g.call("gameProfile", `{"id":"profiles/sc.toml"}`)
	g.call("placeButton", `{"mode":"copy","device":"kb7","profile":0,"page":1,"position":0,"source":`+string(source)+
		`,"to":{"device":"displaypad","profile":"desktop"}}`)
	return g.steps
}

// checkGolden compares steps with the golden file, or writes the file anew
// with -update-golden.
func checkGolden(t *testing.T, steps []goldenStep) {
	t.Helper()
	got, err := json.MarshalIndent(steps, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *updateGolden {
		if err := os.WriteFile(goldenFile, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(goldenFile)
	if err != nil {
		t.Fatalf("%v (run with -update-golden to write it)", err)
	}
	want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
	if !bytes.Equal(got, want) {
		gl, wl := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
		for i := 0; i < len(gl) || i < len(wl); i++ {
			var a, b string
			if i < len(gl) {
				a = gl[i]
			}
			if i < len(wl) {
				b = wl[i]
			}
			if a != b {
				t.Fatalf("differs from %s at line %d:\ngot  %s\nwant %s", goldenFile, i+1, a, b)
			}
		}
	}
}
