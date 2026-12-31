// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func sameParts(a, b reflect.Value, name string, found func(name string, isSame bool)) {
	for i := range a.NumField() {
		x, y, at := a.Field(i), b.Field(i), name+a.Type().Field(i).Name
		switch x.Kind() {
		case reflect.Struct:
			sameParts(x, y, at+".", found)
		case reflect.Func, reflect.Slice:
			found(at, x.Pointer() == y.Pointer() && (x.Kind() == reflect.Func || x.Len() == y.Len()))
		case reflect.String:
			found(at, x.String() == y.String())
		case reflect.Interface:
			found(at, x.Elem().IsValid() == y.Elem().IsValid() && (!x.Elem().IsValid() || x.Elem().Type() == y.Elem().Type()))
		default:
			found(at, false)
		}
	}
}

func partsThatAre(isSame bool, a, b outside) (out []string) {
	sameParts(reflect.ValueOf(a), reflect.ValueOf(b), "", func(name string, same bool) {
		if same == isSame {
			out = append(out, name)
		}
	})
	return out
}

func somePretend() pretending {
	return pretending{
		program: func() (string, string, bool) { return "pretend", "aa", true },
		plugged: func([]uint16) ([]device.Plugged, error) { return nil, nil },
		follows: func(context.Context, func()) {},
	}
}

func TestOnlyTheIconIsRealWithPretendDevices(t *testing.T) {
	real := standIns(&reached{}, &standInTray{}, "real-")
	exe := filepath.Join(t.TempDir(), "commander.exe")
	got := onlyPretend(somePretend(), exe, real)
	if same := partsThatAre(true, real, got); !slices.Equal(same, []string{"tray"}) {
		t.Errorf("the same as in a real Commander: %q", same)
	}
	if got.modules != nil {
		t.Errorf("built in: %v", got.modules)
	}
}

func TestNothingRealComesInTheOptions(t *testing.T) {
	r := &reached{}
	got := onlyPretend(somePretend(), filepath.Join(t.TempDir(), "commander.exe"), standIns(r, &standInTray{}, "real-"))
	var d control.Deps
	got.services("commander.exe", &d)
	if d.ServiceState != nil || d.SwitchService != nil {
		t.Error("the services of Windows are there")
	}
	var o supervisor.Options
	got.kb7(&o)
	if o.Loop == nil || o.Apply == nil || o.Defaults == nil || o.UserLock == nil {
		t.Errorf("the KB7 is left to the supervisor: %+v", o)
	}
	if _, err := o.Apply(t.Context(), nil, true); err == nil {
		t.Error("a save to the KB7 works")
	}
	if _, _, err := o.Defaults(t.Context(), supervisor.Reset, true); err == nil {
		t.Error("a reset of the KB7 works")
	}
	var g guestdevices.Options
	got.guests(&g)
	if on, err := got.startup.enabled("commander.exe"); on || err != nil {
		t.Errorf("Start with Windows: %v, %v", on, err)
	}
	if got.startup.enable("commander.exe", "") == nil || got.startup.disable() == nil {
		t.Error("Start with Windows can be changed")
	}
	if _, err := got.board(); err != nil {
		t.Errorf("the motherboard: %v", err)
	}
	if got.own("commander.exe", updateFiles{}, t.Logf) != nil {
		t.Error("the files of an update are looked at")
	}
	if all := r.all(); len(all) != 0 {
		t.Errorf("reached: %q", all)
	}
}

func TestPretendNamesAreTheirOwn(t *testing.T) {
	icon, dir := &standInTray{}, t.TempDir()
	one := onlyPretend(somePretend(), filepath.Join(dir, "one", "commander.exe"), standIns(&reached{}, icon, "real-"))
	again := onlyPretend(somePretend(), filepath.Join(strings.ToUpper(dir), "ONE", "commander.exe"), standIns(&reached{}, icon, "real-"))
	other := onlyPretend(somePretend(), filepath.Join(dir, "other", "commander.exe"), standIns(&reached{}, icon, "real-"))
	real := realOutside()
	for _, names := range [][4]string{{one.switching, again.switching, other.switching, real.switching}, {one.ready, again.ready, other.ready, real.ready}} {
		if names[0] != names[1] || names[0] == names[2] || names[0] == names[3] || !strings.HasPrefix(names[0], `Local\Commander-Pretend-`) {
			t.Errorf("%q", names)
		}
	}
	take := func(o outside) (func() error, error) {
		var s supervisor.Options
		o.kb7(&s)
		return s.UserLock()
	}
	release, err := take(one)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := take(again); err != runlock.ErrUserHeld {
		t.Errorf("a second one in the same folder: %v", err)
	}
	letGo, err := take(other)
	if err != nil {
		t.Fatalf("one in another folder: %v", err)
	}
	letGo()
}

func TestARealCommanderReachesWhatIsReal(t *testing.T) {
	real := realOutside()
	sameParts(reflect.ValueOf(real), reflect.ValueOf(outside{}), "", func(name string, isEmpty bool) {
		if isEmpty != (name == "follows") {
			t.Errorf("%s: empty is %v", name, isEmpty)
		}
	})
	if len(real.modules) != len(modules) || len(modules) == 0 {
		t.Errorf("%d of the %d modules", len(real.modules), len(modules))
	}
	if real.switching != `Local\Commander-Switching` || real.ready != `Local\Commander-Ready` {
		t.Errorf("%q, %q", real.switching, real.ready)
	}
	var o supervisor.Options
	real.kb7(&o)
	if !reflect.DeepEqual(o, supervisor.Options{}) {
		t.Errorf("the KB7 gets %+v", o)
	}
	var d control.Deps
	real.services("commander.exe", &d)
	if d.ServiceState == nil || d.SwitchService == nil {
		t.Error("the services of Windows are missing")
	}
}

const outsideFile = "outside_windows.go"

var reachesOut = map[string][]string{
	"appdata.LoadFolder":    {outsideFile, "portable.go"},
	"autostart.Enabled":     {outsideFile},
	"autostart.Enable":      {outsideFile},
	"autostart.Disable":     {outsideFile},
	"device.PluggedIn":      {outsideFile},
	"http.Client":           {"secondfile.go"},
	"http.RoundTripper":     {outsideFile, "secondfile.go"},
	"http.Request":          {outsideFile},
	"http.Response":         {outsideFile},
	"http.DefaultTransport": {outsideFile},
	"modules":               {"modules.go", outsideFile, "portable.go"},
	"newOwnProgram":         {"main_windows.go", outsideFile, "ownprogram.go"},
	"pcinfo.Board":          {outsideFile},
	"registry.OpenKey":      {"installed_windows.go"},
	"runElevated":           {"service_windows.go"},
	"runlock.AcquireUser":   nil,
	"runlock.Acquire":       nil,
	"setAppsListVersion":    {"installed_windows.go", outsideFile},
	"switchService":         {outsideFile, "service_windows.go"},
	"tray.Run":              {outsideFile},
	"update.Client":         {"secondfile.go"},
	"winsvc.Control":        {"main_windows.go", outsideFile, "service.go", "service_windows.go"},
	"http.DefaultClient":    nil,
	"http.Get":              nil,
	"deviceupdate.GetBy":    {"deviceupdates_windows.go"},
	"registry.CreateKey":    nil,
	"registry.DeleteKey":    nil,
}

var mayBeImported = strings.Fields(`access action appdata apply audio autostart battery bridge child control defaults device
	deviceupdate folder gameswitch guest guestdevices gui icon layout module modules/displaypad modules/everest modules/gigabyte
	modules/kb7 modules/logitech ownfiles panics pcinfo pipe plugin procs run runlock secondfile sentence session startenv store
	supervisor tray update winsvc`)

func TestOnlyOneFileReachesOut(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string][]string{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range f.Imports {
			path := strings.Trim(i.Path.Value, `"`)
			if own, ok := strings.CutPrefix(path, "github.com/Bananenbaas/commander/screen/internal/"); ok && !slices.Contains(mayBeImported, own) {
				t.Errorf("%s imports %s", name, own)
			}
		}
		use := func(what string) {
			if _, isKnown := reachesOut[what]; isKnown && !slices.Contains(found[what], name) {
				found[what] = append(found[what], name)
			}
		}
		var look func(n ast.Node) bool
		look = func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if x, ok := n.X.(*ast.Ident); ok {
					use(x.Name + "." + n.Sel.Name)
				}
				ast.Inspect(n.X, look)
				return false
			case *ast.Ident:
				use(n.Name)
			}
			return true
		}
		ast.Inspect(f, look)
	}
	for what, want := range reachesOut {
		slices.Sort(found[what])
		slices.Sort(want)
		if !slices.Equal(found[what], want) {
			t.Errorf("%s is used in %q, want %q", what, found[what], want)
		}
	}
}
