// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	padmodule "github.com/Bananenbaas/commander/screen/internal/modules/displaypad"
	boardmodule "github.com/Bananenbaas/commander/screen/internal/modules/gigabyte"
	kb7module "github.com/Bananenbaas/commander/screen/internal/modules/kb7"
	mousemodule "github.com/Bananenbaas/commander/screen/internal/modules/logitech"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

const (
	statesFile  = "../gui/browsertest/testdata/states.json"
	changesFile = "../gui/browsertest/testdata/changes.json"
	loadProblem = `reading C:\Example\Commander\devices\kb7\profiles\deep-dive.toml: line 12: expected value but found "]" instead`
)

var longNames = map[string]string{
	"kb7":         "Keyboard with a touchscreen left",
	"g703":        "LightspeedWirelessGamingMouse703",
	"displaypad":  "Twelve little screens by monitor",
	"motherboard": "MMMMMMMMMMMMMMMMMMMMMMMMMMMMMMMM",
}

type situation struct {
	kb7     supervisor.State
	pad     displaypad.Status
	board   gigabyte.Status
	mouse   device.Refusal
	noMouse bool
	noLoad  bool
	empty   bool
	off     []string
}

func onKB7(change func(*supervisor.State)) situation {
	st := supervisor.State{Phase: supervisor.Running, Run: run.Status{
		Profile: 1, Name: "Space Trader", Game: "Space Trader", ScreenOff: 5,
		Names: [5]string{"Desktop", "Space Trader", "Deep Dive", "DEFAULT 04", "DEFAULT 05"},
	}}
	if change != nil {
		change(&st)
	}
	return situation{kb7: st, pad: displaypad.Status{Connected: true, Game: "Space Trader"}, board: gigabyte.Status{Present: true, Connected: true}}
}

func waitsFor(what string) situation {
	return onKB7(func(st *supervisor.State) { st.Run = run.Status{Profile: -1, Waiting: what} })
}

func applying(p apply.Progress) situation {
	return onKB7(func(st *supervisor.State) {
		*st = supervisor.State{Phase: supervisor.Applying, Run: run.Status{Profile: -1}, Progress: p}
	})
}

func resting(kind string) situation {
	return onKB7(func(st *supervisor.State) {
		*st = supervisor.State{Phase: supervisor.Resting, Run: run.Status{Profile: -1}, Rest: true, RestKind: kind}
	})
}

func saveFailed(kb7 module.DeviceName, change func(*supervisor.State)) situation {
	return onKB7(func(st *supervisor.State) {
		st.Owed, st.SaveFails = true, 1
		change(st)
		st.Err = "Could not save to " + kb7.InSentence() + ". " + st.SaveErr
	})
}

func with(s situation, change func(*situation)) situation {
	change(&s)
	return s
}

var firmware = device.Refusal{Kind: device.Firmware, Version: "9.9.9"}

func situations(kb7 module.DeviceName) map[string]situation {
	calm := onKB7(nil)
	noAnswer := func(st *supervisor.State) { st.SaveErr, st.NoAnswer = "device: timed out", true }
	all := map[string]situation{
		"running":   calm,
		"applying":  applying(apply.Progress{}),
		"sending 7": applying(apply.Progress{Stage: apply.StagePictures, Done: 6, Total: 13}),
		"sending 8": applying(apply.Progress{Stage: apply.StagePictures, Done: 7, Total: 13}),
		"finishing": applying(apply.Progress{Stage: apply.StageFinishing}),
	}
	all["starting"] = onKB7(func(st *supervisor.State) { *st = supervisor.State{Run: run.Status{Profile: -1}} })
	all["stopped"] = onKB7(func(st *supervisor.State) { st.Phase, st.Run = supervisor.Stopped, run.Status{Profile: -1} })
	all["reloading"] = onKB7(func(st *supervisor.State) {
		st.Run, st.Reloading = run.Status{Profile: -1, Waiting: "keyboard"}, true
	})
	all["saved"] = onKB7(func(st *supervisor.State) { st.Note = "3 pictures sent, 9 unchanged." })

	all["owed"] = saveFailed(kb7, func(st *supervisor.State) { noAnswer(st); st.SaveFails = 0 })
	all["not saved"] = saveFailed(kb7, noAnswer)
	all["not saved 2"] = saveFailed(kb7, func(st *supervisor.State) { noAnswer(st); st.SaveFails = 2 })
	all["not saved, away"] = saveFailed(kb7, func(st *supervisor.State) {
		st.SaveErr, st.NotConnected = kb7.AtStart()+" is not connected.", true
		st.Run = run.Status{Profile: -1, Waiting: "keyboard"}
	})
	all["not saved, reloading"] = saveFailed(kb7, func(st *supervisor.State) {
		noAnswer(st)
		st.Run, st.Reloading = run.Status{Profile: -1, Waiting: "keyboard"}, true
	})
	all["not saved, unplug"] = saveFailed(kb7, func(st *supervisor.State) {
		st.SaveErr, st.ErrUnplug = kb7.AtStart()+" did not take the last picture.", true
		st.Run = run.Status{Profile: -1, Waiting: run.WaitReplug}
	})
	all["not saved, firmware"] = saveFailed(kb7, func(st *supervisor.State) {
		st.SaveErr, st.Unsupported = module.RefusalReason(kb7, firmware), true
		st.Run = run.Status{Profile: -1, Waiting: run.WaitFirmware, Refusal: firmware}
	})

	all["changed"] = onKB7(func(st *supervisor.State) { st.Changed, st.ChangedBy = true, defaults.ChangedFound })
	all["changed half"] = onKB7(func(st *supervisor.State) { st.Changed, st.ChangedBy = true, defaults.ChangedUnfinished })
	all["changed, old error"] = onKB7(func(st *supervisor.State) {
		st.Changed, st.ChangedBy, st.Err = true, defaults.ChangedFound, "Could not reload the configuration. Commander is still using the previous one."
	})
	all["changed, new error"] = onKB7(func(st *supervisor.State) {
		st.Changed, st.ChangedBy, st.Err = true, defaults.ChangedFound, module.NotResponding(kb7)
	})
	all["changed, applying"] = onKB7(func(st *supervisor.State) {
		*st = supervisor.State{Phase: supervisor.Applying, Run: run.Status{Profile: -1}, Changed: true, ChangedBy: defaults.ChangedFound}
	})
	all["rest"] = resting(defaults.RestDefaults)
	all["rest as is"] = resting(defaults.RestAsIs)
	all["rest factory"] = resting(defaults.RestFactory)

	all["error"] = onKB7(func(st *supervisor.State) {
		*st = supervisor.State{Phase: supervisor.Failed, Run: run.Status{Profile: -1}, Err: "opening the sound of this PC failed"}
	})
	all["unplug"] = onKB7(func(st *supervisor.State) {
		st.Err, st.ErrUnplug = kb7.AtStart()+" did not take the last picture.", true
		st.Run = run.Status{Profile: -1, Waiting: run.WaitReplug}
	})
	all["not responding"] = waitsFor(run.WaitReplug)
	all["away"] = waitsFor("keyboard")
	all["swarm"] = waitsFor("Swarm II")

	all["firmware"] = with(waitsFor(run.WaitFirmware), func(s *situation) {
		s.kb7.Run.Refusal, s.mouse, s.noMouse = firmware, firmware, true
		s.pad, s.board = displaypad.Status{Refusal: firmware}, gigabyte.Status{Present: true, Refusal: firmware}
	})
	all["incomplete"] = with(waitsFor(run.WaitIncomplete), func(s *situation) {
		s.kb7.Run.Refusal = device.Refusal{Kind: device.Incomplete}
		s.pad = displaypad.Status{Refusal: device.Refusal{Kind: device.Incomplete}}
	})
	all["nothing connected"] = with(waitsFor("keyboard"), func(s *situation) {
		s.pad, s.board, s.noMouse = displaypad.Status{}, gigabyte.Status{Present: true}, true
	})
	all["taken"] = with(calm, func(s *situation) {
		s.pad, s.board = displaypad.Status{BaseCamp: true}, gigabyte.Status{Present: true, Held: true}
	})
	all["no pictures"] = with(calm, func(s *situation) { s.pad.PicturesFailed = true })
	all["folder"] = with(onKB7(func(st *supervisor.State) {
		*st = supervisor.State{Phase: supervisor.Failed, Run: run.Status{Profile: -1}, Err: loadProblem}
	}), func(s *situation) { s.noLoad = true })
	all["without KB7"] = with(calm, func(s *situation) { s.off = []string{"kb7"} })
	all["without pad"] = with(calm, func(s *situation) { s.off = []string{"displaypad"} })
	all["all off"] = with(calm, func(s *situation) { s.off = []string{"kb7", "g703", "displaypad", "motherboard"} })
	all["nothing seen"] = situation{kb7: waitsFor("keyboard").kb7, noMouse: true, empty: true}
	return all
}
func stateOf(t *testing.T, sit situation, names map[string]string) stateInfo {
	t.Helper()
	board := gigabyte.Models()[0]
	reg, err := module.NewRegistry([]module.Module{
		kb7module.Module{}, mousemodule.Module{}, padmodule.Module{}, boardmodule.Module{Model: board},
	}, module.Settings{Names: names, Off: sit.off}, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if !sit.empty {
		dir = writeFolder(t)
	}
	d := (&fake{}).deps(dir)
	d.Modules, d.PadReload = reg, func() {}
	if sit.noLoad {
		d.Load = func(string) (*layout.Config, error) { return nil, errors.New(loadProblem) }
	}
	s := newService(t, d)
	s.mu.Lock()
	s.pad, s.board, s.mouseConnected, s.mouseRefusal = sit.pad, sit.board, !sit.noMouse, sit.mouse
	s.padSeen, s.boardSeen, s.mouseSeen = !sit.empty, !sit.empty, !sit.empty
	s.mu.Unlock()
	s.SetState(sit.kb7)
	out := s.state(sit.kb7)
	if !slices.Contains(sit.off, "g703") {
		out.Devices = append(out.Devices, s.mouseEntry(s.mouseNow()))
	}
	if !slices.Contains(sit.off, "motherboard") {
		out.Devices = append(out.Devices, s.boardEntry(board, sit.board, !sit.empty))
		info := boardState(dir, sit.board, board)
		out.Motherboard = &info
	}
	return out
}

func partOf(t *testing.T, st stateInfo) map[string]any {
	t.Helper()
	all := asJSON(t, st).(map[string]any)
	out := map[string]any{"progress": all["progress"], "reloading": st.Reloading}
	for _, key := range []string{"phase", "status", "failed", "error", "errorFrom", "keyboard", "devices", "activeGame", "loadError"} {
		out[key] = all[key]
	}
	if st.LoadError != "" {
		for _, key := range []string{"profiles", "games", "desktop", "kb7"} {
			out[key] = all[key]
		}
	}
	if len(st.Devices) == 0 || st.Devices[0].ID != deviceKB7 {
		out["profiles"], out["kb7"] = all["profiles"], all["kb7"]
		out["devices"] = append(all["devices"].([]any), map[string]any{"id": deviceKB7, "known": false, "connected": false})
	}
	var mods []any
	for _, m := range st.Modules {
		mods = append(mods, map[string]any{"id": m.ID, "name": m.Name, "on": m.On, "renamed": m.Renamed})
	}
	out["modules"] = mods
	for key, fields := range map[string][]string{"displaypad": {"connected", "baseCamp", "picturesFailed"}, "motherboard": {"connected", "held"}} {
		from, ok := all[key].(map[string]any)
		if !ok {
			continue
		}
		part := map[string]any{}
		for _, field := range fields {
			part[field] = from[field]
		}
		out[key] = part
	}
	return out
}

func differing(from, to map[string]any) map[string]any {
	out := map[string]any{}
	for key, v := range to {
		was, had := from[key]
		if !had && (v == nil || v == false) {
			continue
		}
		if list, ok := v.([]any); ok && (key == "devices" || key == "modules") {
			var changed []any
			for _, e := range list {
				entry := e.(map[string]any)
				i := slices.IndexFunc(was.([]any), func(o any) bool { return o.(map[string]any)["id"] == entry["id"] })
				if part := differing(was.([]any)[i].(map[string]any), entry); len(part) > 0 {
					part["id"] = entry["id"]
					changed = append(changed, part)
				}
			}
			if len(changed) > 0 {
				out[key] = changed
			}
			continue
		}
		x, isMap := was.(map[string]any)
		y, both := v.(map[string]any)
		if isMap && both {
			if part := differing(x, y); len(part) > 0 {
				out[key] = part
			}
		} else if difference("", was, v) != "" {
			out[key] = v
		}
	}
	return out
}

func statesOfGo(t *testing.T) []byte {
	t.Helper()
	base := asJSON(t, json.RawMessage(answerFile(t, "state"))).(map[string]any)
	var out bytes.Buffer
	out.WriteString("{\n")
	product := situations(module.DeviceName{Name: kb7Product})
	named := situations(module.DeviceName{Name: longNames[deviceKB7], Given: true})
	for i, name := range slices.Sorted(maps.Keys(product)) {
		line, err := json.Marshal(map[string]any{
			"product": differing(base, partOf(t, stateOf(t, product[name], nil))),
			"named":   differing(base, partOf(t, stateOf(t, named[name], longNames))),
		})
		if err != nil {
			t.Fatal(err)
		}
		if i > 0 {
			out.WriteString(",\n")
		}
		fmt.Fprintf(&out, "%q: %s", name, line)
	}
	out.WriteString("\n}\n")
	return out.Bytes()
}

func TestBrowserStates(t *testing.T) {
	for id, name := range longNames {
		if n := utf8.RuneCountInString(name); n != module.MaxName {
			t.Errorf("the long name of %s has %d characters and may have %d", id, n, module.MaxName)
		}
	}
	made := statesOfGo(t)
	if *updateAnswers {
		if err := os.WriteFile(statesFile, made, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(statesFile)
	if err != nil {
		t.Fatal(err)
	}
	if at := difference("", asJSON(t, json.RawMessage(made)), asJSON(t, json.RawMessage(data))); at != "" {
		t.Errorf("states.json is not what Go makes, at %s; run go test ./internal/control -run TestBrowserStates -update-answers", at)
	}
}

func merged(into, change map[string]any) map[string]any {
	out := maps.Clone(into)
	for key, v := range change {
		x, isMap := out[key].(map[string]any)
		y, both := v.(map[string]any)
		if isMap && both {
			v = merged(x, y)
		}
		out[key] = v
	}
	return out
}

func TestBrowserChanges(t *testing.T) {
	data, err := os.ReadFile(changesFile)
	if err != nil {
		t.Fatal(err)
	}
	var changes map[string]map[string]map[string]any
	if err := strictly(data, &changes); err != nil {
		t.Fatal(err)
	}
	for name, answers := range changes {
		for answer, change := range answers {
			t.Run(name+" "+answer, func(t *testing.T) {
				all := merged(asJSON(t, json.RawMessage(answerFile(t, answer))).(map[string]any), change)
				raw, err := json.Marshal(all)
				if err != nil {
					t.Fatal(err)
				}
				if like, ok := answerTypes[answer]; ok {
					typed := reflect.New(reflect.TypeOf(like)).Interface()
					if err := strictly(raw, typed); err != nil {
						t.Fatal(err)
					}
					if at := difference("", asJSON(t, typed), any(all)); at != "" {
						t.Errorf("Commander's answer and the change differ at %s", at)
					}
				} else if made, ok := answersMade[answer]; !ok {
					t.Error("this is no answer")
				} else if at := otherShape("", asJSON(t, made(t)), any(all)); at != "" {
					t.Errorf("Commander's answer and the change have another shape at %s", at)
				}
			})
		}
	}
}
