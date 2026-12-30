// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"encoding/json"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

const pageStand = `
var window = globalThis;
function Node(tag) {
  this.tag = tag;
  this.kids = [];
  this.attrs = {};
  this.on = {};
  this.style = {};
  this.className = "";
  this.words = "";
  this.isConnected = true;
}
Node.prototype = {
  get textContent() { return this.words + this.kids.map(function (k) { return k.textContent; }).join(""); },
  set textContent(v) { this.words = v; this.kids = []; },
  get firstChild() { return this.kids[0] || null; },
  get classList() {
    var n = this;
    return {
      add: function (c) { n.className += " " + c; },
      toggle: function (c, on) {
        n.className = n.className.split(" ").filter(function (x) { return x !== c; }).concat(on ? [c] : []).join(" ");
      }
    };
  },
  appendChild: function (k) { this.kids.push(k); return k; },
  replaceChildren: function () { this.kids = Array.from(arguments); },
  setAttribute: function (k, v) { this.attrs[k] = v; },
  getAttribute: function (k) { return k in this.attrs ? this.attrs[k] : null; },
  addEventListener: function (k, f) { this.on[k] = f; },
  contains: function () { return false; },
  focus: function () {}
};
var document = {
  activeElement: null,
  createElementNS: function (ns, tag) { return new Node(tag); },
  createTextNode: function (text) { var n = new Node("#text"); n.words = text; return n; }
};
function el(tag, cls, text) {
  var n = new Node(tag);
  n.className = cls || "";
  n.words = text || "";
  return n;
}
window.CommanderTips = { help: function (o) {
  var b = el("button", o.cls, "?");
  b.attrs["data-key"] = o.key;
  return { node: b };
} };
function find(n, ok) {
  return n.kids.reduce(function (got, k) { return got || (ok(k) ? k : find(k, ok)); }, null);
}
function tick() { return new Promise(function (done) { setImmediate(done); }); }

var held = false;
var answer = {};
var saves = [];
var state = {
  motherboard: {
    connected: true,
    adjusts: { color: { brightness: true }, breathing: { brightness: true } },
    zones: [
      { id: "a", label: "A", effect: "color", color: "#FF0000", brightness: 100, speed: 3 },
      { id: "b", label: "B", effect: "off", color: "#00FF00", brightness: 100, speed: 3 }
    ]
  }
};
var pg;
function make() {
  pg = window.CommanderPages.motherboard.create({
    el: el,
    state: function () { state.motherboard.held = held; return state; },
    takeZones: function (id, zones) { state[id].zones = zones; },
    names: { bare: function () { return "board"; }, inSentence: function () { return "the board"; } },
    tabBar: function () { return el("div"); },
    problemNotice: function () { return el("div", "problem"); },
    refusedNotice: function () { return null; },
    awayNotice: function () { return el("div", "away"); },
    savedLater: function () { return ""; },
    plainError: function (a, b) { return a + b; },
    onDirtyChange: function () {},
    save: function (from, name, args, on) {
      saves.push(args.zones);
      return Promise.resolve({ ok: true, sent: true }).then(on.took);
    },
    call: function (name, args) {
      return Promise.resolve(Object.assign({ ok: true, service: "RGBFusion.exe" }, answer));
    }
  });
}
function byKey(key) { return find(pg.node, function (n) { return n.attrs["data-key"] === "motherboard:" + key; }); }
function card() {
  var line = find(pg.node, function (n) { return n.className.split(" ")[0] === "pline"; });
  return line ? (line.className === "pline error" ? "red: " : "") + line.textContent : "";
}
function button() {
  var b = byKey("service:off");
  return b ? (b.getAttribute("aria-disabled") === "true" ? "waits" : "ready") : "none";
}
async function read(next) {
  answer = next;
  pg.refresh();
  await tick();
}
async function switchOff(next) {
  answer = { state: "running" };
  make();
  await read(answer);
  answer = next;
  byKey("service:off").on.click();
  await tick();
  answer = { state: next.state };
}
async function fusionWindow(open) {
  held = open;
  pg.draw();
  await tick();
}
`

func runPage(t *testing.T, script string, out any) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	src := pageStand
	for _, name := range []string{"pagesave.js", "buttons/crop.js", "lightparts.js", "service.js", "motherboard.js"} {
		src += page(t, name) + "\n"
	}
	src += "(async function () {\n" + script + "\n})().then(function (got) { console.log(JSON.stringify(got)); }, function (err) { console.error(err); process.exit(1); });\n"
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(src)
	got, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the page: %v\n%s", err, got)
	}
	if err := json.Unmarshal(got, out); err != nil {
		t.Fatalf("the page gave %s (%v)", got, err)
	}
}

func TestMotherboardPageTakesAnEdit(t *testing.T) {
	for _, state := range []string{"none", "running"} {
		var got struct {
			Untouched, Dirty bool
			Saves            [][]map[string]any
		}
		runPage(t, `
  make();
  await read({ state: "`+state+`" });
  var untouched = !pg.dirty();
  byKey("effect:breathing").on.click();
  var color = byKey("color");
  color.value = "#0000ff";
  color.on.change();
  var slider = byKey("brightness");
  slider.value = "40";
  slider.on.input();
  slider.on.change();
  var dirty = pg.dirty();
  await pg.save();
  return { Untouched: untouched, Dirty: dirty, Saves: saves };`, &got)
		want := [][]map[string]any{{{"id": "a", "effect": "breathing", "color": "#0000FF", "brightness": 40.0}}}
		if !got.Untouched || !got.Dirty || !reflect.DeepEqual(got.Saves, want) {
			t.Errorf("RGB Fusion %s: %+v, want one save of %v", state, got, want)
		}
	}
}

func TestMotherboardPageSavesOnlyWhatWasChanged(t *testing.T) {
	const slide = `
  function slide(v) {
    var slider = byKey("brightness");
    slider.value = String(v);
    slider.on.input();
    slider.on.change();
  }
  function outside(id, change) {
    state = { motherboard: Object.assign({}, state.motherboard, { zones: state.motherboard.zones.map(function (z) {
      return z.id === id ? Object.assign({}, z, change) : z;
    }) }) };
    pg.draw();
  }
  function shown() { return [byKey("color").value, byKey("brightness").value, pg.dirty()].join(" "); }
  make();
  await read({ state: "none" });
`
	for _, c := range []struct {
		name, script string
		says         []string
		saves        [][]map[string]any
	}{
		{"another setting changed outside", `
  slide(40);
  outside("a", { color: "#00FF00" });
  says.push(shown());
  await pg.save();
  says.push(shown());`,
			[]string{"#00ff00 40 true", "#00ff00 40 false"},
			[][]map[string]any{{{"id": "a", "brightness": 40.0}}}},
		{"the same setting changed outside", `
  slide(40);
  outside("a", { brightness: 70 });
  says.push(shown());
  await pg.save();`,
			[]string{"#ff0000 40 true"},
			[][]map[string]any{{{"id": "a", "brightness": 40.0}}}},
		{"changed outside to what the draft has", `
  slide(40);
  outside("a", { brightness: 40 });
  says.push(shown());
  await pg.save();`,
			[]string{"#ff0000 40 false"}, nil},
		{"back to what is saved", `
  slide(40);
  slide(100);
  says.push(shown());
  outside("a", { color: "#00FF00" });
  says.push(shown());`,
			[]string{"#ff0000 100 false", "#00ff00 100 false"}, nil},
		{"two zones, one of them never set", `
  outside("b", { effect: "" });
  slide(40);
  byKey("zone:b").on.click();
  byKey("effect:breathing").on.click();
  says.push(shown());
  await pg.save();
  says.push(shown());`,
			[]string{"#00ff00 100 true", "#00ff00 100 false"},
			[][]map[string]any{{{"id": "a", "brightness": 40.0}, {"id": "b", "effect": "breathing"}}}},
		{"discarded", `
  slide(40);
  outside("a", { color: "#00FF00" });
  pg.discard();
  says.push(shown());`,
			[]string{"#00ff00 100 false"}, nil},
	} {
		var got struct {
			Says  []string
			Saves [][]map[string]any
		}
		runPage(t, slide+"  var says = [];"+c.script+"\n  return { Says: says, Saves: saves };", &got)
		if len(got.Saves) == 0 {
			got.Saves = nil
		}
		if !reflect.DeepEqual(got.Says, c.says) || !reflect.DeepEqual(got.Saves, c.saves) {
			t.Errorf("%s: the page shows %q and saves %v, want %q and %v", c.name, got.Says, got.Saves, c.says, c.saves)
		}
	}
}

func TestAFailedSwitchOfRGBFusionIsForgotten(t *testing.T) {
	const (
		runs    = "Gigabyte's RGB Fusion (RGBFusion.exe) is running in the background."
		refused = "red: You didn't allow the change at the Windows prompt, so RGB Fusion is still running."
		stuck   = "red: Gigabyte's RGB Fusion isn't responding. Restart the PC to stop it."
		starts  = "red: Gigabyte's RGB Fusion has stopped, but it still starts with Windows."
	)
	for _, c := range []struct {
		name, script string
		want         []string
	}{
		{"it still runs", `
  await switchOff({ ok: false, state: "running", failure: "refused" });
  says.push(card());
  await read({ state: "running" });
  says.push(card());`, []string{refused, refused}},
		{"it ended in another way and runs again", `
  await switchOff({ ok: false, state: "running", failure: "notResponding" });
  says.push(card());
  await read({ state: "off" });
  says.push(card());
  await read({ state: "running" });
  says.push(card());`, []string{stuck, "", runs}},
		{"it ended and still starts with Windows", `
  await switchOff({ ok: false, state: "starts", failure: "other" });
  says.push(card(), button());
  await read({ state: "starts" });
  says.push(card());
  answer = { ok: false, state: "starts", failure: "refused" };
  byKey("service:off").on.click();
  says.push(card(), button());
  await tick();
  says.push(card(), button());
  answer = { ok: true, on: false, state: "off" };
  byKey("service:off").on.click();
  await tick();
  says.push(card(), button());`, []string{starts, "ready", starts, starts, "waits", starts, "ready", "", "none"}},
		{"it didn't end in time, but did after all", `
  await switchOff({ ok: false, state: "starts", failure: "notResponding" });
  says.push(card());`, []string{starts}},
		{"the window is opened anew", `
  make();
  await read({ state: "starts" });
  says.push(card());
  await read({ state: "off" });
  says.push(card());
  await read({ state: "none" });
  says.push(card());`, []string{starts, "", ""}},
		{"it still starts with Windows and runs again", `
  await switchOff({ ok: false, state: "starts", failure: "other" });
  await read({ state: "running" });
  says.push(card());
  await switchOff({ ok: false, state: "starts", failure: "other" });
  await fusionWindow(true);
  says.push(card());
  answer = { state: "running" };
  held = false;
  pg.draw();
  says.push(card());
  await tick();
  says.push(card());`, []string{runs, "", "", runs}},
		{"it ended and its entry starts something else", `
  await switchOff({ ok: false, state: "none", failure: "other" });
  says.push(card());
  await read({ state: "running" });
  says.push(card());`, []string{"", runs}},
		{"its window was opened and closed", `
  await switchOff({ ok: false, state: "running", failure: "refused" });
  await fusionWindow(true);
  says.push(card());
  await fusionWindow(false);
  says.push(card());`, []string{"", runs}},
	} {
		var got []string
		runPage(t, "var says = [];"+c.script+"\n  return says;", &got)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: the page says %q, want %q", c.name, got, c.want)
		}
	}
}
