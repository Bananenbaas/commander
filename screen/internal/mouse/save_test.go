// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// hashScrollOnBack is the SHA-256 of sector 1 after the write made on
// 2026-11-30: Scroll Lock on Back.
const hashScrollOnBack = "6b868c14f3a9aaed93e07c1b533e53723995cdb437327b2a7d34678656df86e9"

var scrollLock = g703.Binding{Kind: g703.KindKey, Usage: 0x47}

// The functions of the onboard profiles feature that change the mouse, and
// the read.
const (
	fnSetMode = 1
	fnSelect  = 3
	fnRead    = 5
	fnStart   = 6
	fnData    = 7
	fnEnd     = 8
)

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// editOf is the edit of what r shows, changing nothing.
func editOf(t *testing.T, r mouse.Reading) mouse.Edit {
	t.Helper()
	if r.Profile == nil {
		t.Fatalf("no profile in %+v", r)
	}
	e := mouse.Edit{
		Sector:      r.Sector,
		Base:        bytes.Clone(r.Base),
		RateMillis:  r.Profile.RateMillis(),
		DPI:         r.Profile.DPI(),
		DefaultStep: r.Profile.DefaultStep(),
	}
	for i := range g703.Buttons {
		e.Buttons[i] = r.Profile.Button(i)
	}
	return e
}

// readEdit reads the mouse and returns the edit of what it shows.
func readEdit(t *testing.T, o *mouse.Owner) mouse.Edit {
	t.Helper()
	r, err := o.Read()
	if err != nil {
		t.Fatal(err)
	}
	return editOf(t, r)
}

// count returns how many of rs have the function.
func count(rs []hidpp.Request, fn byte) int {
	n := 0
	for _, r := range rs {
		if r.Feature == hidpp.FeatureOnboardProfiles && r.Function == fn {
			n++
		}
	}
	return n
}

func TestSaveSequence(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock

	onboard := onboardIndex(fm)
	tomlAtStart, starts := false, 0
	openWith(o, fm, func(req []byte) {
		if req[2] == onboard && req[3]>>4 == fnStart {
			starts++
			_, err := os.Stat(filepath.Join(mouse.DefaultsDir(o.Dir), "defaults.toml"))
			tomlAtStart = err == nil
		}
	})
	out, err := o.Save(e)
	if err != nil {
		t.Fatal(err)
	}
	if starts != 1 || !tomlAtStart {
		t.Fatalf("%d starts; defaults.toml there at the start: %v", starts, tomlAtStart)
	}

	w := fm.Writes()
	if len(w) != 19 {
		t.Fatalf("%d write requests, want 19", len(w))
	}
	if w[0].Function != fnStart || !bytes.Equal(w[0].Params[:6], []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0xff}) {
		t.Errorf("start %d % x", w[0].Function, w[0].Params)
	}
	for i := 1; i <= 16; i++ {
		if w[i].Function != fnData {
			t.Errorf("request %d is function %d, want data", i, w[i].Function)
		}
	}
	if w[17].Function != fnEnd || w[18].Function != fnSelect || w[18].Params[0] != 0x00 || w[18].Params[1] != 0x01 {
		t.Errorf("end %d, select %d % x", w[17].Function, w[18].Function, w[18].Params[:2])
	}

	// Between the end and the select: the sixteen reads of the read back.
	rs := fm.Requests()
	end := -1
	for i, r := range rs {
		if r.Feature == hidpp.FeatureOnboardProfiles && r.Function == fnEnd {
			end = i
		}
	}
	for i := 1; i <= 16; i++ {
		r := rs[end+i]
		if r.Feature != hidpp.FeatureOnboardProfiles || r.Function != fnRead || r.Params[1] != 0x01 {
			t.Fatalf("request %d after the end is %04x/%d % x, want a read of sector 1", i, r.Feature, r.Function, r.Params)
		}
	}
	if r := rs[end+17]; r.Feature != hidpp.FeatureOnboardProfiles || r.Function != fnSelect {
		t.Fatalf("after the read back: %04x/%d", r.Feature, r.Function)
	}

	if got := sum(fm.Sectors[1]); got != hashScrollOnBack {
		t.Errorf("sector 1 is %s, want %s", got, hashScrollOnBack)
	}
	if !out.Written || !out.DefaultsSaved {
		t.Errorf("written %v, defaults saved %v", out.Written, out.DefaultsSaved)
	}
	if p := out.Reading.Profile; p == nil || !p.Button(g703.ButtonBack).Same(scrollLock) {
		t.Errorf("the reading after the save: %+v", out.Reading)
	}
	if !out.Reading.Defaults {
		t.Error("the reading after the save has no defaults")
	}
	allClosed(t, fm)
}

func TestSaveKeepsTheDefaultsOfBefore(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	if _, err := o.Save(e); err != nil {
		t.Fatal(err)
	}
	s, info, err := mouse.LoadDefaults(o.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(s.Directory, file(t, "sector-0000.bin")) || len(s.Sectors) != 1 ||
		!bytes.Equal(s.Sectors[1], file(t, "sector-0001.bin")) {
		t.Fatal("the defaults are not the mouse as it was before the write")
	}
	if info.Source != mouse.SourceMouse || info.Version != "test" {
		t.Errorf("info %+v", info)
	}

	before := folder(t, mouse.DefaultsDir(o.Dir))
	e = readEdit(t, o)
	e.Buttons[g703.ButtonForward] = g703.Binding{Kind: g703.KindNone}
	out, err := o.Save(e)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Written || out.DefaultsSaved {
		t.Errorf("second save: written %v, defaults saved %v", out.Written, out.DefaultsSaved)
	}
	if after := folder(t, mouse.DefaultsDir(o.Dir)); !equalFolders(before, after) {
		t.Error("the second save changed the defaults")
	}
}

// folder reads every file of dir.
func folder(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, e := range es {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = b
	}
	return out
}

func equalFolders(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !bytes.Equal(v, b[k]) {
			return false
		}
	}
	return true
}

func TestSaveWithoutAChangeWritesNothing(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	out, err := o.Save(readEdit(t, o))
	if err != nil {
		t.Fatal(err)
	}
	if out.Written || out.DefaultsSaved {
		t.Errorf("written %v, defaults saved %v", out.Written, out.DefaultsSaved)
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Fatalf("%d write requests", len(w))
	}
	if _, err := os.Stat(filepath.Join(o.Dir, "devices", "g703")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a defaults folder: %v", err)
	}
}

func TestSaveRefusals(t *testing.T) {
	type setup func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit)
	cases := []struct {
		name string
		set  setup
		want error
	}{
		{"off", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			fm.Off = true
		}, mouse.ErrNotFound},
		{"no receiver", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			o.Open = func() (*hidpp.Device, error) { return nil, hidpp.ErrNotFound }
		}, mouse.ErrNotFound},
		{"another device", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			fm.Name = "G502"
		}, mouse.ErrNotFound},
		{"mode 2", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			fm.Mode = hidpp.ModeHost
		}, mouse.ErrGHub},
		{"lghub running", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			o.Running = func(names []string) (map[string]bool, error) {
				return map[string]bool{"lghub.exe": true}, nil
			}
			o.Open = func() (*hidpp.Device, error) { t.Error("the mouse was opened"); return fm.Device(), nil }
		}, mouse.ErrGHub},
		{"no process list", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			o.Running = func([]string) (map[string]bool, error) { return nil, errors.New("no list") }
		}, mouse.ErrGHub},
		{"the sector changed", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			fm.Sectors[1] = withSector(fm.Sectors[1], 44, 0x80, 0x01, 0x00, 0x10)
		}, mouse.ErrChanged},
		{"a base with a bad CRC", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			fm.Sectors[1][100] ^= 0x01
			e.Base = bytes.Clone(fm.Sectors[1])
		}, mouse.ErrUnreadable},
		{"a sector not enabled", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			fm.Sectors[0x0101] = bytes.Clone(fm.Sectors[1])
			e.Sector = 0x0101
		}, mouse.ErrChanged},
		{"the directory", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.Sector = 0
		}, mouse.ErrChanged},
		{"Left click to Back", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.Buttons[g703.ButtonLeft] = g703.Binding{Kind: g703.KindMouse, Button: g703.MouseBack}
		}, g703.ErrFixed},
		{"Right click to nothing", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.Buttons[g703.ButtonRight] = g703.Binding{Kind: g703.KindNone}
		}, g703.ErrFixed},
		{"a binding the mouse cannot hold", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.Buttons[g703.ButtonWheel] = g703.Binding{Kind: g703.KindKey}
		}, g703.ErrBinding},
		{"a DPI step off the step", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.DPI[0] = 425
		}, mouse.ErrNotOffered},
		{"a DPI step above the range", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.DPI[3] = 25650
		}, mouse.ErrNotOffered},
		{"a DPI step added off the step", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.DPI[4] = 6401
		}, mouse.ErrNotOffered},
		{"a DPI step while the choices cannot be read", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			delete(fm.Canned[hidpp.FeatureAdjustableDPI], 1)
			e.DPI[0] = 450
		}, mouse.ErrNotOffered},
		{"a gap in the DPI steps", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.DPI[2] = 0
		}, mouse.ErrNotOffered},
		{"a rate not offered", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.RateMillis = 3
		}, mouse.ErrNotOffered},
		{"a rate of 0", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.RateMillis = 0
		}, mouse.ErrNotOffered},
		{"a rate while the rates cannot be read", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			fm.Features = slices.DeleteFunc(fm.Features, func(id uint16) bool { return id == hidpp.FeatureReportRate })
			e.RateMillis = 2
		}, mouse.ErrNotOffered},
		{"a default step that is empty", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.DefaultStep = 4
		}, mouse.ErrNotOffered},
		{"a base of 100 bytes", func(t *testing.T, fm *hidpp.FakeMouse, o *mouse.Owner, e *mouse.Edit) {
			e.Base = e.Base[:100]
		}, g703.ErrSize},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fm := measured(t)
			o := mousetest.Owner(t, fm)
			e := readEdit(t, o)
			e.Buttons[g703.ButtonBack] = scrollLock
			c.set(t, fm, o, &e)
			_, err := o.Save(e)
			if !errors.Is(err, c.want) {
				t.Fatalf("%v, want %v", err, c.want)
			}
			if w := fm.Writes(); len(w) != 0 {
				t.Fatalf("%d write requests", len(w))
			}
			if _, err := os.Stat(mouse.DefaultsDir(o.Dir)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("defaults were saved for a refused save")
			}
			allClosed(t, fm)
		})
	}
}

func TestSaveWritesNothingWhenTheDefaultsCannotBeSaved(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	o.Dir = filepath.Join(t.TempDir(), "a file")
	if err := os.WriteFile(o.Dir, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	_, err := o.Save(e)
	if err == nil || !strings.Contains(err.Error(), "the default settings could not be saved") || !strings.Contains(err.Error(), "nothing was written") {
		t.Fatalf("error %v", err)
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Fatalf("%d write requests", len(w))
	}
	if !bytes.Equal(fm.Sectors[1], file(t, "sector-0001.bin")) {
		t.Fatal("the sector changed")
	}
}

func TestSaveReadBackDiffers(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	n := 0
	fm.Stored = func(sector uint16, data []byte) []byte {
		n++
		if n == 1 {
			data[100] ^= 0x01
		}
		return data
	}
	lines := logs(o)
	out, err := o.Save(e)
	if !errors.Is(err, mouse.ErrReadBack) || !strings.Contains(err.Error(), "what it held before was written back") {
		t.Fatalf("error %v", err)
	}
	w := fm.Writes()
	if len(w) != 2*18+1 || count(w, fnStart) != 2 || count(w, fnSelect) != 1 || w[len(w)-1].Function != fnSelect {
		t.Fatalf("%d write requests, %d starts, %d selects", len(w), count(w, fnStart), count(w, fnSelect))
	}
	if !bytes.Equal(fm.Sectors[1], e.Base) {
		t.Fatal("the mouse does not hold the base again")
	}
	if !out.Reading.Found || !bytes.Equal(out.Reading.Base, e.Base) {
		t.Error("no fresh reading after the failure")
	}
	if !hasLine(lines(), "mouse: sector 0001: the read back differs; what it held before was written back") {
		t.Errorf("log %q", lines())
	}
}

func hasLine(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}

func TestSaveReadBackDiffersTwice(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	fm.Stored = func(sector uint16, data []byte) []byte {
		data[100] ^= 0x01
		return data
	}
	_, err := o.Save(e)
	if !errors.Is(err, mouse.ErrReadBack) || !strings.Contains(err.Error(), "writing back what it held before failed too") {
		t.Fatalf("error %v", err)
	}
	if w := fm.Writes(); count(w, fnStart) != 2 || count(w, fnEnd) != 2 {
		t.Fatalf("%d starts, %d ends; want two write sequences", count(w, fnStart), count(w, fnEnd))
	}
}

func TestSaveWriteCallFails(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	onboard := onboardIndex(fm)
	data := 0
	openWith(o, fm, func(req []byte) {
		if req[2] == onboard && req[3]>>4 == fnData {
			data++
			if data == 5 {
				fm.Fail = map[int]byte{len(fm.Requests()): 0x05}
			}
		}
	})
	_, err := o.Save(e)
	if !errors.Is(err, mouse.ErrReadBack) || !strings.Contains(err.Error(), "what it held before was written back") {
		t.Fatalf("error %v", err)
	}
	w := fm.Writes()
	if count(w, fnStart) != 2 || count(w, fnEnd) != 1 || count(w, fnSelect) != 1 {
		t.Fatalf("%d starts, %d ends, %d selects", count(w, fnStart), count(w, fnEnd), count(w, fnSelect))
	}
	if !bytes.Equal(fm.Sectors[1], e.Base) {
		t.Fatal("the mouse does not hold the base")
	}
}

func TestSaveLogsNoBinding(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	lines := logs(o)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	if _, err := o.Save(e); err != nil {
		t.Fatal(err)
	}
	ls := lines()
	if len(ls) == 0 {
		t.Fatal("no log lines")
	}
	for _, l := range ls {
		if strings.Contains(l, "47") || strings.Contains(l, "ScrollLock") || strings.Contains(l, "Scroll") {
			t.Errorf("log line with the binding: %q", l)
		}
	}
	for _, want := range []string{"mouse: mouse defaults saved (1 sectors)", "mouse: sector 0001 written and read back"} {
		if !hasLine(ls, want) {
			t.Errorf("no line %q in %q", want, ls)
		}
	}
}

// savePointer saves an edit of the measured mouse made by change, and
// returns the sector before and after.
func savePointer(t *testing.T, change func(e *mouse.Edit)) (before, after []byte, out mouse.Outcome) {
	t.Helper()
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	change(&e)
	out, err := o.Save(e)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Written {
		t.Fatal("nothing written")
	}
	if !bytes.Equal(out.Reading.Base, fm.Sectors[1]) {
		t.Fatal("the reading after the save is not what the mouse holds")
	}
	onlyAllowed(t, fm)
	return file(t, "sector-0001.bin"), fm.Sectors[1], out
}

// onlyAt fails when before and after differ outside the offsets given.
func onlyAt(t *testing.T, before, after []byte, offsets ...int) {
	t.Helper()
	for i := range before {
		if before[i] != after[i] && !slices.Contains(offsets, i) {
			t.Errorf("byte %d changed: %02x to %02x", i, before[i], after[i])
		}
	}
}

func TestSaveADPIStep(t *testing.T) {
	before, after, out := savePointer(t, func(e *mouse.Edit) { e.DPI[0] = 450 })
	if after[3] != 0xc2 || after[4] != 0x01 {
		t.Fatalf("bytes 3 and 4: % x, want c2 01 (450, little endian)", after[3:5])
	}
	onlyAt(t, before, after, 3, 4, 253, 254)
	if err := g703.Check(after); err != nil {
		t.Fatal(err)
	}
	if got := out.Reading.Profile.DPI(); got != [g703.DPISteps]uint16{450, 800, 1600, 3200} {
		t.Errorf("DPI read back %v", got)
	}
}

func TestSaveRefusesADPIOffTheStep(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.DPI[0] = 475
	_, err := o.Save(e)
	if !errors.Is(err, mouse.ErrNotOffered) || !strings.Contains(err.Error(), "475") {
		t.Fatalf("error %v", err)
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Fatalf("%d write requests", len(w))
	}
}

func TestSaveARate(t *testing.T) {
	before, after, out := savePointer(t, func(e *mouse.Edit) { e.RateMillis = 2 })
	if after[0] != 0x02 {
		t.Fatalf("byte 0 is %02x, want 02 (500 Hz)", after[0])
	}
	onlyAt(t, before, after, 0, 253, 254)
	if out.Reading.Profile.RateMillis() != 2 {
		t.Error("the rate read back is not 2 ms")
	}
}

func TestSaveRefusesARateNotOffered(t *testing.T) {
	for _, ms := range []byte{3, 5, 9, 0} {
		fm := measured(t)
		o := mousetest.Owner(t, fm)
		e := readEdit(t, o)
		e.RateMillis = ms
		if _, err := o.Save(e); !errors.Is(err, mouse.ErrNotOffered) {
			t.Fatalf("%d ms: error %v", ms, err)
		}
		if w := fm.Writes(); len(w) != 0 {
			t.Fatalf("%d ms: %d write requests", ms, len(w))
		}
	}
}

func TestSaveRemovesAStep(t *testing.T) {
	before, after, out := savePointer(t, func(e *mouse.Edit) {
		e.DPI[3] = 0
	})
	onlyAt(t, before, after, 9, 10, 253, 254)
	if got := out.Reading.Profile.DPI(); got != [g703.DPISteps]uint16{400, 800, 1600} {
		t.Errorf("DPI read back %v", got)
	}

	// The default step removed with its step: the new default is taken.
	_, _, out = savePointer(t, func(e *mouse.Edit) {
		e.DPI = [g703.DPISteps]uint16{400}
		e.DefaultStep = 0
	})
	if p := out.Reading.Profile; p.DPI() != [g703.DPISteps]uint16{400} || p.DefaultStep() != 0 {
		t.Errorf("DPI %v, default %d", p.DPI(), p.DefaultStep())
	}
}

func TestSaveAddsAStep(t *testing.T) {
	before, after, out := savePointer(t, func(e *mouse.Edit) {
		e.DPI[4] = 25600
		e.DefaultStep = 4
	})
	onlyAt(t, before, after, 1, 11, 12, 253, 254)
	if p := out.Reading.Profile; p.DPI()[4] != 25600 || p.DefaultStep() != 4 {
		t.Errorf("DPI %v, default %d", p.DPI(), p.DefaultStep())
	}
}
