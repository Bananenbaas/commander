// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

var (
	kb7Product = module.DeviceName{Name: "KB7"}
	myBoard    = module.DeviceName{Name: "My board", Given: true}
)

func TestBalloonTitlesAndTexts(t *testing.T) {
	for _, c := range []struct {
		what    string
		got     func(module.DeviceName) string
		product string
		given   string
	}{
		{"failedTitle", failedTitle, "KB7 error", "My board error"},
		{"unplugTitle", unplugTitle, "Unplug the KB7 and plug it back in.", "Unplug My board and plug it back in."},
		{"replugTitle", replugTitle, "KB7 not responding", "My board not responding"},
		{"replugText", replugText,
			"Close the menu on the KB7's screen. If that doesn't help, unplug the KB7 and plug it back in.",
			"Close the menu on My board's screen. If that doesn't help, unplug My board and plug it back in."},
		{"applyingTitle", applyingTitle, "Saving to the KB7", "Saving to My board"},
		{"savedTitle", savedTitle, "Saved to the KB7", "Saved to My board"},
		{"changedTitle", changedTitle, "KB7 changed", "My board changed"},
		{"changedText", func(n module.DeviceName) string { return changedText(n, "") },
			"The KB7 no longer has your Commander settings. Open Commander to choose what to do.",
			"My board no longer has your Commander settings. Open Commander to choose what to do."},
		{"changedText found", func(n module.DeviceName) string { return changedText(n, "found") },
			"The KB7 no longer has your Commander settings. Other software changed it, or it was reset. Open Commander to choose what to do.",
			"My board no longer has your Commander settings. Other software changed it, or it was reset. Open Commander to choose what to do."},
	} {
		if got := c.got(kb7Product); got != c.product {
			t.Errorf("%s with the product name = %q, want %q", c.what, got, c.product)
		}
		if got := c.got(myBoard); got != c.given {
			t.Errorf("%s with a given name = %q, want %q", c.what, got, c.given)
		}
	}
}

func TestBalloonsNameTheKB7(t *testing.T) {
	running := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}}
	for _, c := range []struct {
		what       string
		prev, next supervisor.State
		product    balloon
		given      balloon
	}{
		{"not responding", running,
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0, Waiting: run.WaitReplug}},
			balloon{"KB7 not responding", "Close the menu on the KB7's screen. If that doesn't help, unplug the KB7 and plug it back in."},
			balloon{"My board not responding", "Close the menu on My board's screen. If that doesn't help, unplug My board and plug it back in."}},
		{"saving", running,
			supervisor.State{Phase: supervisor.Applying, Run: run.Status{Profile: -1}},
			balloon{"Saving to the KB7", "Keep the keyboard plugged in. You can't type while Commander is sending pictures."},
			balloon{"Saving to My board", "Keep the keyboard plugged in. You can't type while Commander is sending pictures."}},
		{"saved", supervisor.State{Phase: supervisor.Applying, Run: run.Status{Profile: -1}},
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}, Note: "3 pictures sent."},
			balloon{"Saved to the KB7", "3 pictures sent."},
			balloon{"Saved to My board", "3 pictures sent."}},
		{"unplug", running,
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}, Err: "Upload stopped.", ErrUnplug: true},
			balloon{"Unplug the KB7 and plug it back in.", "Upload stopped."},
			balloon{"Unplug My board and plug it back in.", "Upload stopped."}},
		{"failed without a message", running,
			supervisor.State{Phase: supervisor.Failed, Run: run.Status{Profile: -1}},
			balloon{"KB7 error", "Commander is not using the KB7. " + failedAdvice},
			balloon{"My board error", "Commander is not using My board. " + failedAdvice}},
		{"changed", running,
			supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}, Changed: true},
			balloon{"KB7 changed", "The KB7 no longer has your Commander settings. Open Commander to choose what to do."},
			balloon{"My board changed", "My board no longer has your Commander settings. Open Commander to choose what to do."}},
	} {
		if got := balloonsFor(kb7Product, c.prev, c.next); !reflect.DeepEqual(got, []balloon{c.product}) {
			t.Errorf("%s with the product name = %q, want %q", c.what, got, []balloon{c.product})
		}
		if got := balloonsFor(myBoard, c.prev, c.next); !reflect.DeepEqual(got, []balloon{c.given}) {
			t.Errorf("%s with a given name = %q, want %q", c.what, got, []balloon{c.given})
		}
		if got := balloonsShown(myBoard, c.prev, c.next, true); !reflect.DeepEqual(got, []balloon{c.given}) {
			t.Errorf("%s shown with a given name = %q, want %q", c.what, got, []balloon{c.given})
		}
	}
}

func TestWithoutSavedGivenName(t *testing.T) {
	in := []balloon{
		{"Saving to My board", applyingText},
		{"Saved to My board", "3 pictures sent."},
		{"My board error", "Bad layout. " + failedAdvice},
	}
	want := []balloon{{"My board error", "Bad layout. " + failedAdvice}}
	if got := withoutSaved(myBoard, in); !reflect.DeepEqual(got, want) {
		t.Fatalf("withoutSaved = %v, want %v", got, want)
	}
}

type stubModule struct{ info module.Info }

func (m stubModule) Info() module.Info                                         { return m.info }
func (stubModule) Identify([]device.HIDCollection) []module.Model              { return nil }
func (stubModule) Start(context.Context, module.Host) (module.Instance, error) { return nil, nil }

func TestRenameShowsInTheNextText(t *testing.T) {
	reg, err := module.NewRegistry([]module.Module{
		stubModule{module.Info{ID: "kb7", Name: "KB7", Order: 1}},
		stubModule{module.Info{ID: "g703", Name: "G703", Order: 2}},
	}, module.Settings{}, func(module.Settings) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	running := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}}
	waiting := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0, Waiting: run.WaitReplug}}
	title := func() string { return balloonsFor(reg.DeviceName("kb7"), running, waiting)[0].title }
	saveItem := func() string { return saveLabel(reg.DeviceName("kb7")) }

	b, f := newTestBatteryTray("g703")
	b.name = func(id string) module.DeviceName { return reg.DeviceName(module.ID(id)) }
	reg.OnRename(b.renamed)
	b.attach(f)
	b.setLevels(levels(battery.Level{Percent: 95}, true))

	if got := title(); got != "KB7 not responding" {
		t.Fatalf("before the rename: %q", got)
	}
	if got := saveItem(); got != "Save to the KB7" {
		t.Fatalf("before the rename: %q", got)
	}
	if got := f.lastTip(); got != "Commander: Profile 1 · G703 95%" {
		t.Fatalf("before the rename: %q", got)
	}
	if got := f.seconds[len(f.seconds)-1].tip; got != "G703 battery: 95%" {
		t.Fatalf("before the rename: %q", got)
	}

	if err := reg.Rename("g703", "My mouse"); err != nil {
		t.Fatal(err)
	}
	if got := f.lastTip(); got != "Commander: Profile 1 · My mouse 95%" {
		t.Errorf("tooltip after the rename: %q", got)
	}
	if got := f.seconds[len(f.seconds)-1].tip; got != "My mouse battery: 95%" {
		t.Errorf("battery icon tooltip after the rename: %q", got)
	}
	if err := reg.Rename("kb7", "My board"); err != nil {
		t.Fatal(err)
	}
	if got := title(); got != "My board not responding" {
		t.Errorf("after the rename: %q", got)
	}
	if got := saveItem(); got != "Save to My board" {
		t.Errorf("after the rename: %q", got)
	}

	pushes := len(f.tips)
	if err := reg.Rename("g703", "My mouse"); err != nil {
		t.Fatal(err)
	}
	if err := reg.Rename("g703", strings.Repeat("x", 40)); err == nil {
		t.Fatal("a name of 40 characters was taken")
	}
	if len(f.tips) != pushes {
		t.Errorf("%d tooltips made for a rename that changed nothing", len(f.tips)-pushes)
	}

	if err := reg.Rename("g703", "G703"); err != nil {
		t.Fatal(err)
	}
	if got := f.lastTip(); got != "Commander: Profile 1 · G703 95%" {
		t.Errorf("tooltip after going back: %q", got)
	}
	if err := reg.Rename("kb7", "KB7"); err != nil {
		t.Fatal(err)
	}
	if got := title(); got != "KB7 not responding" {
		t.Errorf("after going back: %q", got)
	}
}

func TestBatteryNameOfAnUnknownId(t *testing.T) {
	reg, err := module.NewRegistry([]module.Module{stubModule{module.Info{ID: "g703", Name: "G703", Order: 1}}}, module.Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, f := newTestBatteryTray("m9")
	b.name = func(id string) module.DeviceName { return reg.DeviceName(module.ID(id)) }
	b.attach(f)
	b.setLevels([]battery.State{
		{ID: "m9", Name: "M9", Level: battery.Level{Percent: 40}, Seen: true},
		{ID: "g703", Name: "G703", Level: battery.Level{Percent: 95}, Seen: true},
	})
	if got := f.lastTip(); got != "Commander: Profile 1 · M9 40% · G703 95%" {
		t.Errorf("tooltip %q", got)
	}
	if got := f.seconds[len(f.seconds)-1].tip; got != "M9 battery: 40%" {
		t.Errorf("battery icon tooltip %q", got)
	}
}

func TestBatteryTrayTexts(t *testing.T) {
	for _, c := range []struct {
		name            module.DeviceName
		tip, icon, plus string
	}{
		{module.DeviceName{Name: "G703"}, "Commander: Profile 1 · G703 95%, charging", "G703 battery: 95%, charging", ""},
		{module.DeviceName{Name: "My mouse", Given: true}, "Commander: Profile 1 · My mouse 95%, charging", "My mouse battery: 95%, charging", ""},
	} {
		b, f := newTestBatteryTray("g703")
		b.name = func(string) module.DeviceName { return c.name }
		b.attach(f)
		b.setLevels(levels(battery.Level{Percent: 95, Charging: true}, true))
		if got := f.lastTip(); got != c.tip {
			t.Errorf("%q: tooltip %q, want %q", c.name.Name, got, c.tip)
		}
		if got := f.seconds[len(f.seconds)-1].tip; got != c.icon {
			t.Errorf("%q: icon tooltip %q, want %q", c.name.Name, got, c.icon)
		}
	}
}

func TestTipCutInsideAnEmoji(t *testing.T) {
	short := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "SC"}}
	for pad := 0; pad < 2; pad++ {
		name := strings.Repeat("x", pad) + strings.Repeat("\U0001F3AE", 60)
		part := " · " + name + " 95%"
		got := tipShown(short, kb7Product, false, part)
		if !utf8.ValidString(got) || strings.ContainsRune(got, 0xFFFD) || units(got) > maxTip || !strings.HasSuffix(got, "…") {
			t.Errorf("pad %d: tip of %d units: %q", pad, units(got), got)
		}
		if want := maxTip - pad; units(got) != want {
			t.Errorf("pad %d: tip of %d units, want %d", pad, units(got), want)
		}
	}
}

func TestTipWithLongNames(t *testing.T) {
	for _, name := range []string{
		strings.Repeat("M", 32),
		strings.Repeat("キ", 32),
		strings.Repeat("\U0001F3AE", 16),
	} {
		part := battery.TipPart([]battery.State{{ID: "g703", Name: name, Level: battery.Level{Percent: 95, Charging: true}}})
		if !strings.Contains(part, name+" 95%, charging") {
			t.Fatalf("part %q does not hold the name", part)
		}
		st := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: strings.Repeat("the configuration cannot be loaded ", 10)}}
		got := tipWith(st, kb7Product, part)
		if n := units(got); n != 127 {
			t.Errorf("%q: tip of %d units, want 127: %q", name, n, got)
		}
		if !strings.HasSuffix(got, "…"+part) {
			t.Errorf("%q: tip %q: want the status cut, then the whole battery part", name, got)
		}
		short := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "SC"}}
		if got := tipWith(short, kb7Product, part); got != "Commander: SC"+part {
			t.Errorf("%q: tip %q was cut without need", name, got)
		}
		long := strings.Repeat(name, 6)
		if got := tipShown(short, kb7Product, false, " · "+long+" 95%"); units(got) > maxTip || !strings.HasSuffix(got, "…") || !utf8.ValidString(got) {
			t.Errorf("%q: tip of %d units: %q", name, units(got), got)
		}
		if got := tipWith(st, kb7Product, part); !utf8.ValidString(got) {
			t.Errorf("%q: tip %q is not valid UTF-8", name, got)
		}
	}
}

func TestTrayTipNamesTheKB7(t *testing.T) {
	product, given := kb7Product, myBoard
	for _, c := range []struct {
		st             supervisor.State
		product, given string
	}{
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0, Waiting: "keyboard"}}, "Commander: KB7 not connected", "Commander: My board not connected"},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0, Waiting: run.WaitReplug}}, "Commander: KB7 not responding", "Commander: My board not responding"},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}, Reloading: true}, "Commander: Working on the KB7", "Commander: Working on My board"},
		{supervisor.State{Phase: supervisor.Applying}, "Commander: Saving to the KB7", "Commander: Saving to My board"},
		{supervisor.State{Phase: supervisor.Failed}, "Commander: KB7 error", "Commander: My board error"},
		{supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 2}}, "Commander: Profile 3", "Commander: Profile 3"},
	} {
		if got := tipFor(c.st, product); got != c.product {
			t.Errorf("product's name: %q, want %q", got, c.product)
		}
		if got := tipFor(c.st, given); got != c.given {
			t.Errorf("given name: %q, want %q", got, c.given)
		}
		if got := tipWith(c.st, given, " · G703 95%"); got != c.given+" · G703 95%" {
			t.Errorf("given name with the batteries: %q", got)
		}
	}
}

func TestRenameChangesTheTrayStatus(t *testing.T) {
	reg, err := module.NewRegistry([]module.Module{
		stubModule{module.Info{ID: "kb7", Name: "KB7", Order: 1}},
		stubModule{module.Info{ID: "g703", Name: "G703", Order: 2}},
	}, module.Settings{}, func(module.Settings) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	b, f := newTestBatteryTray("g703")
	b.name = func(id string) module.DeviceName { return reg.DeviceName(module.ID(id)) }
	reg.OnRename(b.renamed)
	b.attach(f)
	b.setLevels(levels(battery.Level{Percent: 95}, true))
	b.setState(supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0, Waiting: run.WaitReplug}}, true)
	if got := f.lastTip(); got != "Commander: KB7 not responding · G703 95%" {
		t.Fatalf("before the rename: %q", got)
	}
	if err := reg.Rename("kb7", "My board"); err != nil {
		t.Fatal(err)
	}
	if got := f.lastTip(); got != "Commander: My board not responding · G703 95%" {
		t.Errorf("after the rename: %q", got)
	}
	long := strings.Repeat("M", 32)
	if err := reg.Rename("kb7", long); err != nil {
		t.Fatal(err)
	}
	if got := f.lastTip(); got != "Commander: "+long+" not responding · G703 95%" {
		t.Errorf("after the long rename: %q", got)
	}
	b.setLevels([]battery.State{{ID: "g703", Name: "G703", Level: battery.Level{Percent: 95}, Seen: true}, {ID: "m9", Name: strings.Repeat("W", 32), Level: battery.Level{Percent: 40}, Seen: true}, {ID: "m8", Name: strings.Repeat("V", 32), Level: battery.Level{Percent: 40}, Seen: true}})
	if got := f.lastTip(); units(got) != maxTip || !strings.HasSuffix(got, " · G703 95% · "+strings.Repeat("W", 32)+" 40% · "+strings.Repeat("V", 32)+" 40%") || !strings.HasPrefix(got, "Commander: MMM") {
		t.Errorf("cut tooltip of %d units: %q", units(got), got)
	}
	if err := reg.Rename("kb7", "KB7"); err != nil {
		t.Fatal(err)
	}
	b.setLevels(levels(battery.Level{Percent: 95}, true))
	if got := f.lastTip(); got != "Commander: KB7 not responding · G703 95%" {
		t.Errorf("back to the product's name: %q", got)
	}
}
