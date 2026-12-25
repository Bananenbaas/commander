// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

const keyboardStandIn = `
var on = {}, timers = {}, lastTimer = 0, now = 1000;
function listen(type, fn) { (on[type] = on[type] || []).push(fn); }
function unlisten(type, fn) { on[type] = (on[type] || []).filter(function (f) { return f !== fn; }); }
function fire(type, e) { (on[type] || []).slice().forEach(function (f) { f(e); }); }
var window = { addEventListener: listen, removeEventListener: unlisten };
var document = window;
document.querySelector = function () { return null; };
function setTimeout(fn, ms) { timers[++lastTimer] = { fn: fn, at: now + ms }; return lastTimer; }
function clearTimeout(id) { delete timers[id]; }
function pass(ms) {
  var end = now + ms;
  for (;;) {
    var next = Object.keys(timers).filter(function (id) { return timers[id].at <= end; }).sort(function (a, b) {
      return timers[a].at - timers[b].at;
    })[0];
    if (!next) { break; }
    var timer = timers[next];
    delete timers[next];
    now = timer.at;
    timer.fn();
  }
  now = end;
}
`

const pressAndRecord = `
var FLAGS = { Control: "ctrlKey", Shift: "shiftKey", Alt: "altKey", Meta: "metaKey" };
function record(script, options) {
  var steps = [], down = {}, lifted = {}, stopped = 0;
  var rec = window.CommanderKeys.recorder({
    oneChord: options.oneChord,
    onDone: function (s) { steps = steps.concat(s); },
    onStop: function () { stopped++; }
  });
  function key(type, code, repeat) {
    var numpad = /^Numpad(\d|Decimal)$/.test(code);
    var e = { type: type, code: code, repeat: !!repeat, timeStamp: now, kept: false,
      key: numpad ? (Object.keys(lifted).length ? "ArrowLeft" : "4") : code,
      preventDefault: function () { e.kept = true; }, stopPropagation: function () {} };
    Object.keys(FLAGS).forEach(function (m) { e[FLAGS[m]] = !!(down[m + "Left"] || down[m + "Right"]); });
    if (down.AltRight && down.ControlLeft && !/^(Control|Alt)/.test(code)) {
      e.ctrlKey = e.altKey = false;
    }
    fire(type, e);
    if (rec.running() && !e.kept) { steps.push({ keys: [code + " reached the window"] }); }
  }
  rec.start();
  script.split(" ").forEach(function (s, i, all) {
    var code = s.slice(1);
    if (/^[-+*]/.test(s) && !(/^\+Numpad/.test(s) && /^</.test(all[i - 1]))) { pass(30); }
    if (s[0] === "+") { down[code] = true; key("keydown", code); }
    if (s[0] === "*") { key("keydown", code, true); }
    if (s[0] === "-") { delete down[code]; key("keyup", code); }
    if (s[0] === "^") { delete down[code]; }
    if (s[0] === "<") { delete down[code]; lifted[code] = true; key("keyup", code); }
    if (s[0] === "{") { delete down[code]; lifted[code] = true; }
    if (s[0] === ">") { down[code] = true; delete lifted[code]; key("keydown", code); }
    if (s[0] === "~") { pass(Number(code)); }
    if (s === "!blur") { fire("blur", {}); }
    if (s === "!idle") { pass(10000); }
    if (s === "!show") { steps.push({ keys: ["(" + rec.chord().join("+") + ")"] }); }
  });
  rec.stop();
  if (stopped !== 1) { steps.push({ keys: ["stopped " + stopped + " times"] }); }
  return steps.map(function (s) { return s.keys ? s.keys.join("+") : "wait " + s.waitMs; }).join(", ");
}
`

func recordKeys(t *testing.T, oneChord bool, scripts []string) []string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	asks, err := json.Marshal(scripts)
	if err != nil {
		t.Fatal(err)
	}
	options, err := json.Marshal(map[string]bool{"oneChord": oneChord})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader("(function () {" + keyboardStandIn + page(t, "keys.js") + pressAndRecord +
		"console.log(JSON.stringify(" + string(asks) + ".map(function (s) { return record(s, " + string(options) + "); })));\n})();\n")
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("keys.js: %v\n%s", err, raw)
	}
	var got []string
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("keys.js gave %s (%v)", raw, err)
	}
	return got
}

type recordCase struct{ name, press, want string }

func checkRecording(t *testing.T, oneChord bool, cases []recordCase) {
	t.Helper()
	var scripts []string
	for _, c := range cases {
		scripts = append(scripts, c.press)
	}
	got := recordKeys(t, oneChord, scripts)
	if len(got) != len(cases) {
		t.Fatalf("%d answers for %d cases", len(got), len(cases))
	}
	for i, c := range cases {
		if got[i] != c.want {
			t.Errorf("%s: %q, want %q", c.name, got[i], c.want)
		}
	}
}

func TestRecordingKeepsEveryKeyPressed(t *testing.T) {
	checkRecording(t, false, []recordCase{
		{"one after the other", "+KeyA -KeyA +KeyS -KeyS", "A, S"},
		{"a pause", "+KeyA -KeyA ~500 +KeyS -KeyS", "A, wait 530, S"},
		{"Ctrl held for D, D, W", "+ControlLeft +KeyD -KeyD +KeyD -KeyD +KeyW -KeyW -ControlLeft", "LCtrl+D, LCtrl+D, LCtrl+W"},
		{"Ctrl held through a pause", "+ControlLeft +KeyD -KeyD ~500 +KeyD -KeyD -ControlLeft", "LCtrl+D, wait 530, LCtrl+D"},
		{"right Ctrl held", "+ControlRight +KeyD -KeyD +KeyD -KeyD -ControlRight", "RCtrl+D, RCtrl+D"},
		{"right Alt held", "+AltRight +Digit1 -Digit1 +Digit1 -Digit1 -AltRight", "RAlt+1, RAlt+1"},
		{"both Shifts held", "+ShiftLeft +ShiftRight +KeyA -KeyA +KeyA -KeyA -ShiftRight -ShiftLeft", "LShift+RShift+A, LShift+RShift+A"},
		{"Windows key held", "+MetaLeft +KeyE -KeyE +KeyD -KeyD -MetaLeft", "LWin+E, LWin+D"},
		{"Shift added and let go", "+ControlLeft +KeyD -KeyD +ShiftLeft +KeyW -KeyW -ShiftLeft +KeyD -KeyD -ControlLeft", "LCtrl+D, LCtrl+LShift+W, LCtrl+D"},
		{"from Ctrl to Shift with both down for a moment", "+ControlLeft +KeyC -KeyC +ShiftLeft -ControlLeft +KeyA -KeyA -ShiftLeft", "LCtrl+C, LShift+A"},
		{"Ctrl let go before the second key", "+ControlLeft +KeyC -KeyC +KeyV -ControlLeft -KeyV", "LCtrl+C, LCtrl+V"},
		{"W held for Space, Space", "+KeyW +Space -Space +Space -Space -KeyW", "W+Space, Space"},
		{"a key Commander can't press", "+ControlLeft +ContextMenu -ContextMenu +KeyD -KeyD -ControlLeft", "LCtrl+D"},
	})
}

func TestRecordingKeepsACombinationOneStep(t *testing.T) {
	checkRecording(t, false, []recordCase{
		{"S let go first", "+ControlLeft +ShiftLeft +KeyS -KeyS -ShiftLeft -ControlLeft", "LCtrl+LShift+S"},
		{"Ctrl let go first", "+ControlLeft +ShiftLeft +KeyS -ControlLeft -ShiftLeft -KeyS", "LCtrl+LShift+S"},
		{"W and Shift", "+KeyW +ShiftLeft -ShiftLeft -KeyW", "W+LShift"},
		{"W and Shift, W let go first", "+KeyW +ShiftLeft -KeyW -ShiftLeft", "W+LShift"},
		{"Shift alone", "+ShiftLeft -ShiftLeft", "LShift"},
		{"two modifiers alone", "+ControlLeft +ShiftLeft -ControlLeft -ShiftLeft", "LCtrl+LShift"},
		{"two letters", "+KeyA +KeyS -KeyA -KeyS", "A+S"},
		{"letters typed over one another", "+KeyA +KeyS -KeyA +KeyD -KeyS -KeyD", "A+S, D"},
		{"AltGr", "+ControlLeft +AltRight +KeyE -KeyE -ControlLeft -AltRight", "LCtrl+RAlt+E"},
		{"AltGr let go first", "+ControlLeft +AltRight +KeyE -ControlLeft -AltRight -KeyE", "LCtrl+RAlt+E"},
		{"AltGr held", "+ControlLeft +AltRight +KeyE -KeyE +KeyE -KeyE -ControlLeft -AltRight", "LCtrl+RAlt+E, LCtrl+RAlt+E"},
	})
}

func TestRecordingANumpadKeyWithShift(t *testing.T) {
	checkRecording(t, false, []recordCase{
		{"Ctrl+Shift+Num 4", "+ControlLeft +ShiftLeft <ShiftLeft +Numpad4 -Numpad4 >ShiftLeft -ShiftLeft -ControlLeft", "LCtrl+LShift+Num4"},
		{"Shift not heard to come up", "+ControlLeft +ShiftLeft {ShiftLeft +Numpad4 -Numpad4 >ShiftLeft -ShiftLeft -ControlLeft", "LCtrl+LShift+Num4"},
		{"with Alt too", "+ControlLeft +AltLeft +ShiftLeft <ShiftLeft +Numpad0 -Numpad0 >ShiftLeft -ShiftLeft -AltLeft -ControlLeft", "LCtrl+LAlt+LShift+Num0"},
		{"Shift only", "+ShiftLeft <ShiftLeft +Numpad4 -Numpad4 >ShiftLeft -ShiftLeft", "LShift+Num4"},
		{"right Shift, the decimal key", "+ShiftRight <ShiftRight +NumpadDecimal -NumpadDecimal >ShiftRight -ShiftRight", "RShift+NumDecimal"},
		{"both Shifts", "+ShiftLeft +ShiftRight <ShiftLeft <ShiftRight +Numpad4 -Numpad4 >ShiftLeft >ShiftRight -ShiftRight -ShiftLeft", "LShift+RShift+Num4"},
		{"Shift held for two of them", "+ShiftLeft <ShiftLeft +Numpad4 -Numpad4 >ShiftLeft <ShiftLeft +Numpad5 -Numpad5 >ShiftLeft -ShiftLeft", "LShift+Num4, LShift+Num5"},
		{"the numpad key repeats", "+ShiftLeft <ShiftLeft +Numpad4 *Numpad4 *Numpad4 -Numpad4 >ShiftLeft -ShiftLeft", "LShift+Num4"},
		{"then a letter", "+ShiftLeft <ShiftLeft +Numpad4 -Numpad4 >ShiftLeft +KeyA -KeyA -ShiftLeft", "LShift+Num4, LShift+A"},
		{"Shift let go before it", "+ShiftLeft -ShiftLeft +Numpad4 -Numpad4", "LShift, Num4"},
	})
	checkRecording(t, true, []recordCase{
		{"one step, Ctrl+Shift+Num 4", "+ControlLeft +ShiftLeft <ShiftLeft +Numpad4 -Numpad4 >ShiftLeft -ShiftLeft -ControlLeft", "LCtrl+LShift+Num4"},
		{"one step, Shift+Num 4", "+ShiftLeft <ShiftLeft +Numpad4 -Numpad4 >ShiftLeft -ShiftLeft", "LShift+Num4"},
	})
}

func TestRecordingEndsAShiftOfItsOwn(t *testing.T) {
	for _, oneChord := range []bool{false, true} {
		checkRecording(t, oneChord, []recordCase{
			{"after a moment", "+ShiftLeft -ShiftLeft ~100 !show", "LShift, ()"},
			{"on stop", "+ShiftLeft -ShiftLeft", "LShift"},
			{"the focus goes", "+ShiftLeft -ShiftLeft !blur", "LShift"},
		})
	}
	checkRecording(t, false, []recordCase{
		{"Shift let go, Ctrl still down", "+ShiftLeft +KeyA -KeyA +ControlLeft -ShiftLeft", "LShift+A, LCtrl"},
	})
}

func TestRecordingAPause(t *testing.T) {
	checkRecording(t, false, []recordCase{
		{"Ctrl held after the step", "+ControlLeft +KeyD -KeyD ~2000 -ControlLeft +KeyA -KeyA", "LCtrl+D, wait 2060, A"},
		{"a key held after the step", "+KeyW +Space -Space ~2000 -KeyW +KeyF -KeyF", "W+Space, wait 2060, F"},
		{"before and after a combination", "+KeyA -KeyA ~1000 +ControlLeft +ShiftLeft +KeyS -KeyS -ShiftLeft ~1500 -ControlLeft ~200 +KeyD -KeyD", "A, wait 1030, LCtrl+LShift+S, wait 1790, D"},
		{"Windows drops the Windows key", "+KeyA -KeyA ~1000 +MetaLeft ^MetaLeft ~1000 +KeyD -KeyD", "A, wait 1030, LWin, wait 1030, D"},
	})
}

func TestRecordingShowsTheKeysOfTheNextStep(t *testing.T) {
	checkRecording(t, false, []recordCase{
		{"Ctrl held", "+ControlLeft +KeyD !show -KeyD !show +KeyW !show -KeyW -ControlLeft !show", "(LCtrl+D), LCtrl+D, (LCtrl), (LCtrl+W), LCtrl+W, ()"},
	})
}

func TestRecordingWhenAKeyDoesNotComeUp(t *testing.T) {
	checkRecording(t, false, []recordCase{
		{"held keys repeat", "+ControlLeft *ControlLeft +KeyD *KeyD *KeyD -KeyD +KeyD -KeyD -ControlLeft", "LCtrl+D, LCtrl+D"},
		{"a key that was down before the recording", "*Enter *Enter -Enter +KeyA -KeyA", "A"},
		{"Ctrl that was down before the recording", "*ControlLeft *ControlLeft +KeyD -KeyD +KeyW -KeyW -ControlLeft", "LCtrl+D, LCtrl+W"},
		{"the focus goes with only Ctrl down", "+ControlLeft +KeyD -KeyD !blur", "LCtrl+D"},
		{"the focus goes with a step down", "+ControlLeft +KeyD !blur", "LCtrl+D"},
		{"ten seconds without a key", "+ControlLeft +KeyD -KeyD +KeyW !idle", "LCtrl+D, LCtrl+W"},
		{"Windows drops the left Shift", "+ShiftLeft +ShiftRight ^ShiftLeft -ShiftRight +KeyA -KeyA +KeyS -KeyS", "LShift+RShift, A, S"},
		{"Windows drops the Windows key", "+MetaLeft +KeyV -KeyV ^MetaLeft +KeyA -KeyA", "LWin+V, A"},
	})
}

func TestRecordingKeepsKeysFromTheWindow(t *testing.T) {
	checkRecording(t, false, []recordCase{
		{"Escape, Tab, F5", "+Escape -Escape +Tab *Tab -Tab +F5 -F5", "Escape, Tab, F5"},
	})
}

func TestRecordingOneCombination(t *testing.T) {
	checkRecording(t, true, []recordCase{
		{"a combination", "+ControlLeft +ShiftLeft +KeyS -KeyS -ShiftLeft -ControlLeft", "LCtrl+LShift+S"},
		{"keys added one by one", "+ControlLeft +KeyD -KeyD +KeyD -KeyD +KeyW -KeyW -ControlLeft", "LCtrl+D+W"},
		{"only the first", "+KeyA -KeyA +KeyS -KeyS", "A"},
		{"the focus goes", "+ControlLeft +KeyD !blur", "LCtrl+D"},
		{"Ctrl that was down before the recording", "*ControlLeft *ControlLeft +KeyS -KeyS -ControlLeft", "LCtrl+S"},
		{"a key that was down before the recording", "*Enter *Enter -Enter +KeyA -KeyA", "A"},
	})
}
