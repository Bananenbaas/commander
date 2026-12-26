// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"strings"
	"testing"
)

// sidebarTexts are the texts of the sidebar's device marks and their
// popover, as agreed for the sidebar's first step (2026-12-09), each written
// once. The other lines of the popover are Commander's status and error as
// they come with the state. The device's name as it is now comes before
// " not responding", " error" and " not connected" (docs/UI-TEXT.md, "A
// device's name in a text"), and the two lines of advice name it as
// replugHelp makes them.
var sidebarTexts = []string{
	" not responding",
	" error",
	" not connected",
	" not in use by Commander",
	"connected",
}

// replugLines are the two lines of advice for a KB7 that does not respond,
// in the popover and joined in the work dialog.
const replugLines = `return ["Close the menu on " + devicePossessive(id) + " screen.", "If that doesn't help, unplug " + deviceInSentence(id) + " and plug it back in."];`

// sidebarFunc returns the function name of app.js, from its line to the
// closing brace at its indent.
func sidebarFunc(t *testing.T, js, name string) string {
	t.Helper()
	fn := regexp.MustCompile(`(?s)\n  function ` + name + `\([^)]*\) \{\n.*?\n  \}\n`).FindString(js)
	if fn == "" {
		t.Fatalf("app.js has no function %s", name)
	}
	return fn
}

// TestSidebarMarkTexts keeps the texts of the marks and their popover, and
// no other text in the part of app.js that makes them.
func TestSidebarMarkTexts(t *testing.T) {
	for _, text := range sidebarTexts {
		if got := literals(t, "app.js", text); got != 1 {
			t.Errorf("app.js has the text %q %d times, want 1", text, got)
		}
	}
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	if got := strings.Count(js, replugLines); got != 1 {
		t.Errorf("app.js has %s %d times, want 1", replugLines, got)
	}
	a := strings.Index(js, "  // The device marks.")
	b := strings.Index(js, "  function renderNav() {")
	if a < 0 || b < a {
		t.Fatal("app.js lacks the device marks before renderNav")
	}
	// What the part says that is no text: drawings, a class, a key.
	allowed := map[string]bool{"M8 3.5v9M3.5 8h9": true, "M8 2.1 L14.6 13.9 H1.4 Z": true, "pip ring": true, "Escape": true}
	for _, text := range sidebarTexts {
		allowed[text] = true
	}
	for _, w := range statusWords {
		allowed[w.word] = true
	}
	for _, lit := range jsStrings(t, "app.js", js[a:b]) {
		// Words for the reader: a capital, or a space between two words.
		if !regexp.MustCompile(`^[A-Z]|[a-z] [a-z]`).MatchString(lit) || allowed[lit] {
			continue
		}
		t.Errorf("the sidebar's marks say %q, which is not an agreed text", lit)
	}
	// The old wording is gone from the window.
	for _, name := range textPages {
		if strings.Contains(page(t, name), "not answering") {
			t.Errorf("%s still says not answering", name)
		}
	}
}

// TestSidebarMarkRule keeps one rule for the device marks, decided from the
// state's fields and never from its words, and device rows without words of
// their own.
func TestSidebarMarkRule(t *testing.T) {
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	kb7 := sidebarFunc(t, js, "kb7Mark")
	at := 0
	for _, want := range []string{
		// An error that unplugging the KB7 solves: the error's lines, then
		// Commander's advice from the state (control.UnplugTextFor).
		"var unplug = str(kb.unplug);",
		"if (st.failed || unplug) {",
		`var lines = reason ? [deviceName("kb7") + ERROR, reason] : [deviceName("kb7") + ERROR];`,
		`return { kind: "alert", lines: unplug ? lines.concat([unplug]) : lines, word: WORD.error };`,
		`if (st.phase === "applying" || st.reloading) {`,
		`return { kind: "ok" };`,
		"if (kb.rest) {",
		`return { kind: "off", lines: [status], word: WORD.notInUse };`,
		`if (st.phase === "running") {`,
		`var refused = refusedMark("kb7");`,
		"return refused;",
		`if (kb.waiting === "replug") {`,
		`return { kind: "alert", lines: [deviceName("kb7") + NOT_RESPONDING].concat(replugHelp("kb7")), word: WORD.notResponding };`,
		`if (kb.waiting === "keyboard") {`,
		`return { kind: "off", lines: [status], word: WORD.notConnected };`,
		"if (str(kb.waiting)) {",
		`return { kind: "alert", lines: [status], word: WORD.waiting };`,
		"if (kb.connected) {",
		`return { kind: "ok" };`,
		`if (st.phase === "stopped") {`,
		`return { kind: "off", lines: [status], word: WORD.stopped };`,
		`if (st.phase === "resting") {`,
		`return { kind: "off", lines: [status], word: WORD.notInUse };`,
		`return { kind: "off", lines: [status], word: WORD.starting };`,
	} {
		i := strings.Index(kb7[at:], want)
		if i < 0 {
			t.Fatalf("kb7Mark lacks %s after the parts before it", want)
		}
		at += i + len(want)
	}
	// The status is only shown, never read to decide.
	if n := strings.Count(kb7, "st.status"); n != 1 {
		t.Errorf("kb7Mark reads st.status %d times, want once, for its line", n)
	}
	for _, bad := range []string{"indexOf", ".match(", ".test(", "status ===", "startsWith"} {
		if strings.Contains(kb7, bad) {
			t.Errorf("kb7Mark decides from the words: %s", bad)
		}
	}
	refused := sidebarFunc(t, js, "refusedMark")
	for _, want := range []string{
		"var lines = refusedLines(id);",
		`return { kind: "alert", lines: [deviceName(id) + NOT_RESPONDING].concat(lines.slice(1)), word: WORD.notResponding };`,
		`return { kind: "alert", lines: [deviceName(id) + NOT_IN_USE].concat(lines), word: WORD.notInUse };`,
	} {
		if !strings.Contains(refused, want) {
			t.Errorf("refusedMark lacks %s", want)
		}
	}
	mod := sidebarFunc(t, js, "moduleMark")
	for _, want := range []string{"if (d.connected) {", `return { kind: "off", lines: [notConnectedText(str(d.id))], word: WORD.notConnected };`} {
		if !strings.Contains(mod, want) {
			t.Errorf("moduleMark lacks %s", want)
		}
	}
	if strings.Contains(mod, "d.status") || strings.Contains(mod, "d.tone") {
		t.Error("moduleMark reads the module's words")
	}
	// A device another program holds is a triangle with the lines its page
	// registered, by id: the sidebar has no sentence of any device. The
	// DisplayPad's two sentences stand once, in displaypad.js, made with the
	// naming functions the sidebar passes, and its banner joins the same two.
	for _, want := range []string{
		"var held = d.held && window.CommanderHeld ? window.CommanderHeld[str(d.id)] : null;",
		"if (typeof held === \"function\") {\n      held = held(NAMES);\n    }",
		`return { kind: "alert", lines: held, word: WORD.waiting };`,
		"var refused = refusedMark(str(d.id));",
	} {
		if !strings.Contains(mod, want) {
			t.Errorf("moduleMark lacks %s", want)
		}
	}
	if strings.Index(mod, "d.connected") > strings.Index(mod, "d.held") {
		t.Error("moduleMark asks whether the device is held before whether it is connected")
	}
	for _, text := range []string{
		"Base Camp is controlling ",
		"Close Base Camp to use ",
	} {
		if got := literals(t, "displaypad.js", text); got != 1 {
			t.Errorf("displaypad.js has the text %q %d times, want 1", text, got)
		}
		if got := literals(t, "app.js", text); got != 0 {
			t.Errorf("app.js has the text %q %d times, want 0", text, got)
		}
	}
	pad := strings.ReplaceAll(page(t, "displaypad.js"), "\r\n", "\n")
	for _, want := range []string{
		`return ["Base Camp is controlling " + n.inSentence(DEVICE) + ".", "Close Base Camp to use " + n.inSentence(DEVICE) + " in Commander."];`,
		`api.problemNotice(DEVICE, baseCampLines(names))`,
		"window.CommanderHeld[DEVICE] = baseCampLines;",
	} {
		if !strings.Contains(pad, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
	// A device row is one button with its mark and its name, and no words
	// on the right unless the status words are on (TestSidebarStatusWords);
	// the state's words follow the name for a screen reader.
	row := sidebarFunc(t, js, "deviceRow")
	for _, want := range []string{
		`var item = navItem(page, name, "");`,
		"var slot = item.firstChild;",
		// The dot.
		`slot.appendChild(el("span", "pip"));`,
		`item.appendChild(el("span", "sr-only", " " + CONNECTED));`,
		// A ring or a triangle: in the same column of the same button.
		"slot.classList.add(mark.kind);",
		"slot.appendChild(triangleMark(page));",
		`slot.appendChild(el("span", "pip ring"));`,
		`var said = el("span", "sr-only", spoken(name, mark.lines[0]));`,
		"item.appendChild(said);",
		"markTip(item, slot, said, name, mark.lines);",
		"return item;",
	} {
		if !strings.Contains(row, want) {
			t.Errorf("deviceRow lacks %s", want)
		}
	}
	// No button inside or beside the row's button: one Tab stop per row.
	for _, bad := range []string{`el("button"`, "nav-row", "tabIndex", "tabindex", "aria-label"} {
		if strings.Contains(row, bad) {
			t.Errorf("deviceRow has %s", bad)
		}
	}
	if n := strings.Count(js, `el("button", "nav-item")`); n != 2 {
		t.Errorf("app.js makes %d kinds of sidebar row button, want 2 (navItem, helpItem)", n)
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, bad := range []string{".nav-mark-btn", ".nav-row"} {
		if strings.Contains(css, bad) {
			t.Errorf("app.css still styles %s", bad)
		}
	}
	nav := sidebarFunc(t, js, "renderNav")
	if strings.Contains(nav, "d.status") || strings.Contains(nav, "d.tone") || strings.Contains(nav, "restSub") {
		t.Error("renderNav still gives a device row words")
	}
	// Every row has the column for a mark.
	for _, fn := range []string{"navItem", "helpItem"} {
		if !strings.Contains(sidebarFunc(t, js, fn), "b.appendChild(markSlot());") {
			t.Errorf("%s has no column for a mark", fn)
		}
	}
}

// statusWords are the words a device's row may show after its name, with
// the key app.js has for each and the mark it goes with: one fixed list for
// every device (2026-12-11). A green dot has no word; "not in use" goes with
// a ring, and with a triangle for firmware Commander doesn't support.
var statusWords = []struct{ key, word, kind string }{
	{"notResponding", "not responding", "alert"},
	{"error", "error", "alert"},
	{"waiting", "waiting", "alert"},
	{"notConnected", "not connected", "off"},
	{"notInUse", "not in use", "off alert"},
	{"starting", "starting", "off"},
	{"stopped", "stopped", "off"},
}

// TestSidebarStatusWords keeps the status words of the sidebar's device
// rows: a switch on Settings > General, off until switched on, saved as its
// neighbors are; the seven words of one list, each picked with its mark in
// the function that picks the mark, none for a dot; shown only while the
// switch is on, muted after the name, hidden from a screen reader, which
// hears the state once as without the words; and a word that gives way to
// the name and never widens the sidebar.
func TestSidebarStatusWords(t *testing.T) {
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	// The switch, in the form of the two above it, off unless the setting
	// says true.
	set := sidebarFunc(t, js, "settingsPage")
	at := 0
	for _, want := range []string{
		`card.appendChild(toggle("startWithWindows", "Start with Windows", !!s.startWithWindows, "startWithWindows"));`,
		`card.appendChild(toggle("checkUpdates", "Check for updates automatically", !!s.checkUpdates, "checkUpdates"));`,
		`card.appendChild(toggle("sideStatusText", "Show device status as text in the sidebar", !!s.sideStatusText, "sideStatusText"));`,
		"general.appendChild(card);",
	} {
		i := strings.Index(set[at:], want)
		if i < 0 {
			t.Fatalf("the General card lacks %s after the parts before it", want)
		}
		at += i + len(want)
	}
	if got := literals(t, "app.js", "Show device status as text in the sidebar"); got != 1 {
		t.Errorf("app.js has the switch's label %d times, want 1", got)
	}
	if !strings.Contains(js, `sideStatusText: "Could not save",`) {
		t.Error("a failed save of the switch has no lead as its neighbors have")
	}
	if !strings.Contains(sidebarFunc(t, js, "showWords"), "return !!(app.settings && app.settings.sideStatusText === true);") {
		t.Error("showWords is not off until the setting says true")
	}

	// The one list.
	list := regexp.MustCompile(`(?s)\n  var WORD = \{\n(.*?)\n  \};\n`).FindStringSubmatch(js)
	if list == nil {
		t.Fatal("app.js has no list WORD")
	}
	var lines []string
	for _, w := range statusWords {
		lines = append(lines, "    "+w.key+`: "`+w.word+`"`)
	}
	if got, want := list[1], strings.Join(lines, ",\n"); got != want {
		t.Errorf("WORD is\n%s\nwant\n%s", got, want)
	}
	// Each word with its mark, in the functions that pick the mark, and
	// nowhere else.
	marks := sidebarFunc(t, js, "refusedMark") + sidebarFunc(t, js, "kb7Mark") + sidebarFunc(t, js, "moduleMark")
	pair := regexp.MustCompile(`return \{ kind: "(\w+)", [^}]*?word: WORD\.(\w+) \};`)
	used := map[string]bool{}
	for _, m := range pair.FindAllStringSubmatch(marks, -1) {
		used[m[2]] = true
		for _, w := range statusWords {
			if w.key == m[2] && !strings.Contains(w.kind, m[1]) {
				t.Errorf("the word %q goes with the mark %q, want %q", w.word, m[1], w.kind)
			}
		}
	}
	for _, w := range statusWords {
		if !used[w.key] {
			t.Errorf("no state gives the word %q", w.word)
		}
	}
	if n, m := strings.Count(marks, "return {"), len(pair.FindAllString(marks, -1)); n-m != strings.Count(marks, `return { kind: "ok" };`) {
		t.Errorf("%d marks, %d with a word: every ring and triangle needs one, a dot none", n, m)
	}
	if strings.Count(js, "WORD.") != len(pair.FindAllString(marks, -1)) {
		t.Error("a status word is picked outside refusedMark, kb7Mark and moduleMark")
	}

	// The row: the word only while the switch is on, after the name, hidden
	// from a screen reader; the spoken state stays as it was.
	row := sidebarFunc(t, js, "deviceRow")
	at = 0
	for _, want := range []string{
		`var item = navItem(page, name, "");`,
		"if (mark.word && showWords()) {",
		`var word = el("span", "sub", mark.word);`,
		"word.title = mark.word;",
		`word.setAttribute("aria-hidden", "true");`,
		"item.appendChild(word);",
		`if (mark.kind === "ok") {`,
		`item.appendChild(el("span", "sr-only", " " + CONNECTED));`,
		`var said = el("span", "sr-only", spoken(name, mark.lines[0]));`,
	} {
		i := strings.Index(row[at:], want)
		if i < 0 {
			t.Fatalf("deviceRow lacks %s after the parts before it", want)
		}
		at += i + len(want)
	}
	if strings.Contains(js, "tipSaid.textContent = mark.word") || strings.Contains(sidebarFunc(t, js, "spoken"), "word") {
		t.Error("the spoken state takes the word")
	}

	// The look: muted, small, cut with an ellipsis, taking only what the
	// name leaves; nothing in it sets a width.
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".nav-item:has(.sub) .label { flex: 0 1 auto; }",
		".nav-item .sub {\n  flex: 1 1 0;\n  min-width: 0;\n  overflow: hidden;\n  text-overflow: ellipsis;\n  white-space: nowrap;\n  text-align: right;\n  font-size: var(--t-note);\n  color: var(--text-muted);\n}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestSidebarPopover keeps the one popover of the sidebar's marks: an
// element of its own in the body, a tooltip that describes the row it is
// open for while it shows. It opens when the row gets the keyboard's focus
// and when the pointer is over the mark, never because of a click; it
// closes on Escape, when the row loses the focus and when the pointer
// leaves the mark, and only for its own row. It stands beside the sidebar
// and never over it.
func TestSidebarPopover(t *testing.T) {
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	if n := strings.Count(js, `el("div", "nav-tip")`); n != 1 {
		t.Errorf("app.js makes %d popovers, want one", n)
	}
	for _, want := range []string{
		`tip.setAttribute("role", "tooltip");`,
		"document.body.appendChild(tip);",
		`row.setAttribute("aria-describedby", tip.id);`,
		`row.removeAttribute("aria-describedby");`,
		`var kids = [el("strong", "", lines[0])];`,
		"var left = side.right + 12;",
		"var top = Math.max(8, Math.min(mid - h / 2, window.innerHeight - h - 8));",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	mt := sidebarFunc(t, js, "markTip")
	for _, want := range []string{
		// Keyboard focus opens it; the redraw's refocus keeps what was.
		"if (refocusKey === key) {",
		"kbKey = row.matches(\":focus-visible\") ? key : \"\";",
		// A real blur ends the keyboard's popover and its dismissal; the
		// redraw's is none.
		"if (redrawing || !row.isConnected) {\n        return;\n      }\n      if (kbKey === key) {\n        kbKey = \"\";\n      }\n      if (dismissed === key) {\n        dismissed = \"\";\n      }",
		`if (e.key === "Escape" && !tip.hidden) {`,
		"dismissTip();",
		// The pointer over the mark opens it; leaving closes only its own.
		"slot.addEventListener(\"mouseenter\", function () {\n      keepOpen();\n      hoverKey = key;\n      syncTip();",
		"slot.addEventListener(\"mouseleave\", function () {\n      if (hoverKey === key) {\n        closeLater();",
	} {
		if !strings.Contains(mt, want) {
			t.Errorf("markTip lacks %s", want)
		}
	}
	// Who has the popover is remembered, not read again from the focus: the
	// pointer's row first, else the keyboard's while it has the focus and
	// was not dismissed. A redraw refreshes it and never cancels a close.
	sync := sidebarFunc(t, js, "syncTip")
	for _, want := range []string{
		"if (hoverKey) {",
		"var k = kbKey && kbKey !== dismissed ? rowOf(kbKey) : null;",
		"if (k && k.tipLines && document.activeElement === k) {",
	} {
		if !strings.Contains(sync, want) {
			t.Errorf("syncTip lacks %s", want)
		}
	}
	for _, fn := range []string{"syncTip", "showTip", "hideTip", "placeTip", "replaceNav"} {
		body := sidebarFunc(t, js, fn)
		for _, bad := range []string{"clearTimeout", "keepOpen", ":focus-visible"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s has %s", fn, bad)
			}
		}
	}
	if !strings.Contains(sidebarFunc(t, js, "renderNav"), "replaceNav(kids);") {
		t.Error("renderNav does not make the sidebar through replaceNav")
	}
	// Escape dismisses the keyboard's row only when the popover it closed was
	// that row's, and the dismissal ends once that row has no focus (also
	// when it became a dot or went away), except while a redraw gives the
	// focus back.
	dis := sidebarFunc(t, js, "dismissTip")
	if !strings.Contains(dis, "if (kbKey && tipKey === kbKey) {") || !strings.Contains(dis, "dismissed = kbKey;") || !strings.Contains(dis, "hoverKey = \"\";") {
		t.Errorf("dismissTip %q does not dismiss only the keyboard's own popover", dis)
	}
	if !strings.Contains(sync, "if (dismissed && refocusKey !== dismissed && document.activeElement !== rowOf(dismissed)) {\n      dismissed = \"\";") {
		t.Error("syncTip keeps a dismissal for a row without the focus")
	}
	if !strings.Contains(sidebarFunc(t, js, "replaceNav"), "          kbKey = \"\";\n        }\n        syncTip();") {
		t.Error("replaceNav does not settle the popover once the focus is back")
	}
	// The state follows the name without the name again.
	sp := sidebarFunc(t, js, "spoken")
	if !strings.Contains(sp, "if (line.indexOf(name + \" \") === 0) {\n      return \" \" + line.slice(name.length + 1);") {
		t.Errorf("spoken %q repeats the device's name", sp)
	}
	if !strings.Contains(sidebarFunc(t, js, "drawNavStatus"), "row.tipSaid.textContent = spoken(row.tipName, mark.lines[0]);") {
		t.Error("drawNavStatus does not say the state as the row does")
	}
	for _, bad := range []string{`"click"`, `"mousedown"`, `"pointerdown"`} {
		if strings.Contains(mt, bad) {
			t.Errorf("markTip opens the popover on %s", bad)
		}
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	tip := regexp.MustCompile(`(?s)\n\.nav-tip \{.*?\}`).FindString(css)
	for _, want := range []string{"position: fixed;", "color: var(--text);", "background: var(--bg-raised);"} {
		if !strings.Contains(tip, want) {
			t.Errorf(".nav-tip %q lacks %s", tip, want)
		}
	}
}

// TestSidebarFoot keeps the foot of the sidebar: under the status, GitHub's
// mark as a button named "Commander on GitHub", with the same words as its
// hover text, that makes only the
// openProject call (Commander has the address; the page names none), the
// version, which left the Updates row, and "update available" beside it while
// an update is on offer. Its nodes are made once, so a redraw keeps the
// focus, and what does not fit is cut, with the whole text in its title.
func TestSidebarFoot(t *testing.T) {
	html := page(t, "index.html")
	status := strings.Index(html, `<div class="runstate" role="status">`)
	foot := strings.Index(html, `<div class="side-foot" id="foot"></div>`)
	if status < 0 || foot < status || foot > strings.Index(html, "</aside>") {
		t.Error("index.html has no foot under the status at the end of the sidebar")
	}
	for _, text := range []string{"update available", "Commander on GitHub"} {
		if got := literals(t, "app.js", text); got != 1 {
			t.Errorf("app.js has the text %q %d times, want 1", text, got)
		}
	}
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		`var footLink = el("button", "foot-link");`,
		// One text names the mark and is its hover text.
		`var ON_GITHUB = "Commander on GitHub";`,
		`footLink.setAttribute("aria-label", ON_GITHUB);`,
		`footLink.title = ON_GITHUB;`,
		`run("openProject", "openProject", undefined, function () {});`,
		`footUpdate.title = UPDATE_READY;`,
		// An update found in the background reaches the foot and the row.
		"if (m.event === \"update\" && m.data && typeof m.data === \"object\") {\n        setUpdate(m.data);\n        if (app.started) {\n          render();",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	if got := strings.Count(js, `run("openProject"`); got != 1 {
		t.Errorf("app.js makes the openProject call %d times, want 1", got)
	}
	fn := sidebarFunc(t, js, "renderFoot")
	for _, want := range []string{
		"footVersion.textContent = version;",
		"footVersion.title = version;",
		"var offer = updateOffered();",
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("renderFoot lacks %s", want)
		}
	}
	for _, bad := range []string{"el(", "replaceChildren", "innerHTML"} {
		if strings.Contains(fn, bad) {
			t.Errorf("renderFoot makes its nodes anew: %s", bad)
		}
	}
	if strings.Contains(sidebarFunc(t, js, "renderNav"), "st.version") {
		t.Error("renderNav still shows the version in a row")
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	cut := regexp.MustCompile(`(?s)\n\.foot-version,\n\.foot-update \{.*?\}`).FindString(css)
	for _, want := range []string{"min-width: 0;", "overflow: hidden;", "text-overflow: ellipsis;", "white-space: nowrap;"} {
		if !strings.Contains(cut, want) {
			t.Errorf(".foot-version, .foot-update %q lacks %s", cut, want)
		}
	}
	if strings.Contains(regexp.MustCompile(`(?s)\n\.side-foot \{.*?\}`).FindString(css), "\n  width:") {
		t.Error(".side-foot sets a width")
	}
}

// TestSidebarIcons keeps the icons of "+ New", Settings, Updates and Help in
// the column of the marks, all put there by iconRow, and the dot of an
// update on offer on the download arrow, which does not move.
func TestSidebarIcons(t *testing.T) {
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	nav := sidebarFunc(t, js, "renderNav")
	for _, want := range []string{
		`kids.push(iconRow(navItem("new", "New", ""), plusMark()));`,
		`kids.push(attention.settingsRow(iconRow(navItem("settings", "Settings", ""), gearMark())));`,
		`kids.push(iconRow(navItem("updates", "Updates", ""), updatesMark(updateOffered())));`,
		`kids.push(iconRow(helpItem(), helpMark()));`,
	} {
		if !strings.Contains(nav, want) {
			t.Errorf("renderNav lacks %s", want)
		}
	}
	if n := strings.Count(js, `classList.add("icon")`); n != 1 {
		t.Errorf("app.js marks an icon in %d places, want 1 (iconRow)", n)
	}
	if !strings.Contains(sidebarFunc(t, js, "iconRow"), "item.firstChild.appendChild(icon);") {
		t.Error("iconRow does not put the icon in the row's column")
	}
	if !strings.Contains(sidebarFunc(t, js, "updatesMark"), "s.appendChild(attention.dot());") {
		t.Error("updatesMark has no dot for an update on offer")
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".nav-mark .offer-dot { fill: var(--warm); }",
		".nav-item[aria-current=\"page\"] .nav-mark .offer-dot { fill: var(--warm-on-glow); }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
	for _, line := range strings.Split(css, "\n") {
		if strings.Contains(line, "offer-dot") && strings.Contains(line, "animation") {
			t.Errorf("the dot of an update on offer moves: %s", line)
		}
	}
}

// TestSidebarActiveProfile keeps the mark of the active game profile: a bar
// in the column of the marks, never a dot, with the word "active" for a
// screen reader and as the bar's title, and no word beside the name.
func TestSidebarActiveProfile(t *testing.T) {
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	nav := sidebarFunc(t, js, "renderNav")
	for _, want := range []string{
		`kids.push(profileRow("desktop", str(desk.name) || "Desktop", onDesktop));`,
		`kids.push(profileRow("game:" + str(g.id), gameName(g), i === active));`,
	} {
		if !strings.Contains(nav, want) {
			t.Errorf("renderNav lacks %s", want)
		}
	}
	if strings.Contains(nav, `"active" : ""`) {
		t.Error("renderNav still puts the word active beside a name")
	}
	row := sidebarFunc(t, js, "profileRow")
	for _, want := range []string{
		`var item = navItem(page, name, "");`,
		"slot.title = ACTIVE;",
		`slot.appendChild(el("span", "bar"));`,
		`item.appendChild(el("span", "sr-only", " " + ACTIVE));`,
	} {
		if !strings.Contains(row, want) {
			t.Errorf("profileRow lacks %s", want)
		}
	}
	if strings.Contains(row, "pip") {
		t.Error("profileRow uses the device dot")
	}
	if got := literals(t, "app.js", "active"); got != 1 {
		t.Errorf("app.js has the text %q %d times, want 1", "active", got)
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	bar := regexp.MustCompile(`(?s)\n\.nav-mark \.bar \{.*?\}`).FindString(css)
	for _, want := range []string{"width: 3px;", "height: 16px;", "background: var(--link);"} {
		if !strings.Contains(bar, want) {
			t.Errorf(".nav-mark .bar %q lacks %s", bar, want)
		}
	}
	if !strings.Contains(css, ".nav-item[aria-current=\"page\"] .nav-mark .bar { background: var(--link-on-glow); }") {
		t.Error("the bar keeps the link color on the glow")
	}
}

// TestSidebarWidth keeps the sidebar's draggable edge in the form of VS
// Code's and Explorer's side panes: a separator over the right edge with the
// resize cursor and nothing to see, reachable by Tab, with its value and
// limits for a screen reader; the pointer drags it, the arrow keys, Home
// and End move it, a double click puts the default back. The width comes
// from Commander's settings and is saved there when the drag or the key is
// let go, never while it moves.
func TestSidebarWidth(t *testing.T) {
	html := page(t, "index.html")
	if !strings.Contains(html, `<div class="side-grip" id="side-grip" role="separator" aria-orientation="vertical" tabindex="0"></div>`) {
		t.Error("index.html has no separator on the sidebar's edge")
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	grip := regexp.MustCompile(`(?s)\n\.side-grip \{.*?\}`).FindString(css)
	for _, want := range []string{"position: absolute;", "cursor: col-resize;"} {
		if !strings.Contains(grip, want) {
			t.Errorf(".side-grip %q lacks %s", grip, want)
		}
	}
	for _, bad := range []string{"background", "border"} {
		if strings.Contains(grip, bad) {
			t.Errorf(".side-grip %q can be seen: %s", grip, bad)
		}
	}
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		`var SIDE_GRIP_NAME = "Sidebar width";`,
		`sideGrip.setAttribute("aria-label", SIDE_GRIP_NAME);`,
		`sideGrip.setAttribute("aria-valuenow", String(sideW.shown));`,
		`sideGrip.setAttribute("aria-valuemin", String(sideW.min));`,
		`sideGrip.setAttribute("aria-valuemax", String(sideMax()));`,
		`document.documentElement.style.setProperty("--side-w", sideW.shown + "px");`,
		`sideGrip.setPointerCapture(e.pointerId);`,
		`sideGrip.addEventListener("pointerup", endDrag);`,
		`sideGrip.addEventListener("dblclick", function () {`,
		`call("saveSettings", { sideWidth: sideW.shown })`,
		"sideFromSettings(result);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	move := regexp.MustCompile(`(?s)sideGrip\.addEventListener\("pointermove", function \(e\) \{.*?\n    \}\);`).FindString(js)
	keys := regexp.MustCompile(`(?s)sideGrip\.addEventListener\("keydown", function \(e\) \{.*?\n    \}\);`).FindString(js)
	if move == "" || keys == "" {
		t.Fatal("app.js has no pointer move or key handler for the separator")
	}
	for _, h := range []string{move, keys} {
		if strings.Contains(h, "saveSide") || strings.Contains(h, "saveSettings") {
			t.Errorf("the separator saves while it moves: %q", h)
		}
	}
	if !strings.Contains(keys, "ArrowLeft: sideW.shown - SIDE_STEP, ArrowRight: sideW.shown + SIDE_STEP, Home: sideW.min, End: sideMax()") {
		t.Errorf("the separator's keys %q", keys)
	}
	// Ctrl, Alt and Meta with a key are left to whoever else takes them.
	if !strings.Contains(keys, "if (e.ctrlKey || e.altKey || e.metaKey) {\n        return;\n      }") {
		t.Errorf("the separator's keys do not skip Ctrl, Alt and Meta: %q", keys)
	}
	// The width the page starts from is start.css's, there before any call.
	if !strings.Contains(js, `var startSide = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--side-w"), 10);`) {
		t.Error("app.js does not start from the width start.css sets")
	}
	// During a drag the document selects no text and has the resize cursor,
	// until the drag ends.
	for _, want := range []string{
		`s.cursor = on ? "col-resize" : "";`,
		`s.userSelect = on ? "none" : "";`,
		"sideW.dragging = true;\n      dragStyle(true);",
		"sideW.dragging = false;\n      dragStyle(false);\n      saveSide();",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	// Escape ends a drag at the width it started from, without a save.
	esc := regexp.MustCompile(`(?s)window\.addEventListener\("keydown", function \(e\) \{\n      if \(!sideW\.dragging \|\| e\.key !== "Escape"\) \{.*?\n    \}, true\);`).FindString(js)
	if esc == "" || !strings.Contains(esc, "sideW.want = dragWant;") || !strings.Contains(esc, "dragStyle(false);") {
		t.Errorf("app.js has no Escape that puts the drag's start back: %q", esc)
	}
	if strings.Contains(esc, "saveSide") || strings.Contains(esc, "saveSettings") {
		t.Errorf("Escape saves the width: %q", esc)
	}
	// Leaving the separator keeps what the keys did; a failed save is tried
	// again at the next release, also of the same width.
	blur := regexp.MustCompile(`(?s)sideGrip\.addEventListener\("blur", function \(\) \{.*?\n    \}\);`).FindString(js)
	if !strings.Contains(blur, "saveSide();") {
		t.Errorf("the separator does not save when it loses the focus: %q", blur)
	}
	// A focus that only passes by saves nothing: the width shown can be below
	// the width kept, and saving it would lose the kept one.
	if !strings.Contains(blur, "sideW.keyed") || !strings.Contains(keys, "sideW.keyed = true;") {
		t.Errorf("the separator saves on blur without a key having changed the width: %q", blur)
	}
	if !strings.Contains(js, `sideGrip.addEventListener("focus", function () {`+"\n      sideW.keyed = false;") {
		t.Error("app.js does not clear the key mark when the separator gets the focus")
	}
	for _, want := range []string{"if (sideW.shown === sideW.saved && !sideW.failed) {", "sideW.failed = true;"} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
}

// TestSidebarMarkLook keeps the three marks apart by shape, in colors of
// the window, and the triangle's three pulses in CSS, which a redraw goes
// on with and which users who asked Windows for less motion do not get.
func TestSidebarMarkLook(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".nav-mark.ok { color: var(--ok); }",
		".nav-item[aria-current=\"page\"] .nav-mark.icon { color: var(--link-on-glow); }",
		"  border: 2px solid currentColor;",
		"  --a0: var(--warm);\n  --a1: var(--bad);",
		"  --a0: var(--warm-on-glow);\n  --a1: var(--bad-on-glow);",
		"@keyframes mark-pulse {\n  0%, 100% { color: var(--a0); }\n  50% { color: var(--a1); }\n}",
		"@media (prefers-reduced-motion: no-preference) {\n  .nav-mark.pulse .sign {\n    animation: mark-pulse 1.6s cubic-bezier(0.45, 0, 0.55, 1) var(--pulse-at, 0ms) 3;\n  }\n}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
	pip := regexp.MustCompile(`(?s)\n\.pip \{.*?\}`).FindString(css)
	if !strings.Contains(pip, "width: 10px;") || !strings.Contains(pip, "height: 10px;") {
		t.Errorf(".pip %q is not 10 px", pip)
	}
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	row := sidebarFunc(t, js, "deviceRow")
	for _, want := range []string{
		"attention.pulse(slot, page, mark.lines[0]);",
		"attention.still(page);",
	} {
		if !strings.Contains(row, want) {
			t.Errorf("deviceRow lacks %s", want)
		}
	}
	attention := page(t, "attention.js")
	for _, want := range []string{
		`return o.svgEl("circle", { "class": "offer-dot", cx: "13.4", cy: "2.9", r: "2.9" });`,
		"if (!from || from.label !== label) {",
		`slot.style.setProperty("--pulse-at", "-" + gone + "ms");`,
	} {
		if !strings.Contains(attention, want) {
			t.Errorf("attention.js lacks %s", want)
		}
	}
	for _, bad := range []string{"setTimeout", "setInterval", "requestAnimationFrame"} {
		if strings.Contains(row, bad) || strings.Contains(attention, bad) {
			t.Errorf("the pulse is timed with %s", bad)
		}
	}
}
