// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func pageSays(t *testing.T, file, setup string, fns []string, asks string) []string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	js := strings.ReplaceAll(page(t, file), "\r\n", "\n")
	src := setup
	for _, name := range fns {
		src += fnBody(t, js, file, name, "")
	}
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(src + "var out = [];\n" + asks + "\nconsole.log(JSON.stringify(out.map(String)));\n")
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", file, err, raw)
	}
	var got []string
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("%s gave %s (%v)", file, raw, err)
	}
	return got
}

const refusedAPI = `
var DEVICE = "x", names = null, refused = false, pg = {}, dev = {};
var api = {
  refusedNotice: function () { return refused ? "refused" : null; },
  problemNotice: function (id, lines) { return lines.join(" "); },
  awayNotice: function () { return "away"; },
  savedLater: function () { return refused ? "Saved." : "Saved. Later."; }
};
`

func TestTheNoteAfterASaveFollowsTheDevice(t *testing.T) {
	for _, tt := range []struct{ file, setup string }{
		{"displaypad.js", "function pad() { return dev; }\n"},
		{"motherboard.js", "function board() { return dev; }\nfunction held() { return false; }\n"},
	} {
		got := pageSays(t, tt.file, refusedAPI+tt.setup, []string{"renewNote"}, `
function say() { renewNote(); out.push(pg.note); }
pg.waits = true; pg.note = api.savedLater(); say();
refused = true; say();
refused = false; say();
dev.connected = true; say();
dev.connected = false; say();
pg.waits = false; pg.note = "Could not save."; say();
refused = true; say();
`)
		want := []string{"Saved. Later.", "Saved.", "Saved. Later.", "", "", "Could not save.", "Could not save."}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", tt.file, got, want)
		}
	}
	inOrder(t, "the notes of the DisplayPad's buttons", strings.ReplaceAll(page(t, "displaypad.js"), "\r\n", "\n"), []string{
		"notes: function (res) {",
		"res.connected = res.connected || !!pad().connected;",
		"var lines = res.connected ? [] : [api.savedLater(DEVICE)];",
	})
}

func TestARefusedDisplayPadHasOneNotice(t *testing.T) {
	got := pageSays(t, "displaypad.js", refusedAPI+`
function pad() { return dev; }
function picturesFailed() { return "pictures"; }
function baseCampLines() { return ["Base", "Camp"]; }
var running = false, notice = { running: function () { return running; }, busy: function () { return false; } };
`, []string{"stateNotice"}, `
function say() { out.push(stateNotice()); }
say();
dev.picturesFailed = true; say();
refused = true; say();
dev.picturesFailed = false; say();
dev.baseCamp = true; say();
running = true; say();
`)
	if want := []string{"away", "pictures", "refused", "refused", "Base Camp", "null"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestDiscardDropsOnlyWhatItNames(t *testing.T) {
	bar := inCreate(t, "unsaved.js")
	setup := refusedAPI + `
var o = { page: function () { return ""; } }, going = {}, others = 1;
function render() {}
function stopRecording() {}
function follow() {}
function closeWindow() {}
function changed() {}
function writing() { return false; }
function copy(v) { return JSON.parse(JSON.stringify(v)); }
function sameProfile(a, b) { return a.dpi === b.dpi; }
pg = { info: { found: true, profile: { dpi: 1 } }, draft: { dpi: 2 } };
function editors() {
  return [
    { label: "Board", ed: { dirty: function () { return others > 0; }, discard: function () { others = 0; } } },
    { label: "G703", ed: { dirty: isDirty, discard: discard } }
  ];
}
`
	for name, args := range map[string]string{"dirtyEditors": "", "unsavedText": "asks", "discardAll": ""} {
		setup += fnBody(t, bar, "unsaved.js", name, args)
	}
	got := pageSays(t, "mouse.js", setup, []string{"unsupported", "found", "profile", "unsaved", "isDirty", "discard"}, `
function say() { out.push(unsavedText(), others + " " + JSON.stringify(pg.draft)); }
refused = true; say();
discardAll(); say();
refused = false; say();
discardAll(); say();
`)
	want := []string{
		"You have unsaved changes in Board.", `1 {"dpi":2}`,
		"You have unsaved changes.", `0 {"dpi":2}`,
		"You have unsaved changes in G703.", `0 {"dpi":2}`,
		"You have unsaved changes.", `0 {"dpi":1}`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestARefusedG703KeepsUnsavedChangesOutOfSight(t *testing.T) {
	got := pageSays(t, "mouse.js", refusedAPI+`
function sameProfile(a, b) { return a.dpi === b.dpi; }
pg = { info: { found: true, profile: { dpi: 1 } }, draft: { dpi: 2 } };
`, []string{"unsupported", "found", "profile", "unsaved", "isDirty"}, `
function say() { out.push([found(), !!profile(), isDirty(), unsaved()].join(" ")); }
say();
refused = true; say();
refused = false; say();
pg.draft = { dpi: 1 }; say();
pg.info = { found: false }; say();
`)
	want := []string{"true true true true", "false false false true", "true true true true", "true true false false", "false false false false"}
	if !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	js := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	if fn := fnBody(t, js, "mouse.js", "refresh", ""); !strings.Contains(fn, "if (writing()) {\n        return;\n      }\n      if (unsaved()) {\n        setAway(!isConnected(api.state()));\n      }\n      if (!unsaved() || pg.loadError || ghub()) {\n        load();\n      }") {
		t.Errorf("refresh reads over unsaved changes:\n%s", fn)
	}
}
