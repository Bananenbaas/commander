// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

func TestFolderChangeTexts(t *testing.T) {
	has := map[string]int{}
	for _, lit := range jsStrings(t, "app.js", page(t, "app.js")) {
		has[lit]++
	}
	for _, want := range []string{
		"Use this folder for Commander's settings?",
		"Commander copies its current settings to this folder and then restarts.",
		"This folder already has Commander settings. Commander switches to them and then restarts. Your current settings stay in the old folder.",
		"Restart Commander",
		"Could not copy Commander's settings to this folder",
		"Could not use this folder for the log",
		"Commander keeps using the old folder.",
		"New log entries go to the folder you choose. The old log stays where it is.",
	} {
		if has[want] != 1 {
			t.Errorf("app.js says %q %d times, want once", want, has[want])
		}
	}
}

func TestFolderChangeWiring(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		`row.appendChild(changeButton("changeFolder", changeFolder));`,
		`lrow.appendChild(changeButton("changeLog", changeLog));`,
		`var b = button(key, "bsmall", "Change", "Choosing", onClick);`,
		"log.appendChild(el(\"p\", \"note\", LOG_FOLDER_NOTE));",
		`call("__pickFolder").then(function (res) {`,
		"var dir = str(res && res.path);\n      if (dir) {\n        then(dir);\n      }",
		`setNote(key, plainError("Could not open the file dialog", err), true);`,
		"if (app.settings && !sameFolder(dir, app.settings.folder)) {\n        askFolder(dir);",
		`call("folderInfo", { dir: dir })`,
		"folderAskDlg = window.CommanderGames.askDialog(el);",
		"folderAskDlg.open(FOLDER_QUESTION, FOLDER_RESTART, back, function () {\n        useFolder(dir);\n      }, [dir, res && res.hasSettings === true ? FOLDER_HAS : FOLDER_COPY]);",
		`call("changeFolder", { dir: dir })`,
		"failEnd(FOLDER_FAIL, err, OLD_FOLDER, function () {\n        useFolder(dir);",
		"failEnd(FOLDER_FAIL, err, OLD_FOLDER, function () {\n        askFolder(dir);",
		`call("changeLogFolder", { dir: dir }).then(function (result) {`,
		"setSettings(result);",
		"failEnd(LOG_FOLDER_FAIL, err, OLD_FOLDER, function () {\n        useLogFolder(dir);",
		"function failEnd(lead, why, after, retry) {",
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
	if !strings.Contains(css, ".gdialog .work-note { overflow-wrap: anywhere; }") {
		t.Error("app.css lets a long folder overflow the dialog")
	}
}
