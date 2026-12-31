// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

const hubFile = "[[zone]]\nid = 'one'\neffect = 'color'\ncolors = ['#aabbcc']\nbrightness = 80\n[[zone]]\nid = 'two'\neffect = 'off'\nbrightness = 75\n"

func aHub(id, maker, name, program string) layout.Unit {
	u := dataDevice(id, "lighting_controller", "one", "two", "three", "four")
	u.Maker, u.Name, u.Software, u.SoftwareStays = maker, name, program, true
	u.Parts[0].Zones[3].Untried = true
	return u
}

func withLights(zones ...string) unit.Status {
	return unit.Status{Connected: true, Read: unit.Readings{Lights: &unit.Lights{Zones: zones}}}
}

func TestAControllerInTheState(t *testing.T) {
	for _, c := range []struct{ id, maker, name, program string }{
		{"nzxt-hub", "NZXT", "RGB & Fan Controller", "NZXT CAM"},
		{"acme-hub", "Acme", "Comet 8", "Acme Studio"},
	} {
		r := unitService(t, modernFolder(t, map[string]string{"devices/" + c.id + "/profiles/desktop.toml": hubFile}))
		u := aHub(c.id, c.maker, c.name, c.program)
		l := r.found(u, withLights("one", "three", "four"))
		row := call(t, r.s, "state", "")["modules"].([]any)[0].(map[string]any)
		if want := c.maker + " " + c.name + " \u00b7 lighting controller"; row["lead"] != want {
			t.Errorf("the line under the heading is %v, want %q", row["lead"], want)
		}
		page := r.page(c.id)
		zones := js(t, page["zones"])
		const want = `[{"id":"one","label":"Part one"},{"empty":true,"id":"two","label":"Part two"},{"id":"three","label":"Part three"},{"id":"four","label":"Part four","untried":true}]`
		if zones != want || page["kind"] != "lighting_controller" {
			t.Errorf("%s: the channels are %s of a %v", c.id, zones, page["kind"])
		}
		desktop := page["profiles"].(map[string]any)["desktop"].(map[string]any)
		r.wants("the lighting", desktop, map[string]any{"one": lookOf("color", 80, "#AABBCC"), "two": lookOf("off", 75)})
		if got := l.got(); got != "[{one color [#AABBCC] 80} {two off [] 0}]" {
			t.Errorf("sent %s", got)
		}

		l.see(unit.Status{Held: true})
		r.until("it's held", func() bool { return r.entry(c.id)["held"] == true })
		e := r.entry(c.id)
		lines := []any{c.program + " is controlling the " + c.name + ".", "Close " + c.program + " to use the " + c.name + " in Commander."}
		help := map[string]any{"name": "About " + c.program,
			"text": c.program + " keeps running after you close its window. To close it completely, right-click its icon in the system tray and select Exit."}
		if js(t, e["heldLines"]) != js(t, lines) || js(t, e["heldHelp"]) != js(t, help) {
			t.Errorf("%s: %v, %v", c.id, e["heldLines"], e["heldHelp"])
		}
		if js(t, r.page(c.id)["zones"]) != want {
			t.Errorf("%s: the channels changed while it's held: %s", c.id, js(t, r.page(c.id)["zones"]))
		}
	}
}

func TestSaveOneChannelOfAController(t *testing.T) {
	const id = "acme-hub"
	dir := modernFolder(t, nil)
	r := unitService(t, dir)
	l := r.found(aHub(id, "Acme", "Comet 8", "Acme Studio"), withLights("one", "two", "three", "four"))
	save := func(lighting any) map[string]any {
		return call(t, r.s, "saveUnitLighting", argsOf(t, map[string]any{"device": id, "profile": "desktop", "lighting": lighting}))
	}
	r.wants("one channel", save(map[string]any{"one": lookOf("color", 80, "#FF0000")}), saved(true, true))
	if got := l.got(); got != "[{one color [#FF0000] 80}]" {
		t.Errorf("sent %s", got)
	}
	before := folderFiles(t, dir)
	for name, text := range map[string]string{
		"one that can't be set": `{"one":{"effect":"off"},"four":{"effect":"off"}}`,
		"none":                  `{}`,
	} {
		args := `{"device":"` + id + `","profile":"desktop","lighting":` + text + `}`
		if out, err := r.s.Handle(context.Background(), "saveUnitLighting", []byte(args)); err == nil {
			t.Errorf("%s: answered %v", name, out)
		}
	}
	if after := folderFiles(t, dir); js(t, after) != js(t, before) {
		t.Error("something was written")
	}
	text, err := os.ReadFile(folder.Path(dir, "devices/"+id+"/settings.toml"))
	if err != nil || strings.Count(string(text), "untried = true") != 1 || strings.Contains(string(text), "empty") {
		t.Errorf("the settings are\n%s\n%v", text, err)
	}
}
