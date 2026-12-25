// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/lightedit"
	"github.com/Bananenbaas/commander/screen/internal/module"
	padmodule "github.com/Bananenbaas/commander/screen/internal/modules/displaypad"
	boardmodule "github.com/Bananenbaas/commander/screen/internal/modules/gigabyte"
	kb7module "github.com/Bananenbaas/commander/screen/internal/modules/kb7"
	mousemodule "github.com/Bananenbaas/commander/screen/internal/modules/logitech"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

const answersDir = "../gui/browsertest/testdata/answers"

var updateAnswers = flag.Bool("update-answers", false, "write the parts of the browser check's answers that Go makes anew")

type (
	pathAnswer struct {
		Path string `json:"path"`
	}
	setPluginAnswer struct {
		Plugins  []plugin.Info    `json:"plugins"`
		Question *plugin.Question `json:"question"`
	}
	keptAnswer struct {
		Profiles []keptOut `json:"profiles"`
	}
	programsAnswer struct {
		Programs []string `json:"programs"`
	}
	valuesAnswer struct {
		Values map[string]plugin.Live `json:"values"`
	}
	iconsAnswer struct {
		Icons map[string]string `json:"icons"`
	}
	pictureAnswer struct {
		PNG     string       `json:"png"`
		Picture pictureFrame `json:"picture"`
	}
	framesAnswer struct {
		Frames []string          `json:"frames"`
		Simple *lightedit.Simple `json:"simple"`
		Light  *lightJSON        `json:"light"`
	}
)

var answerTypes = map[string]any{
	"defaults":                 defaultsInfoOut{},
	"deviceLight":              deviceLightOut{},
	"deviceProfile.displaypad": padProfileOut{},
	"deviceProfile.kb7":        deviceProfileOut{},
	"fitTitle":                 titleAnswer{},
	"gameProfile":              gameProfileOut{},
	"keptGameProfiles":         keptAnswer{},
	"lightFrames":              framesAnswer{},
	"lightingInfo":             lightingInfoOut{},
	"mixer":                    mixerOut{},
	"mouse":                    mouseOut{},
	"path":                     pathAnswer{},
	"plugins":                  pluginsOut{},
	"plugins.icons":            iconsAnswer{},
	"plugins.values":           valuesAnswer{},
	"renderLockPicture":        pictureAnswer{},
	"runningPrograms":          programsAnswer{},
	"setPlugin":                setPluginAnswer{},
	"settings":                 settingsInfo{},
	"state":                    stateInfo{},
	"symbols":                  symbolsOut{},
	"update":                   updateInfo{},
}

func openService(t *testing.T) *Service {
	d := (&fake{}).deps(writeFolder(t))
	d.PadReload = func() {}
	s := newService(t, d)
	s.SetState(running)
	return s
}

func servicesOf(t *testing.T, refused error) *Service {
	s := openService(t)
	s.d.ServiceState = func(string) (winsvc.State, error) {
		return winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}, nil
	}
	s.d.SwitchService = func(string, bool) error { return refused }
	return s
}

func savedMouse(t *testing.T) (*Service, map[string]any) {
	s, _ := mouseModuleService(t, writeFolder(t), false)
	profile := call(t, s, "mouse", "")["profile"].(map[string]any)
	profile["reportRate"] = 500
	return s, call(t, s, "saveMouse", saveMouseArgs(t, profile))
}

var answersMade = map[string]func(*testing.T) any{
	"deleteGameProfile": func(t *testing.T) any {
		s := openService(t)
		made := call(t, s, "saveGameProfile", `{"id":"","version":"","name":"New","shortName":"","program":"New.exe","kb7":null}`)
		return call(t, s, "deleteGameProfile", argsOf(t, map[string]any{"id": made["id"], "version": made["version"]}))
	},
	"folderInfo": func(t *testing.T) any {
		s := openService(t)
		s.d.FolderHasSettings = func(string) (bool, error) { return false, nil }
		args, _ := json.Marshal(map[string]string{"dir": t.TempDir()})
		return call(t, s, "folderInfo", string(args))
	},
	"newProfile": func(t *testing.T) any { return call(t, openService(t), "newProfile", "") },
	"ok":         func(t *testing.T) any { return call(t, openService(t), "saveBegin", "") },
	"placeButton": func(t *testing.T) any {
		s := openService(t)
		args, _ := json.Marshal(map[string]any{
			"mode": "copy", "device": "kb7", "profile": 0, "page": 1, "position": 0,
			"source": call(t, s, "deviceProfile", `{"device":"kb7","profile":0}`)["buttons"],
			"to":     map[string]any{"device": "displaypad", "profile": "desktop"},
		})
		return call(t, s, "placeButton", string(args))
	},
	"placeButton.taken": func(t *testing.T) any {
		s := openService(t)
		args, _ := json.Marshal(map[string]any{
			"mode": "copy", "device": "kb7", "profile": 0, "page": 1, "position": 0,
			"source": call(t, s, "deviceProfile", `{"device":"kb7","profile":0}`)["buttons"],
			"to":     map[string]any{"device": "kb7", "profile": 0, "page": 1, "position": 0},
		})
		return call(t, s, "placeButton", string(args))
	},
	"restoreMouseDefaults": func(t *testing.T) any {
		s, _ := savedMouse(t)
		return call(t, s, "restoreMouseDefaults", "")
	},
	"save": func(t *testing.T) any {
		return openService(t).saveAnswer("save", "changed", store.Result{}, nil, noRefusals)
	},
	"save.changed": func(t *testing.T) any {
		return openService(t).saveAnswer("save", "changed", store.Result{}, store.ErrChanged, noRefusals)
	},
	"save.failed": func(t *testing.T) any {
		return openService(t).saveAnswer("save", "changed", store.Result{}, errors.New("failed"), noRefusals)
	},
	"saveDeviceProfiles": func(t *testing.T) any {
		s := openService(t)
		side := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"desktop"}`)
		args, _ := json.Marshal(map[string]any{"sides": []any{side}})
		return call(t, s, "saveDeviceProfiles", string(args))
	},
	"saveDisplayPad": func(t *testing.T) any {
		return call(t, openService(t), "saveDisplayPad", `{"brightness":40,"lockPicture":""}`)
	},
	"saveGameProfile": func(t *testing.T) any {
		return call(t, openService(t), "saveGameProfile", `{"id":"","version":"","name":"New","shortName":"","program":"New.exe","kb7":null}`)
	},
	"saveMotherboard": func(t *testing.T) any {
		s, _ := boardService(t, &boardRig{})
		waitBoard(t, s, connected)
		return call(t, s, "saveMotherboard", savePCIe)
	},
	"saveMouse": func(t *testing.T) any {
		_, answer := savedMouse(t)
		return answer
	},
	"saveMouse.refused": func(t *testing.T) any { return openService(t).refusalOf("saveMouse", "readBack", nil, nil) },
	"service": func(t *testing.T) any {
		return call(t, servicesOf(t, nil), "service", `{"device":"displaypad"}`)
	},
	"setDevice": func(t *testing.T) any {
		s, _ := mouseModuleService(t, writeFolder(t), false)
		return call(t, s, "setDevice", `{"id":"g703","on":false}`)
	},
	"switchService": func(t *testing.T) any {
		return call(t, servicesOf(t, nil), "switchService", `{"device":"displaypad","on":false}`)
	},
	"switchService.failed": func(t *testing.T) any {
		return call(t, servicesOf(t, winsvc.ErrRefused), "switchService", `{"device":"displaypad","on":false}`)
	},
}

func TestBrowserAnswers(t *testing.T) {
	if *updateAnswers {
		writeAnswersOfGo(t)
	}
	entries, err := os.ReadDir(answersDir)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			t.Errorf("%s is no answer", e.Name())
			continue
		}
		found = append(found, name)
		t.Run(name, func(t *testing.T) {
			data := answerFile(t, name)
			if like, ok := answerTypes[name]; ok {
				answer := reflect.New(reflect.TypeOf(like))
				if err := strictly(data, answer.Interface()); err != nil {
					t.Fatal(err)
				}
				if at := difference("", asJSON(t, answer.Interface()), asJSON(t, json.RawMessage(data))); at != "" {
					t.Errorf("Commander's answer and the file differ at %s", at)
				}
				return
			}
			made, ok := answersMade[name]
			if !ok {
				t.Fatal("nothing says what Commander answers here; add it to answerTypes or answersMade")
			}
			if at := otherShape("", asJSON(t, made(t)), asJSON(t, json.RawMessage(data))); at != "" {
				t.Errorf("Commander's answer and the file have another shape at %s", at)
			}
		})
	}
	for name := range answerTypes {
		if !slices.Contains(found, name) {
			t.Errorf("%s.json is missing", name)
		}
	}
	for name := range answersMade {
		if !slices.Contains(found, name) {
			t.Errorf("%s.json is missing", name)
		}
	}
}

func TestBrowserAnswersOfGo(t *testing.T) {
	for name, want := range answersOfGo(t) {
		if at := difference("", asJSON(t, want), asJSON(t, json.RawMessage(answerFile(t, name)))); at != "" {
			t.Errorf("%s.json is not what Go makes, at %s; run go test ./internal/control -run TestBrowserAnswers -update-answers", name, at)
		}
	}
}

func TestBrowserAnswersOfTheDevices(t *testing.T) {
	var st stateInfo
	if err := strictly(answerFile(t, "state"), &st); err != nil {
		t.Fatal(err)
	}
	board := gigabyte.Models()[0]
	want := map[string]module.Info{}
	for _, m := range []module.Module{kb7module.Module{}, mousemodule.Module{}, padmodule.Module{}, boardmodule.Module{Model: board}} {
		want[string(m.Info().ID)] = m.Info()
	}
	for _, m := range st.Modules {
		if in := want[m.ID]; m.Product != in.Name || m.Lead != in.Lead {
			t.Errorf("%s is %q, %q in the file and %q, %q in Commander", m.ID, m.Product, m.Lead, in.Name, in.Lead)
		}
		delete(want, m.ID)
	}
	if len(want) > 0 {
		t.Errorf("not in the file: %v", want)
	}
	var mouse struct {
		Profile struct {
			Buttons []json.RawMessage `json:"buttons"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(answerFile(t, "mouse"), &mouse); err != nil {
		t.Fatal(err)
	}
	for i, raw := range mouse.Profile.Buttons {
		var b struct {
			buttonIn
			Fixed bool `json:"fixed"`
		}
		if err := strictly(raw, &b); err != nil {
			t.Errorf("mouse button %d: %v", i, err)
		}
	}
}

func answersOfGo(t *testing.T) map[string]any {
	t.Helper()
	var st stateInfo
	var lights deviceLightOut
	for name, to := range map[string]any{"state": &st, "deviceLight": &lights} {
		if err := strictly(answerFile(t, name), to); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	made := boardState(t.TempDir(), gigabyte.Status{}, gigabyte.Models()[0])
	st.Motherboard.Adjusts = made.Adjusts
	for i := range made.Zones {
		if i < len(st.Motherboard.Zones) {
			zone := st.Motherboard.Zones[i]
			zone.ID, zone.Label = made.Zones[i].ID, made.Zones[i].Label
			made.Zones[i] = zone
		}
	}
	st.Motherboard.Zones = made.Zones

	data, err := (&layout.File{Light: lightedit.ToFile(*lights.Simple)}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	f, err := layout.DecodeFile(data)
	if err != nil {
		t.Fatal(err)
	}
	stack, err := layout.BuildLight(f.Light)
	if err != nil {
		t.Fatal(err)
	}
	lights.Light, lights.States = toLightJSON(f.Light), []string{}
	for _, state := range stack.States() {
		lights.States = append(lights.States, state.Name)
	}
	draft, err := json.Marshal(map[string]any{"simple": lights.Simple})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{
		"state": st, "deviceLight": lights, "lightingInfo": lightingInfo(),
		"symbols":     call(t, openService(t), "symbols", ""),
		"lightFrames": call(t, openService(t), "lightFrames", string(draft)),
	}
}

func writeAnswersOfGo(t *testing.T) {
	t.Helper()
	for name, answer := range answersOfGo(t) {
		if data, err := os.ReadFile(answerPath(name)); err == nil && difference("", asJSON(t, answer), asJSON(t, json.RawMessage(data))) == "" {
			continue
		}
		var out bytes.Buffer
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(answer); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(answerPath(name), out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func answerPath(name string) string { return filepath.Join(answersDir, name+".json") }

func answerFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(answerPath(name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func strictly(data []byte, to any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(to); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("something follows the answer")
	}
	return nil
}

func difference(at string, a, b any) string {
	x, isMap := a.(map[string]any)
	y, both := b.(map[string]any)
	if isMap && both {
		return inFields(at, x, y, difference)
	}
	p, isList := a.([]any)
	q, both := b.([]any)
	if isList && both && len(p) == len(q) {
		for i := range p {
			if found := difference(fmt.Sprintf("%s[%d]", at, i), p[i], q[i]); found != "" {
				return found
			}
		}
		return ""
	}
	if !reflect.DeepEqual(a, b) {
		return fmt.Sprintf("%s: %v and %v", at, a, b)
	}
	return ""
}

func otherShape(at string, a, b any) string {
	if a == nil || b == nil {
		return ""
	}
	x, isMap := a.(map[string]any)
	y, both := b.(map[string]any)
	if isMap && both {
		return inFields(at, x, y, otherShape)
	}
	if reflect.TypeOf(a) != reflect.TypeOf(b) {
		return fmt.Sprintf("%s: %T and %T", at, a, b)
	}
	return ""
}

func inFields(at string, a, b map[string]any, compare func(string, any, any) string) string {
	for _, pair := range [][2]map[string]any{{a, b}, {b, a}} {
		for key := range pair[0] {
			if _, ok := pair[1][key]; !ok {
				return at + "." + key + ": only one has it"
			}
		}
	}
	for key := range a {
		if found := compare(at+"."+key, a[key], b[key]); found != "" {
			return found
		}
	}
	return ""
}
