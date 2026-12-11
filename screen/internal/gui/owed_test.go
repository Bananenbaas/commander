// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestOwedSaveTexts: the end of a save that did not reach the KB7 and the
// notice until Commander has written it, as approved, each with {device}
// from the KB7's name as the window shows it and nothing naming the device
// by itself.
func TestOwedSaveTexts(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		"function saveFailLead(device) {\n    return \"Could not save to the \" + device;\n  }",
		`return saveFailLead(device) + ". " + why + " Your changes are saved in Commander and will be written when the " + device + " answers.";`,
		`return "The " + device + " isn't responding.";`,
		`return "Not on the " + device + " yet. Commander writes it as soon as the " + device + " answers.";`,
		`var TRY_AGAIN = "Try again";`,
		`var CLOSE = "Close";`,
		`var SAVE_FAIL_ADVICE = "Close the menu on the KB7's screen. If that doesn't help, unplug the KB7 and plug it back in.";`,
		// The advice is a note line of the work dialog, shown with the end only.
		`var workAdvice = el("p", "work-note", SAVE_FAIL_ADVICE);`,
		"workBox.appendChild(workFail);\n  workBox.appendChild(workAdvice);",
		"workAdvice.hidden = !fail;",
		`workBox.setAttribute("aria-describedby", fail ? workAdvice.id : workLine.text.id);`,
		// The device's name is the KB7's entry among the state's devices.
		"function kb7Name() {\n    var d = device(\"kb7\");\n    return (d && str(d.name)) || \"KB7\";\n  }",
		"var text = saveFailText(kb7Name(), failWhy());",
		"return noAnswerText(kb7Name());",
		"var line = owedLine(kb7Name());",
		"var lead = saveFailLead(kb7Name());",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	// Each text once, and the two buttons by their names only.
	count := map[string]int{}
	for _, lit := range jsStrings(t, "app.js", app) {
		count[lit]++
	}
	for _, text := range []string{"Try again", "Close", "Close the menu on the KB7's screen. If that doesn't help, unplug the KB7 and plug it back in.", " isn't responding.", " yet. Commander writes it as soon as the ", " Your changes are saved in Commander and will be written when the "} {
		if count[text] != 1 {
			t.Errorf("app.js says %q %d times, want once", text, count[text])
		}
	}
	for _, name := range textPages {
		if name == "app.js" {
			continue
		}
		src := page(t, name)
		for _, text := range []string{"Your changes are saved in Commander and will be written", " yet. Commander writes it as soon as the "} {
			if strings.Contains(src, text) {
				t.Errorf("%s says %q as well", name, text)
			}
		}
	}
}

// TestOwedSaveDialogWiring: a save asked for that did not reach the KB7 (the
// state's saveFails grew while the save is owed) turns the work dialog into
// its end with Try again and Close; the focus goes to Try again; Try again
// asks for the save as the tray does and the dialog waits again; Close and
// Escape let go of the window. The middle sentence is the KB7 not answering,
// or the error in plain words.
func TestOwedSaveDialogWiring(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		`var n = typeof kb.saveFails === "number" ? kb.saveFails : 0;`,
		"var grew = work.fails >= 0 && n > work.fails;",
		"if (grew && kb.owed) {",
		"        saveEnded();",
		// The end shows at once, with the focus on Try again.
		"} else if (work.failed) {\n        // The end of a failed save shows at once.\n        stopTimer(\"showTimer\");\n        showWork();",
		"if (work.failed) {\n      workTry.focus();\n    } else {\n      workBox.focus();\n    }",
		"(fail ? workTry : workBox).focus();",
		`workBox.setAttribute("aria-labelledby", fail ? workFail.id : workTitle.id);`,
		// The middle sentence.
		"if (kb.noAnswer || !why) {\n      return noAnswerText(kb7Name());\n    }",
		"var why = capital(plainText(str(kb.saveError)).trim());",
		// Try again: the tray's request, then the dialog waits for its work.
		`workTry.addEventListener("click", tryAgain);`,
		`call("saveToKB7", { device: "kb7" })`,
		"work.failed = false;\n    work.retry = true;",
		"if (work.failed || work.retry) {\n      return true;\n    }",
		// Close, and Escape, which chooses it.
		`workClose.addEventListener("click", closeFail);`,
		"if (work.failed) {\n        closeFail();\n      }",
		"work.failed = false;\n    work.held = true;\n    hideWork();",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{".work-fail {", ".work-acts { margin-top: var(--s4); }"} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestOwedNoticeWiring: the KB7's page shows the notice of a save not on the
// KB7 yet while the state says it is owed, in the look of the notice of a
// changed keyboard and never together with it; its Try again asks for the
// save as the tray does and stays busy until the state shows it.
func TestOwedNoticeWiring(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		`var owed = el("div", "banner notice");`,
		`owed.setAttribute("role", "alert");`,
		`var owedBtn = el("button", "btn primary", TRY_AGAIN);`,
		`owedBtn.setAttribute("data-key", "notice:saveToKB7");`,
		"if (!kb.owed || kb.rest || kb.changed) {",
		"if (drawNotice()) {\n      out.push(notice);\n    } else if (drawOwed()) {\n      out.push(owed);\n    }",
		"if (app.owedRunning || app.owedWait || working()) {\n      return;\n    }",
		"app.owedWait = m;",
		"if (app.owedWait && moved(app.owedWait)) {",
		"        owedState();",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	if got := strings.Count(app, `call("saveToKB7", { device: "kb7" })`); got != 2 {
		t.Errorf("app.js asks for the save %d times, want 2: the dialog's Try again and the notice's", got)
	}
}
