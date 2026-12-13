// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestWorkLineClearsWhenHeard: the line after the work dialog gave up goes
// as soon as Commander is heard again: a state, an answer to a call (also
// one that failed, unless the connection is gone) and the end of the mouse
// page's call. An answer to a call made in older work than the work the
// dialog gave up on is late and leaves the line.
func TestWorkLineClearsWhenHeard(t *testing.T) {
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	// Every call notes the piece of work it was made in.
	if !strings.Contains(js, "pending[id] = { resolve: resolve, reject: reject, gen: work ? work.gen : 0 };") {
		t.Error("app.js does not note the work a call was made in")
	}
	// An answer, and an error that is not a lost connection, is heard.
	inOrder(t, "onMessage", fnBody(t, js, "app.js", "onMessage", "e"), []string{
		"if (lostConnection(m.error)) {",
		"} else {\n        answered(p.gen);\n      }",
		"p.reject(new Error(m.error));",
		"answered(p.gen);\n      p.resolve(m.result);",
	})
	answered := fnBody(t, js, "app.js", "answered", "gen")
	inOrder(t, "answered", answered, []string{
		"if (work.gaveUp && gen < work.gaveUpGen) {\n      return;\n    }",
		"heard();",
		"syncWork();",
	})
	mouse := fnBody(t, js, "app.js", "setMouseWork", "on")
	inOrder(t, "setMouseWork", mouse, []string{
		"noteBusy();",
		"work.mouseGen = work.gen;",
		"} else if (!work.gaveUp || work.mouseGen >= work.gaveUpGen) {\n      heard();",
		"syncWork();",
	})
	busy := fnBody(t, js, "app.js", "noteBusy", "")
	for _, want := range []string{
		"var busy = working() || reloading() || mouseWorking();",
		"if (busy && !work.busy) {\n      work.gen += 1;\n    }",
	} {
		if !strings.Contains(busy, want) {
			t.Errorf("noteBusy lacks %s", want)
		}
	}
	if !strings.Contains(fnBody(t, js, "app.js", "syncWork", ""), "noteBusy();") {
		t.Error("syncWork does not count a new piece of work")
	}
	if !strings.Contains(js, "work.gaveUp = true;\n      work.gaveUpGen = work.gen;") {
		t.Error("the dialog does not note the work it gave up on")
	}
	heard := fnBody(t, js, "app.js", "heard", "")
	for _, want := range []string{"work.gaveUp = false;", `app.workSilent = "";`, "watchSilence();"} {
		if !strings.Contains(heard, want) {
			t.Errorf("heard lacks %s", want)
		}
	}
}
