// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

const (
	lineNotReloaded = "mouse: the profile was not loaded again, the mode was not changed"
	lineHostMode    = "mouse: the mouse may be left in host mode"
)

func saveButton(t *testing.T, o *mouse.Owner) mouse.Outcome {
	t.Helper()
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	out, err := o.Save(e)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Written {
		t.Fatal("nothing written")
	}
	return out
}

func onboardAt(fm *hidpp.FakeMouse, fn byte) []int {
	var at []int
	for i, r := range fm.Requests() {
		if r.Feature == hidpp.FeatureOnboardProfiles && r.Function == fn {
			at = append(at, i)
		}
	}
	return at
}

func hasPrefix(lines []string, prefix string) bool {
	return slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, prefix) })
}

func TestSaveReloadsAfterTheSelect(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	lines := logs(o)
	out := saveButton(t, o)
	if got := fm.ModesSet(); !bytes.Equal(got, []byte{hidpp.ModeHost, hidpp.ModeOnboard}) {
		t.Fatalf("modes set % x, want 02 then 01", got)
	}
	sel, set := onboardAt(fm, fnSelect), onboardAt(fm, fnSetMode)
	if len(sel) != 1 || len(set) != 2 || set[0] != sel[0]+1 || set[1] != sel[0]+2 {
		t.Fatalf("the select at %v, the mode set at %v", sel, set)
	}
	modes := onboardAt(fm, 2)
	if last := modes[len(modes)-1]; last < set[1] || slices.ContainsFunc(modes, func(i int) bool { return i > sel[0] && i < set[1] }) {
		t.Errorf("the mode read at %v, the reload at %v", modes, set)
	}
	if !out.Reading.Found || out.Reading.Mode != hidpp.ModeOnboard || out.Reading.GHub || out.Reading.Profile == nil {
		t.Errorf("the reading after the save: %+v", out.Reading)
	}
	if hasPrefix(lines(), lineNotReloaded) || hasPrefix(lines(), lineHostMode) {
		t.Errorf("a failed reload in %q", lines())
	}
	onlyAllowed(t, fm)
	allClosed(t, fm)
}

func TestSaveWithoutAChangeDoesNotReload(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	if _, err := o.Save(readEdit(t, o)); err != nil {
		t.Fatal(err)
	}
	if sel, set := onboardAt(fm, fnSelect), onboardAt(fm, fnSetMode); len(sel) != 0 || len(set) != 0 {
		t.Errorf("the select at %v, the mode set at %v", sel, set)
	}
	onlyAllowed(t, fm)
}

func TestNoReloadOutsideOnboardMode(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	saveMeasured(t, o)
	fm.Mode = hidpp.ModeHost
	if _, err := o.Save(e); err == nil {
		t.Error("a save in host mode")
	}
	if _, err := o.RestoreDefaults(); err == nil {
		t.Error("a restore in host mode")
	}
	if set := onboardAt(fm, fnSetMode); len(set) != 0 || fm.Mode != hidpp.ModeHost {
		t.Errorf("the mode set at %v, mode %02x", set, fm.Mode)
	}
}

func TestRestoreReloads(t *testing.T) {
	for name, change := range map[string]bool{"after a change": true, "without a change": false} {
		fm := measured(t)
		o := mousetest.Owner(t, fm)
		if change {
			saveButton(t, o)
		} else {
			saveMeasured(t, o)
		}
		before := len(fm.ModesSet())
		res, err := o.RestoreDefaults()
		if err != nil {
			t.Fatal(err)
		}
		if got := fm.ModesSet()[before:]; !bytes.Equal(got, []byte{hidpp.ModeHost, hidpp.ModeOnboard}) {
			t.Errorf("%s: modes set % x, want 02 then 01", name, got)
		}
		if (len(res.Written) == 1) != change {
			t.Errorf("%s: sectors %v written", name, res.Written)
		}
		if res.Reading.Mode != hidpp.ModeOnboard || res.Reading.Profile == nil {
			t.Errorf("%s: the reading after the restore: %+v", name, res.Reading)
		}
		onlyAllowed(t, fm)
	}
}

func TestSaveReadBackDiffersReloads(t *testing.T) {
	fm := measured(t)
	held := bytes.Clone(fm.Sectors[1])
	writes := 0
	fm.Stored = func(sector uint16, data []byte) []byte {
		writes++
		if writes == 1 {
			data[100] ^= 0xff
		}
		return data
	}
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	if _, err := o.Save(e); err == nil {
		t.Fatal("no error")
	}
	if !bytes.Equal(fm.Sectors[1], held) {
		t.Fatal("what the mouse held was not written back")
	}
	if got := fm.ModesSet(); !bytes.Equal(got, []byte{hidpp.ModeHost, hidpp.ModeOnboard}) {
		t.Errorf("modes set % x, want 02 then 01", got)
	}
	onlyAllowed(t, fm)
}

func TestAFailedReloadDoesNotFailTheSave(t *testing.T) {
	fm := measured(t)
	saveButton(t, mousetest.Owner(t, fm))
	first := onboardAt(fm, fnSetMode)[0]

	for name, c := range map[string]struct {
		fail     []int
		requests int
		mode     byte
		line     string
	}{
		"host mode refused":        {[]int{0}, 1, hidpp.ModeOnboard, lineNotReloaded},
		"the way back fails once":  {[]int{1}, 3, hidpp.ModeOnboard, ""},
		"the way back fails twice": {[]int{1, 2}, 3, hidpp.ModeHost, lineHostMode},
	} {
		fm := measured(t)
		fm.Fail = map[int]byte{}
		for _, n := range c.fail {
			fm.Fail[first+n] = 4
		}
		o := mousetest.Owner(t, fm)
		lines := logs(o)
		e := readEdit(t, o)
		e.Buttons[g703.ButtonBack] = scrollLock
		out, err := o.Save(e)
		if err != nil || !out.Written {
			t.Fatalf("%s: %+v, %v", name, out, err)
		}
		if got := sum(fm.Sectors[1]); got != hashScrollOnBack {
			t.Errorf("%s: sector 1 is %s, want %s", name, got, hashScrollOnBack)
		}
		if n := len(onboardAt(fm, fnSetMode)); n != c.requests {
			t.Errorf("%s: the mode was set %d times, want %d", name, n, c.requests)
		}
		r := out.Reading
		if fm.Mode != c.mode || !r.Found || r.Mode != c.mode || r.GHub != (c.mode == hidpp.ModeHost) {
			t.Errorf("%s: the mouse in mode %02x, the reading %+v", name, fm.Mode, r)
		}
		if r.Profile == nil || sum(r.Base) != hashScrollOnBack {
			t.Errorf("%s: the reading does not show what was saved", name)
		}
		for _, l := range []string{lineNotReloaded, lineHostMode} {
			if hasPrefix(lines(), l) != (l == c.line) {
				t.Errorf("%s: the line %q in %q", name, l, lines())
			}
		}
		allClosed(t, fm)
	}
}

func TestReloadStopsWhenTheMouseIsGone(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	lines := logs(o)
	e := readEdit(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	ix := onboardIndex(fm)
	openWith(o, fm, func(req []byte) {
		if req[2] == ix && req[3]>>4 == fnSetMode {
			fm.Silent = true
		}
	})
	out, err := o.Save(e)
	if err != nil || !out.Written {
		t.Fatalf("%+v, %v", out, err)
	}
	if out.Reading.Found {
		t.Errorf("a reading of a mouse that is gone: %+v", out.Reading)
	}
	if n := len(onboardAt(fm, fnSetMode)); n != 1 {
		t.Errorf("the mode was set %d times, want 1", n)
	}
	if !hasPrefix(lines(), lineHostMode) {
		t.Errorf("no line %q in %q", lineHostMode, lines())
	}
	allClosed(t, fm)
}
