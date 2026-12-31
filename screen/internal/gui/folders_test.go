// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

func TestFolderChangeTexts(t *testing.T) {
	has := map[string]int{}
	for _, lit := range jsStrings(t, "settings/folders.js", page(t, "settings/folders.js")) {
		has[lit]++
	}
	for _, want := range []string{
		"Use this folder for Commander's settings?",
		"Commander copies its current settings to this folder and then restarts.",
		"This folder already has Commander settings.",
		"Commander switches to them and then restarts.",
		"Your current settings stay in the old folder.",
		"Restart Commander",
		"Could not copy Commander's settings to this folder.",
		"Could not use this folder for the log.",
		"Could not restart Commander.",
		"Commander keeps using the old folder.",
		"New log entries go to the folder you choose. The old log stays where it is.",
		"Something unexpected happened. Commander's log has the details.",
	} {
		if has[want] != 1 {
			t.Errorf("settings/folders.js says %q %d times, want once", want, has[want])
		}
	}
}

func TestFolderReasonTexts(t *testing.T) {
	js := page(t, "settings/folders.js")
	for code, sentence := range map[string]string{
		"denied":  "Windows doesn't let Commander write to this folder.",
		"gone":    "This folder doesn't exist anymore.",
		"full":    "The drive is full.",
		"exists":  "This folder already has a file with one of Commander's file names.",
		"inside":  "This folder is inside Commander's current configuration folder.",
		"same":    "This is already Commander's configuration folder.",
		"inUse":   "Another program has one of Commander's files open.",
		"restart": "Windows didn't let Commander start again.",

		"notStopped": "Commander couldn't stop using one of your devices.",
	} {
		if want := "    " + code + ": \"" + sentence + "\""; !strings.Contains(js, want) {
			t.Errorf("settings/folders.js does not map %s to %q", code, sentence)
		}
	}
	for _, want := range []string{
		"var reason = Object.prototype.hasOwnProperty.call(FOLDER_REASONS, code) ? FOLDER_REASONS[code] : FOLDER_UNEXPECTED;",
		`api.failEnd([code === "restart" || code === "notStopped" ? RESTART_FAIL : lead, reason, OLD_FOLDER], retry);`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("settings/folders.js lacks %s", want)
		}
	}
}

func TestFolderChangeWiring(t *testing.T) {
	js := inCreate(t, "settings/folders.js")
	for _, want := range []string{
		"if (s.portable !== true) {\n      row.appendChild(changeButton(\"changeFolder\", changeFolder));\n    }",
		"if (s.portable !== true) {\n      folder.appendChild(noteLine(\"changeFolder\"));\n    }",
		`lrow.appendChild(changeButton("changeLog", changeLog));`,
		`var b = button(key, "bsmall", "Change", "Choosing", onClick);`,
		"log.appendChild(el(\"p\", \"note\", LOG_FOLDER_NOTE));",
		`call("__pickFolder").then(function (res) {`,
		"var dir = str(res && res.path);\n      if (dir) {\n        then(dir);\n      }",
		`setNote(key, plainError("Could not open the file dialog", err), true);`,
		"if (api.settings() && sameFolder(dir, api.settings().folder)) {\n        folderFail(FOLDER_FAIL, \"same\", changeFolder);",
		`call("folderInfo", { dir: dir })`,
		"folderAskDlg = api.askDialog(el);",
		"folderAskDlg.open(FOLDER_QUESTION, FOLDER_RESTART, back, function () {\n        useFolder(dir);\n      }, [dir].concat(res && res.hasSettings === true ? FOLDER_HAS : FOLDER_COPY));",
		`call("changeFolder", { dir: dir })`,
		"folderFail(FOLDER_FAIL, err, changeFolder);",
		`call("changeLogFolder", { dir: dir }).then(function (result) {`,
		"api.setSettings(result);",
		"folderFail(LOG_FOLDER_FAIL, err, changeLog);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("settings/folders.js lacks %s", want)
		}
	}
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "work.js")
	for _, want := range []string{
		"askDialog: function (by) { return window.CommanderGames.askDialog(by); }",
		"setSettings: setSettings, loadSettings: function () { return loadSettings(shows(\"settings\")); }, failEnd: failEnd,",
		"function failEnd(lines, retry) {",
		"if (a.lines) {\n      return a.lines.join(\"\\n\");\n    }",
		"work.failed = true;\n    work.held = false;\n    syncWork();",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	games := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		"if (Array.isArray(more)) {",
		`body.appendChild(el("br"));`,
		"body.appendChild(document.createTextNode(line));",
	} {
		if !strings.Contains(games, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".gdialog .work-note { overflow-wrap: anywhere; }",
		"  overflow-wrap: anywhere;\n  white-space: pre-line;\n}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}
