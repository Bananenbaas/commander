// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestAnyMessageIsASignOfLife: every message of Commander's counts: each
// event (state, work, update, show) and the answer to a call, also one that
// failed unless the connection is gone. The calls the window answers
// itself ("__theme", "__pickPicture", ...) do not count. A "work" event
// brings the list of the work that runs.
func TestAnyMessageIsASignOfLife(t *testing.T) {
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	if !strings.Contains(page(t, "calls.js"), "pending[tell(name, args)] = { resolve: resolve, reject: reject, name: name };") {
		t.Error("calls.js does not note the name of a call")
	}
	inOrder(t, "onMessage", fnBody(t, js, "app.js", "onMessage", "e"), []string{
		"if (typeof m.event === \"string\") {",
		"if (m.event === \"work\" && m.data && typeof m.data === \"object\") {\n        app.work = Array.isArray(m.data.work) ? m.data.work : [];\n      }",
		"heard();",
		"if (m.event === \"state\"",
		"if (lostConnection(m.error)) {",
		"} else {\n        answered(p.name);\n      }",
		"p.reject(new Error(m.error));",
		"answered(p.name);\n      p.resolve(m.result);",
	})
	if !strings.Contains(fnBody(t, js, "app.js", "answered", "name"), "if (str(name).indexOf(\"__\") !== 0) {\n      heard();\n    }") {
		t.Error("answered does not leave out the window's own calls")
	}
	heard := fnBody(t, js, "app.js", "heard", "")
	inOrder(t, "heard", heard, []string{
		"app.lost = false;",
		`stopTimer("aliveTimer");`,
		"work.aliveAt = 0;",
		"if (waits()) {\n      watchSilence();\n    } else {\n      stopTimer(\"silentTimer\");\n    }",
		"work.gaveUp = false;",
		`app.workSilent = "";`,
		"drawWorkSilent();",
		"renderTop();",
		"syncWork();",
		"readState();",
	})
	for _, gone := range []string{"heardState", "Check the tray icon"} {
		if strings.Contains(js, gone) {
			t.Errorf("app.js still has %s", gone)
		}
	}
}

// TestSilenceAsksBeforeItSaysSo: after 20 s without a message the window
// makes the alive call first; only when that has no answer within 5 s does
// it say that Commander isn't responding. The waits go by the clock: a
// timer that ended late (a hidden, throttled or sleeping window) makes the
// check again, and a window that shows again checks at once when the wait
// ran out meanwhile.
func TestSilenceAsksBeforeItSaysSo(t *testing.T) {
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		"var WORK_SILENT_MS = 20000;",
		"var WORK_ALIVE_MS = 5000;",
		"var WORK_LATE_MS = 2000;",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	inOrder(t, "silenceOver", fnBody(t, js, "app.js", "silenceOver", ""), []string{
		"var left = WORK_SILENT_MS - (Date.now() - work.waitFrom);",
		"if (left > 0) {\n      waitSilence(left);\n      return;\n    }",
		"checkAlive();",
	})
	inOrder(t, "checkAlive", fnBody(t, js, "app.js", "checkAlive", ""), []string{
		"if (work.aliveAt) {\n      return;\n    }",
		"work.aliveAt = Date.now();",
		"work.aliveTimer = setTimeout(aliveOver, WORK_ALIVE_MS);",
		`call("alive").then(null, function () {});`,
	})
	inOrder(t, "aliveOver", fnBody(t, js, "app.js", "aliveOver", ""), []string{
		"var took = Date.now() - work.aliveAt;",
		"if (took > WORK_ALIVE_MS + WORK_LATE_MS) {\n      checkAlive();\n      return;\n    }",
		"work.gaveUp = true;",
		"app.workSilent = workSilentText(workDevice());",
		"drawWorkSilent();",
		"renderTop();",
		"calls.letGo(WORK_SILENT);",
		"syncWork();",
	})
	inOrder(t, "wakeCheck", fnBody(t, js, "app.js", "wakeCheck", ""), []string{
		"if (waits() && !work.gaveUp && !work.aliveAt && Date.now() - work.waitFrom >= WORK_SILENT_MS) {",
		"checkAlive();",
	})
	if !strings.Contains(js, "if (document.visibilityState === \"visible\") {\n      wakeCheck();\n    }") {
		t.Error("a window that shows again does not check")
	}
	// Only the alive check says that Commander isn't responding.
	if got := strings.Count(js, "work.gaveUp = true;"); got != 1 {
		t.Errorf("app.js gives up in %d places, want 1: aliveOver", got)
	}
	// The dialog's wait and check end with it.
	inOrder(t, "hideWork", fnBody(t, js, "app.js", "hideWork", ""), []string{
		`stopTimer("silentTimer");`,
		`stopTimer("aliveTimer");`,
		"work.aliveAt = 0;",
	})
	// While Commander is not responding the dialog lets go of the window.
	if !strings.Contains(js, "return (working() || reloading() || mouseWorking()) && !work.gaveUp && !app.lost;") {
		t.Error("the dialog does not let go while Commander is not responding")
	}
}

// TestNotRespondingNamesTheWork: the page line names the device of the
// oldest work, from Commander's work event, else from what the window knows
// (the mouse page's call, the KB7's work), through the naming functions;
// without a device it is the first sentence alone. The sidebar's foot has
// the status it has when the window cannot reach Commander at all, with the
// red dot.
func TestNotRespondingNamesTheWork(t *testing.T) {
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	inOrder(t, "workDevice", fnBody(t, js, "app.js", "workDevice", ""), []string{
		"var list = Array.isArray(app.work) ? app.work : [];",
		"if (id && (moduleOf(id) || device(id))) {\n        return id;\n      }",
		"if (mouseWorking()) {\n      return app.mouseWork;\n    }",
		"if (working() || reloading()) {\n      return \"kb7\";\n    }",
		`return "";`,
	})
	shown := inCreate(t, "status.js")
	inOrder(t, "renderTop", fnBody(t, shown, "status.js", "renderTop", ""), []string{
		"if (o.gaveUp()) {",
		`cls += " bad";`,
		"text = NO_COMMANDER;",
		"} else if (!st) {\n      text = o.stateError() ? NO_COMMANDER : \"Connecting to Commander\";",
	})
	if !strings.Contains(shown, `var NO_COMMANDER = "Commander not responding";`) {
		t.Error("status.js lacks the sidebar's status")
	}
	if got := strings.Count(js+shown, `"Commander not responding"`); got != 1 {
		t.Errorf("app.js and status.js have the sidebar's status %d times, want 1", got)
	}
	// The page line stands first in every page.
	inOrder(t, "renderMain", fnBody(t, js, "app.js", "renderMain", ""), []string{
		"drawWorkSilent();",
		"out.unshift(workSilent);",
	})
}

// TestWorkTitleNamesTheDeviceOfTheWork: the work dialog's title names the
// device the mouse page says its call is for, not a device written in
// app.js; the KB7 otherwise.
func TestWorkTitleNamesTheDeviceOfTheWork(t *testing.T) {
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	if !strings.Contains(fnBody(t, js, "app.js", "setMouseWork", "on, id"), `app.mouseWork = on ? str(id) : "";`) {
		t.Error("setMouseWork does not keep the device of the call")
	}
	if strings.Contains(js, `mouse ? "g703"`) {
		t.Error("the work dialog's title names the G703 by itself")
	}
	mouse := page(t, "mouse.js")
	if !strings.Contains(mouse, `var DEVICE = "g703";`) || strings.Count(mouse, "api.setWork(true, DEVICE);") != 2 {
		t.Error("mouse.js does not say which device its calls write to")
	}
}
