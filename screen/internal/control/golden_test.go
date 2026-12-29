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

var updateGolden = flag.Bool("update-golden", false, "write testdata/golden.json anew")

const goldenFile = "testdata/golden.json"

var goldenAdded = map[string]bool{"status": true, "tone": true, "modules": true, "followDevices": true, "activeGame": true, "placesVersion": true}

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

func (g *goldenRun) state(name string, st supervisor.State) {
	g.steps = append(g.steps, goldenStep{Name: name, Answer: g.value(g.s.state(st))})
}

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

func (g *goldenRun) clean(s string) string {
	s = strings.ReplaceAll(s, g.dir, "$DIR")
	s = strings.ReplaceAll(s, filepath.ToSlash(g.dir), "$DIR")
	if strings.HasPrefix(s, "$DIR") {
		s = strings.ReplaceAll(s, `\`, "/")
	}
	return s
}

func TestGolden(t *testing.T) {
	checkGolden(t, goldenSteps(t, false))
}

func TestGoldenWithModules(t *testing.T) {
	if *updateGolden {
		t.Skip("the file is written by TestGolden")
	}
	checkGolden(t, goldenSteps(t, true))
}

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
