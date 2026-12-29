// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared,
		"TestRowsMovedByDragging", "TestDragOfARowThatChangesNothing", "TestDragOfARowInALongList", "TestStateDuringADragOfARow",
		"TestRowsMovedWithTheKeyboard", "TestMenuOfARow", "TestOrderThatIsNotSaved", "TestOrderChangedQuickly", "TestOlderStateDuringASaveOfTheOrder",
		"TestOrderWithUnsavedChanges", "TestOrderOnEveryPage", "TestOneRowDoesNotMove", "TestLayoutOfMovingARow", "TestMovingARowInAContrastTheme", "TestGripTakesOnlyTheRoomItNeeds", "TestGripTakesTheRoomOfTheStatusWord")
}

const (
	gameRows   = "Desktop, Space Trader, Deep Dive, Music, New"
	deviceRows = "KB7, G703, DisplayPad, X570 AORUS MASTER, Everest Max"
	spaceRow   = `[data-key="nav:game:profiles/space-trader.toml"]`
	deepRow    = `[data-key="nav:game:profiles/deep-dive.toml"]`
	musicRow   = `[data-key="nav:game:profiles/music.toml"]`
	withAlt    = 1
	orderLost  = "Could not save the order. Commander can't save its settings."
	noOrder    = "saveOrder: Commander can't save its settings."
)

func rowsPage(t *testing.T, s screen) *page {
	t.Helper()
	if s.setup == nil {
		s.setup = everestSetup(nil)
	}
	return open(t, s)
}

func (p *page) rowsOf(group string) string {
	p.t.Helper()
	var out []string
	p.js(`(function () {
		var out = [], on = false;
		Array.from(document.getElementById("nav").children).forEach(function (n) {
			if (n.localName === "h2") { on = n.textContent === `+text(p.t, group)+`; } else if (on && n.matches(".nav-item")) { out.push(n.querySelector(".label").textContent); }
		});
		return out;
	}())`, &out)
	return strings.Join(out, ", ")
}

func (p *page) orders(when, games, devices string) {
	p.t.Helper()
	same(p.t, "the game profiles "+when, p.rowsOf("Game profiles"), games)
	same(p.t, "the devices "+when, p.rowsOf("Devices"), devices)
}

func (p *page) told(when, want string) {
	p.t.Helper()
	var got string
	p.js(`document.querySelector(".side > .order-said").textContent`, &got)
	same(p.t, "what a screen reader hears "+when, got, want)
}

type rowDrag struct {
	Copy     string `json:"copy"`
	Dimmed   string `json:"dimmed"`
	Target   string `json:"target"`
	Clinging bool   `json:"clinging"`
}

func (p *page) rowInHand() rowDrag {
	p.t.Helper()
	var out rowDrag
	p.js(`(function () {
		var key = function (n) { return n ? n.dataset.key.slice(4) : ""; };
		var copy = document.querySelector(".nav-carry");
		return {
			copy: copy ? copy.querySelector(".label").textContent : "", clinging: !!document.querySelector("#nav.carrying"),
			dimmed: key(document.querySelector("#nav .dragging")), target: key(document.querySelector("#nav .drop"))
		};
	}())`, &out)
	return out
}

func (p *page) dragRow(from string, to point, end func()) {
	p.t.Helper()
	at := p.middle(from)
	p.mouse("Moved", at, 0)
	p.mouse("Pressed", at, 1)
	p.mouse("Moved", point{X: at.X + 3, Y: at.Y + 6}, 1)
	p.mouse("Moved", to, 1)
	p.forward(0)
	end()
	p.mouse("Released", to, 1)
	p.forward(0)
}

func TestRowsMovedByDragging(t *testing.T) {
	p := rowsPage(t, screen{})
	p.orders("at first", gameRows, deviceRows)
	page := p.seen().Page
	p.dragRow(keyed("nav:everest"), p.middle(keyed("nav:g703")), func() {
		same(t, "during the drag", p.rowInHand(), rowDrag{Copy: "Everest Max", Dimmed: "everest", Target: "g703", Clinging: true})
		p.orders("during the drag", gameRows, deviceRows)
	})
	p.orders("after a drag up", gameRows, "KB7, Everest Max, G703, DisplayPad, X570 AORUS MASTER")
	same(t, "after the drag", p.rowInHand(), rowDrag{})
	p.told("after a drag up", "Everest Max, 2 of 5")
	p.focus("after a drag up", "nav:everest")
	p.dragRow(spaceRow, p.middle(musicRow), still)
	p.orders("after a drag down", "Desktop, Deep Dive, Music, Space Trader, New", "KB7, Everest Max, G703, DisplayPad, X570 AORUS MASTER")
	p.told("after a drag down", "Space Trader, 4 of 4")
	p.forward(time.Second)
	same(t, "the page", p.seen().Page, page)
	same(t, "the calls", p.asked("saveOrder"), []string{
		`saveOrder {"list":"devices","ids":["kb7","everest","g703","displaypad","motherboard"]}`,
		`saveOrder {"list":"profiles","ids":["profiles/deep-dive.toml","profiles/music.toml","profiles/space-trader.toml"]}`,
	})
	p.click(spaceRow)
	p.forward(time.Second)
	same(t, "the page after a click", p.seen().Page, "game:profiles/space-trader.toml")
}

func TestDragOfARowThatChangesNothing(t *testing.T) {
	p := rowsPage(t, screen{})
	page := p.seen().Page
	from := keyed("nav:g703")
	for name, to := range map[string]point{
		"on its own place": p.middle(from), "on a game profile": p.middle(musicRow), "on Settings": p.middle(keyed("nav:settings")), "beside the sidebar": {X: 700, Y: p.middle(keyed("nav:kb7")).Y},
	} {
		p.dragRow(from, to, func() { same(t, "the target "+name, p.rowInHand().Target, "") })
		p.orders(name, gameRows, deviceRows)
	}
	for _, key := range []string{"nav:desktop", "nav:new"} {
		p.dragRow(musicRow, p.middle(keyed(key)), func() { same(t, "the target on "+key, p.rowInHand().Target, "") })
		p.dragRow(keyed(key), p.middle(spaceRow), func() { same(t, key+" is dragged", p.rowInHand(), rowDrag{}) })
	}
	p.dragRow(from, p.middle(keyed("nav:kb7")), func() {
		p.press("Escape", 0)
		same(t, "after Escape", p.rowInHand(), rowDrag{})
	})
	p.dragRow(from, p.middle(keyed("nav:kb7")), func() {
		p.js(`window.dispatchEvent(new Event("blur"))`, nil)
		same(t, "after another window came", p.rowInHand(), rowDrag{})
	})
	p.dragRow(from, p.middle(from), func() { p.press("Escape", 0) })
	p.forward(time.Second)
	p.orders("in the end", gameRows, deviceRows)
	same(t, "the page", p.seen().Page, page)
	same(t, "the calls", p.asked("saveOrder"), []string{})

	at := p.middle(from)
	p.mouse("Moved", at, 0)
	p.mouse("Pressed", at, 1)
	p.mouse("Moved", point{X: at.X + 2, Y: at.Y + 2}, 1)
	same(t, "after two pixels", p.rowInHand(), rowDrag{})
	p.mouse("Released", point{X: at.X + 2, Y: at.Y + 2}, 1)
	p.forward(time.Second)
	same(t, "the page after a click that trembled", p.seen().Page, "g703")
}

func TestDragOfARowInALongList(t *testing.T) {
	p := rowsPage(t, screen{width: 900, height: 600, setup: longProfiles()})
	var box struct{ Top, Bottom, X float64 }
	p.js(`(function (r) { return { top: r.top, bottom: r.bottom, x: r.left + 40 }; }(document.getElementById("nav").getBoundingClientRect()))`, &box)
	at := func() int {
		var top int
		p.js(`Math.round(document.getElementById("nav").scrollTop)`, &top)
		return top
	}
	p.dragRow(spaceRowOf(0), point{X: box.X, Y: box.Bottom - 6}, func() {
		p.forward(100 * time.Millisecond)
		if at() < 20 {
			t.Errorf("the list scrolled %d px", at())
		}
		p.forward(3 * time.Second)
		down := at()
		p.mouse("Moved", point{X: box.X, Y: box.Top + 6}, 1)
		p.forward(3 * time.Second)
		if down < 100 || at() != 0 {
			t.Errorf("the list went to %d and back to %d", down, at())
		}
		p.press("Escape", 0)
		p.mouse("Moved", point{X: box.X, Y: box.Bottom - 6}, 1)
		p.forward(time.Second)
		same(t, "scrolled after the drag ended", at(), 0)
	})
	p.dragRow(spaceRowOf(0), point{X: box.X, Y: box.Bottom - 6}, func() {
		p.forward(500 * time.Millisecond)
		last := p.middle(spaceRowOf(9))
		p.mouse("Moved", last, 1)
		same(t, "the target after scrolling", p.rowInHand().Target, "game:profiles/p9.toml")
		p.mouse("Released", last, 1)
	})
	if rows := p.rowsOf("Game profiles"); !strings.HasSuffix(rows, "Counter-Strike 2, Space Trader, New") {
		t.Errorf("the rows %q", rows)
	}
}

func spaceRowOf(i int) string { return keyed(fmt.Sprintf("nav:game:profiles/p%d.toml", i)) }

func TestStateDuringADragOfARow(t *testing.T) {
	p := rowsPage(t, screen{})
	p.dragRow(keyed("nav:everest"), p.middle(keyed("nav:kb7")), func() {
		p.become("away")
		p.forward(time.Second)
		same(t, "after a new state", p.rowInHand(), rowDrag{Copy: "Everest Max", Dimmed: "everest", Target: "kb7", Clinging: true})
	})
	p.forward(time.Second)
	p.orders("after the drag", gameRows, "Everest Max, KB7, G703, DisplayPad, X570 AORUS MASTER")
	same(t, "the mark that waited", p.seen().Marks["kb7"], "off: KB7 not connected")
	p.dragRow(keyed("nav:everest"), p.middle(keyed("nav:g703")), func() {
		p.js(`standIn.emit("state", Object.assign(standIn.state(), { devices: standIn.state().devices.filter(function (d) { return d.id !== "g703"; }) }))`, nil)
		p.forward(0)
	})
	p.forward(time.Second)
	p.orders("after the target went away", gameRows, "Everest Max, KB7, DisplayPad, X570 AORUS MASTER")
	same(t, "the calls", len(p.asked("saveOrder")), 1)
}

func TestRowsMovedWithTheKeyboard(t *testing.T) {
	p := rowsPage(t, screen{})
	page := p.seen().Page
	p.setFocus(keyed("nav:displaypad"))
	p.press("ArrowUp", withAlt)
	p.orders("after Alt and up", gameRows, "KB7, DisplayPad, G703, X570 AORUS MASTER, Everest Max")
	p.focus("after Alt and up", "nav:displaypad")
	p.told("after Alt and up", "DisplayPad, 2 of 5")
	p.press("ArrowUp", withAlt)
	p.press("ArrowUp", withAlt)
	p.orders("at the top", gameRows, "DisplayPad, KB7, G703, X570 AORUS MASTER, Everest Max")
	p.told("at the top", "DisplayPad, 1 of 5")
	p.press("ArrowDown", withAlt)
	p.focus("after Alt and down", "nav:displaypad")
	p.setFocus(musicRow)
	p.press("ArrowDown", withAlt)
	p.orders("above New", gameRows, "KB7, DisplayPad, G703, X570 AORUS MASTER, Everest Max")
	for range 3 {
		p.press("ArrowUp", withAlt)
	}
	p.orders("under Desktop", "Desktop, Music, Space Trader, Deep Dive, New", "KB7, DisplayPad, G703, X570 AORUS MASTER, Everest Max")
	p.told("under Desktop", "Music, 2 of 4")
	p.forward(time.Second)
	p.fromNow()
	for _, key := range []string{"nav:desktop", "nav:new", "nav:settings", "nav:help"} {
		p.setFocus(keyed(key))
		p.press("ArrowUp", withAlt)
		p.press("ArrowDown", withAlt)
		p.focus("on a row that stays", key)
	}
	p.setFocus(musicRow)
	p.press("ArrowDown", 0)
	p.press("ArrowDown", withAlt|withCtrl)
	p.press("ArrowDown", withAlt|withShift)
	p.forward(time.Second)
	p.orders("in the end", "Desktop, Music, Space Trader, Deep Dive, New", "KB7, DisplayPad, G703, X570 AORUS MASTER, Everest Max")
	same(t, "the calls for rows that stay", p.asked("saveOrder"), []string{})
	same(t, "the page", p.seen().Page, page)
}

func TestMenuOfARow(t *testing.T) {
	p := rowsPage(t, screen{})
	page := p.seen().Page
	p.setFocus(keyed("nav:g703"))
	for _, open := range []func(){
		func() { p.press("F10", withShift) }, func() { p.press("ContextMenu", 0) }, func() { p.rightClick(keyed("nav:g703")) },
	} {
		open()
		p.forward(time.Second)
		same(t, "the menu", p.spotActions(), []string{"Move up", "Move down"})
		same(t, "the popover beside it", p.seen().Tip, "")
		var about []string
		p.js(`(function (m, row) {
			return [m.getAttribute("aria-label"), row.getAttribute("aria-haspopup"), row.getAttribute("aria-expanded"), row.getAttribute("aria-keyshortcuts")].concat(Array.from(m.querySelectorAll("button")).map(function (b) {
				return b.querySelector("kbd").textContent + " " + b.getAttribute("aria-keyshortcuts");
			}));
		}(document.querySelector(".bspot-menu"), document.querySelector('[data-key="nav:g703"]')))`, &about)
		same(t, "what the menu says", about, []string{"G703", "menu", "true", "Alt+ArrowUp Alt+ArrowDown", "Alt+↑ Alt+ArrowUp", "Alt+↓ Alt+ArrowDown"})
		p.press("Escape", 0)
		p.focus("after Escape", "nav:g703")
		same(t, "the menu after Escape", p.visible(spotMenu), false)
	}
	p.press("ContextMenu", 0)
	p.become("away")
	p.press("ArrowDown", 0)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.orders("after Move down", gameRows, "KB7, DisplayPad, G703, X570 AORUS MASTER, Everest Max")
	p.focus("after Move down", "nav:g703")
	p.told("after Move down", "G703, 3 of 5")
	for row, want := range map[string][]string{
		keyed("nav:kb7"): {"off Move up", "Move down"}, keyed("nav:everest"): {"Move up", "off Move down"}, spaceRow: {"off Move up", "Move down"}, musicRow: {"Move up", "off Move down"},
	} {
		p.rightClick(row)
		p.forward(time.Second)
		same(t, "the menu of "+row, p.spotActions(), want)
	}
	p.press("Escape", 0)
	for _, key := range []string{"nav:desktop", "nav:new", "nav:settings", "nav:updates", "nav:help"} {
		p.rightClick(keyed(key))
		p.setFocus(keyed(key))
		p.press("F10", withShift)
		p.forward(time.Second)
		same(t, "a menu on "+key, p.visible(spotMenu), false)
	}
	same(t, "the page", p.seen().Page, page)
}

func (p *page) rightClick(selector string) {
	p.t.Helper()
	at := p.middle(selector)
	p.mouse("Moved", at, 0)
	for _, kind := range []string{"mousePressed", "mouseReleased"} {
		p.do("Input.dispatchMouseEvent", object{"type": kind, "button": "right", "clickCount": 1, "x": at.X, "y": at.Y})
	}
}

func (p *page) orderNote(when, want string) {
	p.t.Helper()
	same(p.t, "the line in the sidebar "+when, p.say("#nav > .note.error"), want)
}

func TestOrderThatIsNotSaved(t *testing.T) {
	p := rowsPage(t, screen{})
	p.next("saveOrder", object{"error": noOrder})
	p.setFocus(keyed("nav:g703"))
	p.press("ArrowUp", withAlt)
	p.orders("before the answer", gameRows, "G703, KB7, DisplayPad, X570 AORUS MASTER, Everest Max")
	p.forward(time.Second)
	p.orders("after it failed", gameRows, deviceRows)
	p.focus("after it failed", "nav:g703")
	p.orderNote("after it failed", orderLost)
	p.press("ArrowDown", withAlt)
	p.forward(time.Second)
	p.orderNote("once it went through", "")
	p.orders("once it went through", gameRows, "KB7, DisplayPad, G703, X570 AORUS MASTER, Everest Max")

	p.next("saveOrder", object{"error": noOrder})
	p.setFocus(musicRow)
	p.press("ArrowUp", withAlt)
	p.setFocus(keyed("nav:help"))
	p.forward(time.Second)
	p.orders("after the profiles were not saved", gameRows, "KB7, DisplayPad, G703, X570 AORUS MASTER, Everest Max")
	p.orderNote("after the profiles were not saved", orderLost)
	p.focus("on what was chosen meanwhile", "nav:help")
}

func TestOrderChangedQuickly(t *testing.T) {
	p := rowsPage(t, screen{})
	p.next("saveOrder", object{"wait": true})
	p.setFocus(keyed("nav:everest"))
	for range 4 {
		p.press("ArrowUp", withAlt)
	}
	p.forward(time.Second)
	same(t, "the calls while the first waits", len(p.asked("saveOrder")), 1)
	p.next("saveOrder", object{"error": noOrder})
	p.release("saveOrder", 1)
	p.forward(time.Second)
	same(t, "the calls", p.asked("saveOrder"), []string{
		`saveOrder {"list":"devices","ids":["kb7","g703","displaypad","everest","motherboard"]}`,
		`saveOrder {"list":"devices","ids":["everest","kb7","g703","displaypad","motherboard"]}`,
	})
	p.orders("back at what was saved", gameRows, "KB7, G703, DisplayPad, Everest Max, X570 AORUS MASTER")

	p.fromNow()
	p.next("saveOrder", object{"wait": true, "error": noOrder})
	p.press("ArrowUp", withAlt)
	p.press("ArrowUp", withAlt)
	p.release("saveOrder", 1)
	p.forward(time.Second)
	same(t, "the calls after the first failed", len(p.asked("saveOrder")), 2)
	p.orders("after the second went through", gameRows, "KB7, Everest Max, G703, DisplayPad, X570 AORUS MASTER")
	p.orderNote("after the second went through", "")
}

func TestOlderStateDuringASaveOfTheOrder(t *testing.T) {
	p := rowsPage(t, screen{})
	p.next("saveOrder", object{"wait": true})
	p.setFocus(keyed("nav:g703"))
	p.press("ArrowUp", withAlt)
	p.setFocus(musicRow)
	p.press("ArrowUp", withAlt)
	p.js(`(function (was) { was.games.sort(function (a, b) { return a.id < b.id ? 1 : -1; }); standIn.emit("state", was); }(standIn.state()))`, nil)
	p.become("away")
	p.orders("after a state from before the save", "Desktop, Space Trader, Music, Deep Dive, New", "G703, KB7, DisplayPad, X570 AORUS MASTER, Everest Max")
	p.release("saveOrder", 1)
	p.forward(time.Second)
	p.orders("in the end", "Desktop, Space Trader, Music, Deep Dive, New", "G703, KB7, DisplayPad, X570 AORUS MASTER, Everest Max")
}

func TestOrderWithUnsavedChanges(t *testing.T) {
	p := rowsPage(t, screen{})
	p.visitTab("game:profiles/deep-dive.toml", "")
	p.write("#gp-name", " two")
	p.forward(time.Second)
	bar := p.seen().Bar
	if bar == "" {
		t.Fatal("no change that waits")
	}
	p.js(`window.pageBefore = Array.from(document.querySelectorAll("#main *")), void document.getElementById("main").scrollTo(0, 40)`, nil)
	p.dragRow(musicRow, p.middle(spaceRow), still)
	p.setFocus(keyed("nav:g703"))
	p.press("ArrowUp", withAlt)
	p.forward(time.Second)
	p.orders("after both", "Desktop, Music, Space Trader, Deep Dive, New", "G703, KB7, DisplayPad, X570 AORUS MASTER, Everest Max")
	var now struct {
		Kept bool
		Name string
		Top  int
	}
	p.js(`(function (main) {
		var all = Array.from(main.querySelectorAll("*"));
		return { kept: all.length === pageBefore.length && all.every(function (n) { return pageBefore.indexOf(n) >= 0; }), name: document.getElementById("gp-name").value, top: Math.round(main.scrollTop) };
	}(document.getElementById("main")))`, &now)
	if !now.Kept || now.Name != "Deep Dive two" && now.Name != " twoDeep Dive" && !strings.Contains(now.Name, " two") {
		t.Errorf("the page was drawn again or lost what was typed: %+v", now)
	}
	same(t, "the page", p.seen().Page, "game:profiles/deep-dive.toml")
	same(t, "the save bar", p.seen().Bar, bar)
	same(t, "the dialog", p.seen().dialog(), "")
	same(t, "the other saves", p.asked("saveGameProfile", "gameProfile")[1:], []string{})
}

func (p *page) namesShown(selector string) string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll(`+text(p.t, selector)+`)).filter(testPage.shows).map(function (n) { return n.textContent; })`, &out)
	return strings.Join(out, ", ")
}

func TestOrderOnEveryPage(t *testing.T) {
	p := rowsPage(t, screen{})
	const (
		chips   = "#main .chip:not(.bpages .chip) .name"
		devices = "#main .device-name"
		does    = "#main .gdevice-name"
	)
	move := func(row string) {
		t.Helper()
		p.setFocus(row)
		p.press("ArrowUp", withAlt)
	}
	p.visitTab("settings", "Settings:devices")
	move(keyed("nav:everest"))
	same(t, "Settings while it shows", p.namesShown(devices), "KB7, G703, DisplayPad, Everest Max, X570 AORUS MASTER")
	move(keyed("nav:g703"))
	p.forward(time.Second)
	p.become("away")
	same(t, "Settings after a redraw", p.namesShown(devices), "G703, KB7, DisplayPad, Everest Max, X570 AORUS MASTER")

	for i, at := range []struct{ page, with, without string }{
		{"kb7", "Desktop, Deep Dive, Space Trader", "Desktop, Space Trader, Deep Dive"},
		{"displaypad", "Desktop, Deep Dive, Space Trader, Music", "Desktop, Space Trader, Deep Dive, Music"},
		{"everest", "Desktop, Deep Dive, Space Trader, Music", "Desktop, Space Trader, Deep Dive, Music"},
	} {
		p.visitTab(at.page, "")
		want := []string{at.without, at.with}
		same(t, "the row of "+at.page, p.namesShown(chips), want[i%2])
		move(map[int]string{0: deepRow, 1: spaceRow}[i%2])
		same(t, "the row of "+at.page+" while it shows", p.namesShown(chips), want[1-i%2])
		p.forward(time.Second)
		p.become([]string{calm, "away"}[i%2])
		same(t, "the row of "+at.page+" after a redraw", p.namesShown(chips), want[1-i%2])
	}
	p.visitTab("kb7", "")
	if last := p.namesShown("#main .chip:not(.bpages .chip):last-child"); last != "+" {
		t.Errorf("the row of the KB7 ends with %q", last)
	}
	same(t, "the first place on the KB7", p.asked("saveGameProfile", "saveDeviceProfile"), []string{})

	p.visitTab("game:profiles/music.toml", "")
	same(t, "what each device does", p.namesShown(does), "G703, KB7, DisplayPad")
	move(keyed("nav:displaypad"))
	same(t, "what each device does while it shows", p.namesShown(does), "G703, DisplayPad, KB7")
	p.forward(time.Second)
	p.become("away")
	same(t, "what each device does after a redraw", p.namesShown(does), "G703, DisplayPad, KB7")

	p.visitTab("kb7", "buttons")
	p.click(at(0))
	p.forward(time.Second)
	p.press("F10", withShift)
	p.forward(time.Second)
	p.click(".bspot-menu button:nth-child(3)")
	p.forward(time.Second)
	same(t, "the devices of Copy to...", p.options("dialog[open] select", 0), "DisplayPad, KB7")
	same(t, "the profiles of Copy to...", p.options("dialog[open] select", 1), "Desktop, Deep Dive, Space Trader")
}

func (p *page) options(selector string, i int) string {
	p.t.Helper()
	var out []string
	p.js(fmt.Sprintf(`Array.from(document.querySelectorAll(%s)[%d].options).map(function (o) { return o.label; })`, text(p.t, selector), i), &out)
	return strings.Join(out, ", ")
}

func TestOneRowDoesNotMove(t *testing.T) {
	setup := everestSetup(nil)
	setup["state"] = with(setup["state"], "games", []object{{"id": "profiles/music.toml", "name": "Music", "program": "Music.exe", "kb7": nil, "file": "m"}})
	p := rowsPage(t, screen{setup: setup})
	p.rightClick(musicRow)
	p.setFocus(musicRow)
	p.press("F10", withShift)
	p.press("ArrowUp", withAlt)
	p.forward(time.Second)
	same(t, "a menu", p.visible(spotMenu), false)
	same(t, "a grip", p.visible(musicRow+" .lgrip"), false)
	same(t, "the calls", p.asked("saveOrder"), []string{})
}

func TestGripTakesOnlyTheRoomItNeeds(t *testing.T) {
	p := rowsPage(t, screen{setup: everestSetup(object{"connected": false})})
	label := func(row string) (out struct{ Left, Right float64 }) {
		p.js(`(function (r) { return { left: r.left, right: r.right }; }((function (n) { var g = document.createRange(); g.selectNodeContents(n); return g.getBoundingClientRect(); }(document.querySelector('`+row+` .label')))))`, &out)
		return out
	}
	for _, row := range []string{keyed("nav:g703"), keyed("nav:motherboard"), spaceRow} {
		p.pointAway()
		before := label(row)
		same(t, "a grip without the pointer", p.visible(row+" .lgrip"), false)
		p.hover(row)
		same(t, "a grip under the pointer", p.visible(row+" .lgrip"), true)
		same(t, "the name of "+row, label(row), before)
	}
	p.pointAway()
	p.setFocus(keyed("nav:new"))
	p.press("Tab", 0)
	same(t, "a grip with the focus", p.visible(keyed("nav:kb7")+" .lgrip"), true)
	for _, key := range []string{"nav:desktop", "nav:new", "nav:settings", "nav:updates", "nav:help"} {
		p.hover(keyed(key))
		same(t, "a grip on "+key, p.visible(keyed(key)+" .lgrip"), false)
	}
}

func TestLayoutOfMovingARow(t *testing.T) {
	cases := map[string]screen{}
	for _, theme := range themes {
		for _, width := range []int{180, 232, 480} {
			setup := everestSetup(nil)
			setup["settings"] = object{"sideWidth": width, "sideStatusText": width == 232}
			cases[fmt.Sprintf("%s %d", theme, width)] = screen{theme: theme, width: 1440, height: 900, named: true, setup: setup}
		}
	}
	each(t, cases, func(t *testing.T, s screen) {
		p := rowsPage(t, s)
		p.hover(keyed("nav:displaypad"))
		p.layout(t, t.Name()+" pointed at")
		p.rightClick(keyed("nav:displaypad"))
		p.forward(time.Second)
		p.layout(t, t.Name()+" menu")
		p.press("Escape", 0)
		p.dragRow(keyed("nav:displaypad"), p.middle(keyed("nav:kb7")), func() {
			var is struct {
				Text, Edge float64
				Moves      int
			}
			p.js(`(function (row) {
				var pen = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
				function over(color, back) { pen.fillStyle = back; pen.fillRect(0, 0, 1, 1); pen.fillStyle = color; pen.fillRect(0, 0, 1, 1); return Array.from(pen.getImageData(0, 0, 1, 1).data).slice(0, 3); }
				function light(c) { return c.reduce(function (sum, v, i) { v /= 255; return sum + [0.2126, 0.7152, 0.0722][i] * (v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)); }, 0); }
				function ratio(a, b) { var x = light(a), y = light(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); }
				var side = getComputedStyle(document.querySelector(".side")).backgroundColor, style = getComputedStyle(row);
				var back = over(style.backgroundColor, side);
				return { text: ratio(over(style.color, side), back), edge: ratio(over(style.outlineColor, side), over(side, side)), moves: document.getAnimations().length };
			}(document.querySelector("#nav .drop")))`, &is)
			if is.Text < 4.5 || is.Edge < 3 || is.Moves > 0 {
				t.Errorf("the target: text %.2f, outline %.2f, %d animations", is.Text, is.Edge, is.Moves)
			}
			p.js(`document.querySelector(".nav-carry").style.visibility = "hidden"`, nil)
			p.layout(t, t.Name()+" dragged")
		})
		p.next("saveOrder", object{"error": noOrder})
		p.setFocus(keyed("nav:g703"))
		p.press("ArrowUp", withAlt)
		p.forward(time.Second)
		p.layout(t, t.Name()+" not saved")
	})
}

func TestGripTakesTheRoomOfTheStatusWord(t *testing.T) {
	setup := everestSetup(object{"connected": false})
	setup["settings"] = object{"sideStatusText": true}
	p := rowsPage(t, screen{setup: setup})
	whole := func(when, row string) {
		var cut bool
		p.js(`(function (n) { return n.scrollWidth > n.clientWidth; }(document.querySelector('`+row+` .label')))`, &cut)
		same(t, "the name of "+row+" is cut "+when, cut, false)
	}
	for _, id := range []string{"kb7", "g703", "displaypad", "everest", "motherboard"} {
		row := keyed("nav:" + id)
		p.pointAway()
		whole("without the pointer", row)
		same(t, "a grip without the pointer", p.visible(row+" .lgrip"), false)
		p.hover(row)
		whole("under the pointer", row)
		same(t, "a grip under the pointer", p.visible(row+" .lgrip"), true)
		same(t, "a status word under the pointer", p.visible(row+" .sub"), false)
	}
	p.pointAway()
	same(t, "a status word after the pointer left", p.visible(keyed("nav:everest")+" .sub"), true)
	p.dragRow(keyed("nav:g703"), p.middle(keyed("nav:everest")), func() {
		same(t, "a status word on the target", p.visible(keyed("nav:everest")+" .sub"), true)
		same(t, "a status word on the row that moves", p.visible(keyed("nav:g703")+" .sub"), false)
	})
}

func TestMovingARowInAContrastTheme(t *testing.T) {
	p := rowsPage(t, screen{})
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
	p.hover(keyed("nav:everest"))
	var dots, text, copy, target string
	p.js(`getComputedStyle(document.querySelector('[data-key="nav:everest"] .lgrip')).backgroundImage`, &dots)
	p.js(`(function (n) { n.style.color = "ButtonText"; document.body.appendChild(n); var c = getComputedStyle(n).color; n.remove(); return c; }(document.createElement("i")))`, &text)
	if !strings.Contains(dots, text) {
		t.Errorf("the grip is drawn with %s, without %s", dots, text)
	}
	p.dragRow(keyed("nav:everest"), p.middle(keyed("nav:kb7")), func() {
		p.js(`getComputedStyle(document.querySelector(".nav-carry")).outlineStyle`, &copy)
		p.js(`getComputedStyle(document.querySelector("#nav .drop")).outlineStyle`, &target)
		same(t, "the edge of the copy", copy, "solid")
		same(t, "the edge of the target", target, "dashed")
	})
}
