// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

func lightingPart(zones ...string) UnitPart {
	p := UnitPart{Part: "lighting", V: 1, Scope: "profile", Effects: []UnitEffect{{ID: "color", Colors: 1, Brightness: true}, {ID: "off"}}}
	for _, id := range zones {
		p.Zones = append(p.Zones, UnitZone{ID: id, Label: "Part " + id})
	}
	return p
}

func comet(zones ...string) Unit {
	return Unit{ID: "acme-comet", Maker: "Acme", Name: "Comet", Kind: "mouse", Access: "write", Software: "Acme Studio", Parts: []UnitPart{lightingPart(zones...)}}
}

func hub(zones ...UnitZone) Unit {
	part := lightingPart()
	part.Zones = zones
	return Unit{ID: "acme-hub", Maker: "Acme", Name: "Hub", Kind: "lighting_controller", Access: "write", Software: "Acme Studio", Parts: []UnitPart{part}}
}

func sixChannels() Unit {
	return hub(UnitZone{ID: "one", Label: "One"}, UnitZone{ID: "two", Label: "Two", Empty: true}, UnitZone{ID: "three", Label: "Three"}, UnitZone{ID: "four", Label: "Four", Untried: true})
}

func channels(count int, untried bool) Unit {
	var zones []UnitZone
	for i := range count {
		zones = append(zones, UnitZone{ID: strings.Repeat("a", i+1), Label: "A", Untried: untried})
	}
	return hub(zones...)
}

func slab() Unit {
	return Unit{ID: "zenith-slab", Maker: "Zenith", Name: "Slab", Kind: "keyboard", Access: "write", Parts: []UnitPart{lightingPart("keys")}}
}

func putFile(t *testing.T, dir, rel, data string) {
	t.Helper()
	path := paths.Path(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func unitText(t *testing.T, u Unit) string {
	t.Helper()
	data, err := u.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestTakeUnit(t *testing.T) {
	long := strings.Repeat("W", 65)
	for name, c := range map[string]struct {
		change func(*Unit)
		why    string
	}{
		"the id":               {func(u *Unit) { u.ID = "../acme-comet" }, "id"},
		"no name":              {func(u *Unit) { u.Name = "" }, "name"},
		"a blank name":         {func(u *Unit) { u.Name = "  " }, "name"},
		"a long name":          {func(u *Unit) { u.Name = long }, "name"},
		"a control character":  {func(u *Unit) { u.Name = "Com\net" }, "name"},
		"broken text":          {func(u *Unit) { u.Name = "Com\xffet" }, "name"},
		"no maker":             {func(u *Unit) { u.Maker = "" }, "maker"},
		"a long maker":         {func(u *Unit) { u.Maker = long }, "maker"},
		"no kind":              {func(u *Unit) { u.Kind = "" }, "kind"},
		"a long kind":          {func(u *Unit) { u.Kind = long }, "kind"},
		"a long program":       {func(u *Unit) { u.Software = long }, "software"},
		"a program with a tab": {func(u *Unit) { u.Software = "a\tb" }, "software"},
		"another access":       {func(u *Unit) { u.Access = "all" }, "access"},
		"no label":             {func(u *Unit) { u.Parts[0].Zones[0].Label = "" }, "label"},
		"a long label":         {func(u *Unit) { u.Parts[0].Zones[0].Label = long }, "label"},
		"a zone with a bad id": {func(u *Unit) { u.Parts[0].Zones[0].ID = "Logo" }, "zone"},
		"a zone without an id": {func(u *Unit) { u.Parts[0].Zones[0].ID = "" }, "zone"},
		"a zone twice":         {func(u *Unit) { u.Parts[0].Zones[1].ID = "logo" }, "twice"},
		"an effect twice":      {func(u *Unit) { u.Parts[0].Effects[1].ID = "color" }, "twice"},
		"the lighting twice":   {func(u *Unit) { u.Parts = append(u.Parts, u.Parts[0]) }, "twice"},
		"more zones than there is room for": {func(u *Unit) {
			u.Parts[0].Zones = nil
			for i := range 33 {
				u.Parts[0].Zones = append(u.Parts[0].Zones, UnitZone{ID: strings.Repeat("a", i+1), Label: "A"})
			}
		}, "33 zones"},
		"more parts than there is room for": {func(u *Unit) {
			for len(u.Parts) < 33 {
				u.Parts = append(u.Parts, UnitPart{Part: "buttons"})
			}
		}, "33 parts"},
		"more effects than there is room for": {func(u *Unit) {
			for i := len(u.Parts[0].Effects); i < 33; i++ {
				u.Parts[0].Effects = append(u.Parts[0].Effects, UnitEffect{ID: strings.Repeat("a", i)})
			}
		}, "33 effects"},
	} {
		u := comet("logo", "wheel")
		c.change(&u)
		if got, _, err := TakeUnit(u); err == nil || !strings.Contains(err.Error(), c.why) || !reflect.DeepEqual(got, Unit{}) {
			t.Errorf("%s: %+v, %v; want an error with %q", name, got, err, c.why)
		}
	}

	whole := comet("logo", "constructor")
	whole.Name, whole.Software = strings.Repeat("W", 64), ""
	if got, left, err := TakeUnit(whole); err != nil || len(left) != 0 || !reflect.DeepEqual(got, whole) {
		t.Errorf("a whole description: %+v, %q, %v", got, left, err)
	}

	full := comet("logo", "wheel")
	for i := len(full.Parts[0].Effects); i < 32; i++ {
		full.Parts[0].Effects = append(full.Parts[0].Effects, UnitEffect{ID: strings.Repeat("a", i)})
	}
	for len(full.Parts) < 32 {
		full.Parts = append(full.Parts, UnitPart{Part: "buttons"})
	}
	if got, left, err := TakeUnit(full); err != nil || len(left) != 61 || !reflect.DeepEqual(got, comet("logo", "wheel")) {
		t.Errorf("as much as there is room for: %+v, %d left, %v", got, len(left), err)
	}

	for name, c := range map[string]struct {
		change func(*Unit)
		left   string
		parts  int
	}{
		"another part":           {func(u *Unit) { u.Parts = append(u.Parts, UnitPart{Part: "buttons", V: 1, Scope: "profile"}) }, "buttons", 1},
		"a newer lighting":       {func(u *Unit) { u.Parts[0].V = 2 }, "lighting", 0},
		"lighting of the device": {func(u *Unit) { u.Parts[0].Scope = "device" }, "lighting", 0},
		"another effect":         {func(u *Unit) { u.Parts[0].Effects = append(u.Parts[0].Effects, UnitEffect{ID: "wave", Colors: 2}) }, "wave", 1},
		"a color of two colors":  {func(u *Unit) { u.Parts[0].Effects[0].Colors = 2 }, "color", 0},
		"no brightness":          {func(u *Unit) { u.Parts[0].Effects[0].Brightness = false }, "color", 0},
		"off with a color":       {func(u *Unit) { u.Parts[0].Effects[1].Colors = 1 }, "off", 0},
		"no zones":               {func(u *Unit) { u.Parts[0].Zones = nil }, "lighting", 0},
		"no color":               {func(u *Unit) { u.Parts[0].Effects = u.Parts[0].Effects[1:] }, "lighting", 0},
		"no off":                 {func(u *Unit) { u.Parts[0].Effects = u.Parts[0].Effects[:1] }, "lighting", 0},
	} {
		u := comet("logo", "wheel")
		c.change(&u)
		got, left, err := TakeUnit(u)
		if err != nil || len(got.Parts) != c.parts || !strings.Contains(strings.Join(left, "\n"), c.left) {
			t.Errorf("%s: %+v, left %q, %v", name, got.Parts, left, err)
			continue
		}
		if part, ok := got.Lighting(); ok != (c.parts == 1) || ok && !reflect.DeepEqual(part, lightingPart("logo", "wheel")) {
			t.Errorf("%s: lighting %+v, %v", name, part, ok)
		}
	}
}

func TestShown(t *testing.T) {
	with := func(u Unit, change func(*Unit)) Unit { change(&u); return u }
	for name, c := range map[string]struct {
		u    Unit
		want bool
	}{
		"a keyboard with one part":  {slab(), true},
		"a mouse with two parts":    {comet("logo", "wheel"), true},
		"a mouse with three parts":  {comet("logo", "wheel", "strip"), true},
		"a mouse with one part":     {comet("logo"), false},
		"a keyboard with two parts": {with(slab(), func(u *Unit) { u.Parts = []UnitPart{lightingPart("a", "b")} }), false},
		"a keypad":                  {with(slab(), func(u *Unit) { u.Kind = "keypad" }), false},
		"a controller with one":     {channels(1, false), true},
		"a controller with eight":   {channels(8, false), true},
		"a controller with nine":    {channels(9, false), false},
		"a controller without one":  {with(channels(1, false), func(u *Unit) { u.Parts = nil }), false},
		"nothing that can be set":   {channels(3, true), false},
		"some that can't be set":    {sixChannels(), true},
		"a controller to read":      {with(channels(1, false), func(u *Unit) { u.Access, u.Parts = "read", nil }), true},
		"no lighting":               {with(slab(), func(u *Unit) { u.Parts = nil }), false},
		"a keyboard to read":        {with(slab(), func(u *Unit) { u.Access = "read" }), true},
		"a mouse to read":           {with(comet("logo"), func(u *Unit) { u.Access, u.Parts = "read", nil }), true},
		"a keypad to read":          {with(slab(), func(u *Unit) { u.Access, u.Kind = "read", "keypad" }), false},
	} {
		if got := c.u.Shown(); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestUnitSurvivesItsFile(t *testing.T) {
	reads := comet("logo", "wheel")
	reads.Access, reads.Wireless, reads.SoftwareStays, reads.Parts = "read", true, true, nil
	if text := unitText(t, comet("logo", "wheel")); strings.Contains(text, "empty") || strings.Contains(text, "untried") {
		t.Errorf("the file of a mouse has\n%s", text)
	}
	for _, u := range []Unit{comet("logo", "wheel", "strip"), slab(), reads, sixChannels()} {
		text := unitText(t, u)
		got, err := DecodeUnit([]byte(text), u.ID)
		if err != nil || !reflect.DeepEqual(got, u) {
			t.Errorf("%+v, %v from\n%s", got, err, text)
		}
		if strings.Contains(text, u.ID) || strings.Contains(text, "software") != (u.Software != "") {
			t.Errorf("the file has\n%s", text)
		}
	}
	for _, c := range []struct{ old, line, at string }{
		{`name = "Comet"`, `nane = "Comet"`, "line "},
		{`name = "Comet"`, `name = ""`, "name"},
		{`id = "wheel"`, `id = "logo"`, "twice"},
		{`v = 1`, `v = "one"`, "line "},
	} {
		text := strings.Replace(unitText(t, comet("logo", "wheel")), c.old, c.line, 1)
		if _, err := DecodeUnit([]byte(text), "acme-comet"); err == nil || !strings.Contains(err.Error(), c.at) {
			t.Errorf("%s: %v", c.line, err)
		}
	}
}

func TestLoadUnitsLeavesOutTheRest(t *testing.T) {
	dir := t.TempDir()
	if list, errs := LoadUnits(dir); len(list) != 0 || len(errs) != 0 {
		t.Fatal(list, errs)
	}
	reads := comet("logo", "wheel")
	reads.ID, reads.Access = "acme-reader", "read"
	keypad := slab()
	keypad.Kind = "keypad"
	putFile(t, dir, "devices/zenith-keypad/settings.toml", unitText(t, keypad))
	putFile(t, dir, "devices/zenith-slab/settings.toml", unitText(t, slab()))
	putFile(t, dir, "devices/acme-comet/settings.toml", unitText(t, comet("logo", "wheel")))
	putFile(t, dir, "devices/acme-reader/settings.toml", unitText(t, reads))
	putFile(t, dir, "devices/acme-broken/settings.toml", "[device")
	putFile(t, dir, "devices/x~2/settings.toml", unitText(t, slab()))
	putFile(t, dir, "devices/kb7/settings.toml", unitText(t, slab()))
	list, errs := LoadUnits(dir)
	if !reflect.DeepEqual(list, []Unit{comet("logo", "wheel"), reads, slab()}) {
		t.Errorf("%+v", list)
	}
	if len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), "devices/acme-broken/settings.toml: ") {
		t.Errorf("%v", errs)
	}
}

func TestFolderMarkWatchesUnits(t *testing.T) {
	dir := t.TempDir()
	putFile(t, dir, "devices/acme-comet/settings.toml", "[device]\n")
	mark := FolderMark(dir)
	changed := func(what string) {
		t.Helper()
		next := FolderMark(dir)
		if next == mark {
			t.Errorf("%s: the mark is still %q", what, mark)
		}
		mark = next
	}
	const file = "devices/acme-comet/profiles/a.toml"
	putFile(t, dir, file, "")
	changed("a new file")
	putFile(t, dir, file, "a = 1\n")
	changed("a changed file")
	if err := os.Remove(paths.Path(dir, file)); err != nil {
		t.Fatal(err)
	}
	changed("a removed file")
	putFile(t, dir, "devices/acme-comet/settings.toml", "[device]\na = 1\n")
	changed("the settings")
}

func TestFolderMarkWithoutUnits(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"kb7", "displaypad", "everest", "motherboard"} {
		putFile(t, dir, "devices/"+id+"/settings.toml", "a = 1\n")
	}
	names := func(mark string) []string {
		var out []string
		for _, line := range strings.Split(strings.TrimSpace(mark), "\n") {
			out = append(out, strings.Fields(line)[0])
		}
		return out
	}
	want := []string{"devices/kb7/settings.toml", "devices/displaypad/settings.toml", "devices/everest/settings.toml", "devices/motherboard/settings.toml"}
	before := FolderMark(dir)
	if got := names(before); !reflect.DeepEqual(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	putFile(t, dir, "devices/my-notes/a.toml", "a = 1\n")
	putFile(t, dir, "devices/my-notes/profiles/a.toml", "a = 1\n")
	putFile(t, dir, "devices/kb7-backup/settings.toml", "[screen]\noff_after = 12\n")
	putFile(t, dir, "devices/kb7-backup/profiles/a.toml", "a = 1\n")
	putFile(t, dir, "devices/everest-old/settings.toml", "[dock]\nclock = 3\n")
	putFile(t, dir, "devices/everest-old/profiles/a.toml", "effect = \"off\"\n")
	if list, errs := LoadUnits(dir); len(list) != 0 || len(errs) != 0 {
		t.Errorf("a folder of someone else is read: %v, %v", list, errs)
	}
	if got := FolderMark(dir); got != before {
		t.Errorf("a folder of someone else is watched: %q", got)
	}
}
