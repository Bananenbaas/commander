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
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "work.js") + inCreate(t, "kb7notices.js")
	for _, want := range []string{
		"function saveFailLead(id) {\n    return \"Could not save to \" + deviceInSentence(id);\n  }",
		`return saveFailLead(id) + ". " + why + " Your changes are saved in Commander. " + deviceAtStart(id) + " will get them when it responds again.";`,
		`return deviceAtStart(id) + " isn't responding.";`,
		`return deviceAtStart(id) + " doesn't have your changes yet. It will get them when it responds again.";`,
		`var TRY_AGAIN = "Try again";`,
		`var CLOSE = "Close";`,
		// The advice: Commander's advice to unplug the KB7 when its error is
		// one that unplugging solves (control.UnplugTextFor), none when no KB7
		// or more than one is connected, else replugHelp.
		"if (str(kb.unplug)) {\n      return str(kb.unplug);\n    }",
		`return kb.notConnected === true ? "" : replugHelp("kb7").join(" ");`,
		// The advice is a note line of the work dialog, shown with the end
		// only, and only when there is advice; the dialog is described by it
		// then.
		`var workAdvice = el("p", "work-note", "");`,
		`var advice = fail ? (work.again ? againAdvice(work.again) : saveFailAdvice()) : "";`,
		"workBox.appendChild(workFail);\n  workBox.appendChild(workAdvice);",
		"workAdvice.hidden = !advice;",
		`var describedBy = fail ? (advice ? workAdvice.id : "") : workLine.text.id;`,
		`workBox.removeAttribute("aria-describedby");`,
		// The device's name comes from the naming functions, by the KB7's id.
		"var text = work.again ? againText(work.again) : keyboard().unsupported ? unsupportedText(failWhy()) : saveFailText(\"kb7\", failWhy());",
		"return noAnswerText(\"kb7\");",
		"var line = owedLine(\"kb7\");",
		"var lead = saveFailLead(\"kb7\");",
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
	for _, text := range []string{"Try again", "Close", " isn't responding.", " doesn't have your changes yet. It will get them when it responds again.", " Your changes are saved in Commander. "} {
		if count[text] != 1 {
			t.Errorf("app.js says %q %d times, want once", text, count[text])
		}
	}
	saidOnlyIn(t, "work.js", "Your changes are saved in Commander.", " will get them when it responds again.", "doesn't have your changes yet.")
}

// TestOwedSaveDialogWiring: a save asked for that did not reach the KB7 (the
// state's saveFails grew while the save is owed) turns the work dialog into
// its end with Try again and Close; the focus goes to Try again; Try again
// asks for the save as the tray does and the dialog waits again; Close and
// Escape let go of the window. The middle sentence is the KB7 not answering,
// or the error in plain words.
func TestOwedSaveDialogWiring(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "work.js") + inCreate(t, "kb7notices.js")
	for _, want := range []string{
		`var n = typeof kb.saveFails === "number" ? kb.saveFails : 0;`,
		"var grew = work.fails >= 0 && n > work.fails;",
		"if (grew && kb.owed) {",
		"    saveEnded();\n    savedState();",
		// The end shows at once, with the focus on Try again.
		"} else if (work.failed) {\n        // The end of a failed save shows at once.\n        stopTimer(\"showTimer\");\n        showWork();",
		"if (work.failed) {\n      workTry.focus();\n    } else {\n      workBox.focus();\n    }",
		"(fail ? workTry : workBox).focus();",
		`workBox.setAttribute("aria-labelledby", fail ? workFail.id : workTitle.id);`,
		// The middle sentence.
		"if (kb.noAnswer || !why) {\n      return noAnswerText(\"kb7\");\n    }",
		"var why = capital(plainText(str(kb.saveError)).trim());",
		// Try again: the tray's request, then the dialog waits for its work.
		`workTry.addEventListener("click", tryAgain);`,
		`call("saveToKB7", { device: "kb7" })`,
		"work.failed = false;\n    work.retry = true;",
		"if (work.failed || work.retry) {\n      return true;\n    }",
		// Close, and Escape, which chooses it.
		`workClose.addEventListener("click", closeFail);`,
		"if (work.failed) {\n        closeFail();\n      }",
		"work.failed = false;\n    work.again = null;\n    work.held = true;\n    hideWork();",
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
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "work.js") + inCreate(t, "kb7notices.js") + inCreate(t, "kb7page.js")
	for _, want := range []string{
		`var owed = el("div", "banner notice");`,
		`owed.setAttribute("role", "alert");`,
		`var owedBtn = el("button", "btn primary", TRY_AGAIN);`,
		`owedBtn.setAttribute("data-key", "notice:saveToKB7");`,
		"if (!kb.owed || kb.rest || kb.changed) {",
		"if (kb7Notices.drawNotice()) {\n      out.push(kb7Notices.notice);\n    } else if (kb7Notices.drawOwed()) {\n      out.push(kb7Notices.owed);\n    }",
		"if (choices.owedRunning || choices.owedWait || working()) {\n      return;\n    }",
		"choices.owedWait = m;",
		"if (choices.owedWait && moved(choices.owedWait)) {",
		"    owedState();\n    saveEnded();",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	if got := strings.Count(app, `call("saveToKB7", { device: "kb7" })`); got != 2 {
		t.Errorf("app.js asks for the save %d times, want 2: the dialog's Try again and the notice's", got)
	}
}

// TestNoticeFailureOpensTheSaveFailDialog: a failed Restore Commander settings
// or Keep the KB7 as it is ends in the dialog of a failed save (its element,
// advice and buttons), with the choice's own sentence and the reason as one
// sentence, and without the save's "kept in Commander" sentence. Try again
// repeats the choice; Close lets go. The red line in the bar is gone.
func TestNoticeFailureOpensTheSaveFailDialog(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "work.js") + inCreate(t, "kb7notices.js")
	for _, want := range []string{
		`return a.lead() + ". " + oneSentence(plainText(a.why));`,
		`return a.retry ? "" : replugHelp("kb7").join(" ");`,
		`var text = work.again ? againText(work.again) : keyboard().unsupported ? unsupportedText(failWhy()) : saveFailText("kb7", failWhy());`,
		`var advice = fail ? (work.again ? againAdvice(work.again) : saveFailAdvice()) : "";`,
		"function noticeFail(name, lead, why) {\n    work.again = { name: name, lead: lead, why: why };\n    work.failed = true;",
		`noticeFail(name, lead, (res && res.error) || "The reason is unknown");`,
		"noticeFail(name, lead, err);",
		"noticeFail(noticeLast.name, noticeLast.lead, error);",
		`return "Could not restore the Commander settings";`,
		`return "Could not keep " + deviceInSentence("kb7") + " as it is";`,
		// Try again repeats the same choice; Close forgets it.
		"var again = work.again;\n      work.again = null;\n      work.failed = false;\n      syncWork();\n      if (again.retry) {\n        again.retry();\n        return;\n      }\n      o.noticeChoice(again.name, again.lead);",
		"work.failed = false;\n    work.again = null;\n    work.held = true;",
		// A failed save is not a failed choice.
		"work.held = false;\n      work.again = null;\n      work.failed = true;",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	for _, gone := range []string{"noticeNote", "noticeError"} {
		if strings.Contains(app, gone) {
			t.Errorf("app.js still has %s", gone)
		}
	}
	if got := strings.Count(app, `el("dialog", "work")`); got != 1 {
		t.Errorf("app.js makes %d work dialogs, want 1", got)
	}
}
