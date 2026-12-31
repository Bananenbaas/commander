// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

const (
	pretendEnv    = "COMMANDER_PRETEND_EXE"
	toyKeyboard   = "razer-toy-keyboard"
	toyMouse      = "razer-toy-mouse"
	toyReader     = "razer-toy-read-only-mouse"
	lifeWait      = 30 * time.Second
	scProfileFile = "profiles/sc.toml"

	oneSecondOfLog = 1100 * time.Millisecond
)

var sentRow = regexp.MustCompile(`"sent (\w+) (?:[0-9a-f]{2} ){7}0f 03 00 00 00 00 [0-9a-f]{2} ([0-9a-f]{2} [0-9a-f]{2} [0-9a-f]{2})`)

type wholeLife struct {
	*testing.T
	dir, exe, file string
	c              *commanderRun

	mu      sync.Mutex
	lines   []string
	running map[string]bool
}

func (l *wholeLife) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *wholeLife) said() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.lines[max(0, len(l.lines)-40):])
}

func (l *wholeLife) call(name, args string) map[string]any {
	l.Helper()
	got, err := l.c.svc.Handle(context.Background(), name, json.RawMessage(args))
	if err != nil {
		l.Fatalf("%s: %v\n%s", name, err, strings.Join(l.said(), "\n"))
	}
	text, err := json.Marshal(got)
	if err != nil {
		l.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(text, &out); err != nil {
		l.Fatal(err)
	}
	return out
}

func (l *wholeLife) entry(id string) map[string]any {
	l.Helper()
	list, _ := l.call("state", "null")["devices"].([]any)
	for _, d := range list {
		if e := d.(map[string]any); e["id"] == id {
			return e
		}
	}
	return map[string]any{}
}

func (l *wholeLife) until(what string, is func() bool) {
	l.Helper()
	for end := time.Now().Add(lifeWait); !is(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			l.Fatalf("still not: %s\n%s", what, strings.Join(l.said(), "\n"))
		}
	}
}

func (l *wholeLife) isConnected(id string) func() bool {
	return func() bool { return l.entry(id)["connected"] == true }
}

func (l *wholeLife) lit(name string) (times int, color string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range l.lines {
		if m := sentRow.FindStringSubmatch(line); m != nil && m[1] == name {
			times, color = times+1, m[2]
		}
	}
	return times, color
}

func (l *wholeLife) isLit(what, name, color string, before int) {
	l.Helper()
	l.until(fmt.Sprintf("%s: %s is %s", what, name, color), func() bool {
		times, now := l.lit(name)
		return times > before && now == color
	})
	time.Sleep(oneSecondOfLog)
}

func (l *wholeLife) saves(id, zone, profile, color string) {
	l.Helper()
	args := fmt.Sprintf(`{"device":%q,"profile":%q,"lighting":{%s}}`, id, profile, zonesOf(id, zone, color))
	if out := l.call("saveUnitLighting", args); out["ok"] != true {
		l.Fatalf("saving %s for %s: %v", color, id, out)
	}
}

func zonesOf(id, lit, color string) string {
	zones := []string{"keys"}
	if id == toyMouse {
		zones = []string{"logo", "wheel", "strip"}
	}
	var out []string
	for _, z := range zones {
		look := `{"effect":"off"}`
		if z == lit {
			look = fmt.Sprintf(`{"effect":"color","colors":[%q],"brightness":100}`, color)
		}
		out = append(out, fmt.Sprintf("%q:%s", z, look))
	}
	return strings.Join(out, ",")
}

func (l *wholeLife) happens(what string) {
	l.Helper()
	f, err := os.OpenFile(l.file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		l.Fatal(err)
	}
	_, err = f.WriteString(what + "\r\n")
	if closed := f.Close(); err != nil || closed != nil {
		l.Fatal(err, closed)
	}
	time.Sleep(200 * time.Millisecond)
	l.c.guests.PluggedChanged()
}

func (l *wholeLife) programs() (pids []uint32) {
	l.Helper()
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		l.Fatal(err)
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ParentProcessID == windows.GetCurrentProcessId() && windows.UTF16ToString(e.ExeFile[:]) == newSecond {
			pids = append(pids, e.ProcessID)
		}
	}
	return pids
}

func (l *wholeLife) kills() {
	l.Helper()
	pids := l.programs()
	if len(pids) != 1 {
		l.Fatalf("the programs of this test are %v", pids)
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pids[0])
	if err != nil {
		l.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if err := windows.TerminateProcess(h, 9); err != nil {
		l.Fatal(err)
	}
}

func beginLife(t *testing.T) *wholeLife {
	t.Helper()
	path := os.Getenv(pretendEnv)
	if path == "" {
		t.Skipf("%s has no path", pretendEnv)
	}
	if !strings.HasPrefix(filepath.Base(path), "pretend") {
		t.Fatalf("%s isn't the pretend program, and another one opens the devices of this PC", path)
	}
	program := read(t, path)
	useSettings(t)
	beCommander(t, newTag, "0.6.0:"+sumOf(program))
	g, end := newPretendGithub(t.Logf)
	t.Cleanup(end)
	g.files[newSecond] = program

	l := &wholeLife{T: t, dir: t.TempDir(), running: map[string]bool{}}
	l.exe, l.file = filepath.Join(l.dir, "commander.exe"), filepath.Join(l.dir, "follow.txt")
	if err := os.MkdirAll(filepath.Join(l.dir, "profiles"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(l.dir, "profiles", "desktop.toml"), "[devices]\nkb7 = 0\n")
	write(t, filepath.Join(l.dir, "profiles", "sc.toml"), "name = \"SC\"\nprogram = \"sc.exe\"\n")
	reg, err := module.NewRegistry(nil, module.Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &commanderRun{exe: l.exe, dir: l.dir, logf: l.logf, reg: reg, upd: &updater{}, updCtx: t.Context()}
	l.c = c
	c.second = newSecondFile(l.exe, g.client, c.upd, l.logf)
	o := guestOptions(c.second, l.dir, reg, func() { c.svc.ModulesChanged() }, l.logf)
	o.Args = []string{"keyboard", "mouse", "read_only_mouse", "--follow", l.file}
	o.Plugged = func([]uint16) ([]device.Plugged, error) {
		return []device.Plugged{{Vendor: 0x1532, Product: 0xff02}}, nil
	}
	c.guests = guestdevices.New(o)
	c.svc = control.New(control.Deps{
		Dir: l.dir, Version: version, Modules: reg, Logf: l.logf, Stopping: c.updCtx, Load: layout.Load,
		Autostart: func() (bool, error) { return false, nil }, CheckUpdates: func() (bool, error) { return false, nil },
		Theme: func() (string, error) { return "", nil }, Offered: func() (string, string, bool) { return "", "", false },
		DefaultsInfo: func() (defaults.Info, bool, error) { return defaults.Info{}, false, nil },
		MissingFile:  c.guests.Missing, FetchFile: fetchFor(c.updCtx, c.second.Fetch, c.guests.FileIsThere, l.logf),
	})
	t.Cleanup(c.svc.Close)
	sw := gameswitch.New(gameswitch.LeadNone)
	reg.Start(context.Background(), func(in module.Info) module.Host {
		return module.Host{Dir: l.dir, Logf: l.logf, Switch: sw, Report: func(st any) { c.svc.SetModuleState(in.ID, st) },
			Running: func([]string) (map[string]bool, error) {
				l.mu.Lock()
				defer l.mu.Unlock()
				return maps.Clone(l.running), nil
			}}
	})
	reg.OnSwitch(func() { c.guests.Switched(); c.svc.ModulesChanged() })
	c.svc.SetState(supervisor.State{Phase: supervisor.Running})
	t.Cleanup(func() { guestdevices.StopTogether(reg.Stop, l.c.stopGuests, l.c.guests.IsRunning()) })
	c.guests.Begin()
	return l
}

func TestAWholeLifeWithTheCallsOfTheWindow(t *testing.T) {
	l := beginLife(t)
	l.until("the file is missing", func() bool { return l.c.guests.Missing() == newSecond })
	if out := l.call("fetchFile", "null"); out["ok"] != true {
		t.Fatalf("fetched: %v", out)
	}
	for _, id := range []string{toyKeyboard, toyMouse, toyReader} {
		l.until(id+" is connected", l.isConnected(id))
	}
	units := l.call("state", "null")["units"].(map[string]any)
	if page := units[toyKeyboard].(map[string]any); page["kind"] != "keyboard" || page["readOnly"] != nil || len(page["zones"].([]any)) != 1 {
		t.Errorf("the page of the keyboard: %v", page)
	}
	if page := units[toyReader].(map[string]any); page["readOnly"] != true || page["firmware"] != "1.2" {
		t.Errorf("the page of the mouse that only reads: %v", page)
	}

	l.saves(toyKeyboard, "keys", "desktop", "#FF8800")
	l.isLit("saved", "keyboard", "ff 88 00", 0)
	l.saves(toyMouse, "logo", "desktop", "#00FF11")
	l.isLit("saved", "mouse", "00 ff 11", 0)
	l.saves(toyKeyboard, "keys", scProfileFile, "#0000FF")
	time.Sleep(1500 * time.Millisecond)
	if _, color := l.lit("keyboard"); color != "ff 88 00" {
		t.Errorf("the color of another game profile is on the keyboard: %s", color)
	}
	mice, _ := l.lit("mouse")
	l.plays(true)
	l.isLit("the game starts", "keyboard", "00 00 ff", 0)
	l.plays(false)
	l.isLit("the game ends", "keyboard", "ff 88 00", 0)

	l.happens("maker_software_starts")
	l.until("Synapse holds it", func() bool { return l.entry(toyKeyboard)["held"] == true })
	want := []any{"Razer Synapse is controlling the Toy Keyboard.", "Close Razer Synapse to use the Toy Keyboard in Commander."}
	if lines, _ := l.entry(toyKeyboard)["heldLines"].([]any); !slices.Equal(lines, want) {
		t.Errorf("%q", lines)
	}
	args := fmt.Sprintf(`{"device":%q,"profile":"desktop","lighting":{%s}}`, toyKeyboard, zonesOf(toyKeyboard, "keys", "#123456"))
	if out := l.call("saveUnitLighting", args); out["ok"] != false || out["refused"] != "held" {
		t.Errorf("saved while it is held: %v", out)
	}
	times, _ := l.lit("keyboard")
	l.happens("maker_software_ends")
	l.until("Synapse is gone", l.isConnected(toyKeyboard))
	l.isLit("Synapse is gone", "keyboard", "ff 88 00", times)
	if now, _ := l.lit("mouse"); now < mice {
		t.Errorf("%d frames for the mouse, after %d", now, mice)
	}

	l.happens("unplugged keyboard")
	l.until("unplugged", func() bool { return l.entry(toyKeyboard)["status"] == "not connected" })
	if !l.isConnected(toyMouse)() {
		t.Error("the mouse went with it")
	}
	times, _ = l.lit("keyboard")
	l.happens("plugged_in keyboard")
	l.until("plugged in again", l.isConnected(toyKeyboard))
	l.isLit("plugged in again", "keyboard", "ff 88 00", times)

	times, _ = l.lit("keyboard")
	l.kills()
	l.until("the page hears of it", func() bool { return !l.isConnected(toyKeyboard)() })
	l.until("the next one runs", l.isConnected(toyKeyboard))
	l.isLit("after the kill", "keyboard", "ff 88 00", times)

	began := time.Now()
	l.c.guests.Sleep()
	if took := time.Since(began); took > 1600*time.Millisecond {
		t.Errorf("going to sleep took %v", took)
	}
	l.until("asleep", func() bool { return !l.isConnected(toyKeyboard)() })
	times, _ = l.lit("keyboard")
	l.c.guests.Wake()
	l.until("awake", l.isConnected(toyKeyboard))
	l.isLit("awake", "keyboard", "ff 88 00", times)

	l.call("setDevice", `{"id":"`+toyMouse+`","on":false}`)
	l.saves(toyKeyboard, "keys", "desktop", "#808080")
	l.isLit("while the mouse is off", "keyboard", "80 80 80", 0)
	l.call("setDevice", `{"id":"`+toyMouse+`","on":true}`)
	l.until("on again", l.isConnected(toyMouse))

	began = time.Now()
	if !guestdevices.StopTogether(l.c.reg.Stop, l.c.stopGuests, l.c.guests.IsRunning()) {
		t.Error("not everything stopped")
	}
	if took, left := time.Since(began), l.programs(); took > 2*time.Second || len(left) != 0 {
		t.Errorf("it took %v, and %v are left", took, left)
	}
}

func (l *wholeLife) plays(on bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running["sc.exe"] = on
}
