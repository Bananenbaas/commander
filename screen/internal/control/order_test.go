// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	padmodule "github.com/Bananenbaas/commander/screen/internal/modules/displaypad"
	kb7module "github.com/Bananenbaas/commander/screen/internal/modules/kb7"
)

type kept struct {
	order []string
	err   error
	saves int
}

func orderFolder(t *testing.T) string {
	t.Helper()
	dir := writeFolder(t)
	for name, order := range map[string]string{"ed": "2", "ms": "3"} {
		text := "name = \"" + name + "\"\nprogram = \"" + name + ".exe\"\norder = " + order + "\n"
		if err := os.WriteFile(filepath.Join(dir, "profiles", name+".toml"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func orderService(t *testing.T, dir string, k *kept, save func(module.Settings) error) *Service {
	t.Helper()
	reg, err := module.NewRegistry([]module.Module{kb7module.Module{}, padmodule.Module{}}, module.Settings{}, save)
	if err != nil {
		t.Fatal(err)
	}
	d := (&fake{}).deps(dir)
	d.PadReload = func() {}
	d.Modules = reg
	d.ProfileOrder = func() ([]string, error) { return k.order, nil }
	d.SetProfileOrder = func(ids []string) error {
		if k.err != nil {
			return k.err
		}
		k.order = ids
		k.saves++
		return nil
	}
	s := newService(t, d)
	s.SetState(running)
	return s
}

func idsOf(m map[string]any, list string) string {
	var out []string
	for _, e := range m[list].([]any) {
		out = append(out, e.(map[string]any)["id"].(string))
	}
	return strings.Join(out, " ")
}

func TestOrderOfTheProfiles(t *testing.T) {
	dir := orderFolder(t)
	k := &kept{}
	s := orderService(t, dir, k, nil)
	if got := idsOf(call(t, s, "state", ""), "games"); got != "profiles/sc.toml profiles/ed.toml profiles/ms.toml" {
		t.Fatalf("at first %q", got)
	}
	before := layout.FolderMark(dir)
	if m := call(t, s, "saveOrder", `{"list":"profiles","ids":["profiles/ms.toml","profiles/sc.toml","profiles/ed.toml"]}`); m["ok"] != true || k.saves != 1 {
		t.Fatalf("answer %v, %d saves", m, k.saves)
	}
	m := call(t, s, "state", "")
	if got := idsOf(m, "games"); got != "profiles/ms.toml profiles/sc.toml profiles/ed.toml" {
		t.Errorf("after the save %q", got)
	}
	if n := m["profiles"].([]any)[0].(map[string]any)["number"]; n != float64(0) {
		t.Errorf("the places on the KB7 start with %v", n)
	}
	if layout.FolderMark(dir) != before {
		t.Error("the files of the profiles changed")
	}
	cfg, err := layout.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	runs := map[string]bool{"ms.exe": true, "ed.exe": true, "StarCitizen.exe": true}
	if got := strings.Join(layout.StartOrder(nil, runs, cfg.Games), " "); got != "StarCitizen.exe ed.exe ms.exe" {
		t.Errorf("the profiles that start go %q", got)
	}

	if err := os.WriteFile(filepath.Join(dir, "profiles", "aa.toml"), []byte("name = \"New\"\nprogram = \"aa.exe\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "profiles", "sc.toml")); err != nil {
		t.Fatal(err)
	}
	s = orderService(t, dir, k, nil)
	if got := idsOf(call(t, s, "state", ""), "games"); got != "profiles/ms.toml profiles/ed.toml profiles/aa.toml" {
		t.Errorf("with a new one and without another %q", got)
	}
	call(t, s, "saveOrder", `{"list":"profiles","ids":["profiles/aa.toml","profiles/ms.toml","profiles/ed.toml"]}`)
	if got := strings.Join(k.order, " "); got != "profiles/aa.toml profiles/sc.toml profiles/ms.toml profiles/ed.toml" {
		t.Errorf("the one that is gone has lost its place: %q", got)
	}
}

func TestOrderOfTheDevices(t *testing.T) {
	var saved []string
	s := orderService(t, orderFolder(t), &kept{}, func(set module.Settings) error { saved = set.Order; return nil })
	s.SetPad(displaypad.Status{Connected: true})
	if m := call(t, s, "state", ""); idsOf(m, "devices") != "kb7 displaypad" || idsOf(m, "modules") != "kb7 displaypad" {
		t.Fatalf("at first %q, %q", idsOf(m, "devices"), idsOf(m, "modules"))
	}
	if m := call(t, s, "saveOrder", `{"list":"devices","ids":["displaypad","kb7"]}`); m["ok"] != true {
		t.Fatalf("answer %v", m)
	}
	m := call(t, s, "state", "")
	if idsOf(m, "devices") != "displaypad kb7" || idsOf(m, "modules") != "displaypad kb7" {
		t.Errorf("after the save %q, %q", idsOf(m, "devices"), idsOf(m, "modules"))
	}
	if g := m["activeGame"].(map[string]any); g["device"] != "kb7" {
		t.Errorf("the active game profile comes from %v", g["device"])
	}
	if got := strings.Join(saved, " "); got != "displaypad kb7" {
		t.Errorf("saved %q", got)
	}
}

func TestOrderThatCanNotBeSaved(t *testing.T) {
	notSaved := &appdata.SettingsError{Err: os.ErrPermission}
	k := &kept{err: notSaved}
	s := orderService(t, orderFolder(t), k, func(module.Settings) error { return notSaved })
	before := call(t, s, "state", "")
	for args, want := range map[string]string{
		`{"list":"profiles","ids":["profiles/ms.toml","profiles/sc.toml"]}`: "saveOrder: Commander can't save its settings.",
		`{"list":"devices","ids":["displaypad","kb7"]}`:                     "saveOrder: Commander can't save its settings.",
		`{"list":"plugins","ids":["a"]}`:                                    `saveOrder: unknown list "plugins"`,
		`{"list":1}`:                                                        "saveOrder: bad arguments",
	} {
		if _, err := s.Handle(context.Background(), "saveOrder", json.RawMessage(args)); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: %v, want %q", args, err, want)
		}
	}
	after := call(t, s, "state", "")
	for _, list := range []string{"games", "devices", "modules"} {
		if idsOf(after, list) != idsOf(before, list) {
			t.Errorf("%s became %q", list, idsOf(after, list))
		}
	}
	plain := newService(t, (&fake{}).deps(orderFolder(t)))
	for _, list := range []string{"profiles", "devices"} {
		if _, err := plain.Handle(context.Background(), "saveOrder", json.RawMessage(`{"list":"`+list+`","ids":[]}`)); err == nil {
			t.Errorf("%s were saved without a way to save them", list)
		}
	}
}

func TestOrderThatCanNotBeRead(t *testing.T) {
	d := (&fake{}).deps(orderFolder(t))
	said := 0
	d.Logf = func(format string, _ ...any) {
		if strings.Contains(format, "order of the game profiles") {
			said++
		}
	}
	d.ProfileOrder = func() ([]string, error) { return nil, errors.New("no") }
	s := newService(t, d)
	for range 2 {
		if got := idsOf(call(t, s, "state", ""), "games"); got != "profiles/sc.toml profiles/ed.toml profiles/ms.toml" {
			t.Errorf("games %q", got)
		}
	}
	if said != 1 {
		t.Errorf("the log says it %d times", said)
	}
}
