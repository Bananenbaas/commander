/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var PORTABLE_NOTE = "Portable: Commander keeps its settings in this folder.";
  var FOLDER_QUESTION = "Use this folder for Commander's settings?";
  var FOLDER_COPY = ["Commander copies its current settings to this folder and then restarts."];
  var FOLDER_HAS = [
    "This folder already has Commander settings.",
    "Commander switches to them and then restarts.",
    "Your current settings stay in the old folder."
  ];
  var FOLDER_RESTART = "Restart Commander";
  var FOLDER_FAIL = "Could not copy Commander's settings to this folder.";
  var LOG_FOLDER_FAIL = "Could not use this folder for the log.";
  var RESTART_FAIL = "Could not restart Commander.";
  var OLD_FOLDER = "Commander keeps using the old folder.";
  var FOLDER_REASONS = {
    denied: "Windows doesn't let Commander write to this folder.",
    gone: "This folder doesn't exist anymore.",
    full: "The drive is full.",
    exists: "This folder already has a file with one of Commander's file names.",
    inside: "This folder is inside Commander's current configuration folder.",
    same: "This is already Commander's configuration folder.",
    inUse: "Another program has one of Commander's files open.",
    restart: "Windows didn't let Commander start again.",
    notStopped: "Commander couldn't stop using one of your devices."
  };
  var FOLDER_UNEXPECTED = "Something unexpected happened. Commander's log has the details.";
  var LOG_FOLDER_NOTE = "New log entries go to the folder you choose. The old log stays where it is.";

  function create(api) {
    var el = api.el;
    var str = api.str;
    var call = api.call;
    var render = api.render;
    var requests = api.requests;
    var run = requests.run;
    var button = requests.button;
    var noteLine = requests.noteLine;
    var setNote = requests.setNote;
    var plainError = api.plainError;
    var folderAskDlg = null;

    function sameFolder(a, b) {
      function norm(p) {
        return str(p).replace(/[\\/]+$/, "").toLowerCase();
      }
      return norm(a) === norm(b);
    }

    function folderOf(path) {
      return str(path).replace(/[\\/][^\\/]*$/, "");
    }

    function changeButton(key, onClick) {
      var b = button(key, "bsmall", "Change", "Choosing", onClick);
      if (requests.isBusy(key + ":run")) {
        b.setAttribute("aria-busy", "true");
        b.setAttribute("aria-disabled", "true");
      }
      return b;
    }

    function pickFolder(key, then) {
      if (requests.isBusy(key) || requests.isBusy(key + ":run")) {
        return;
      }
      requests.setBusy(key, true);
      requests.clearNote(key);
      render();
      call("__pickFolder").then(function (res) {
        requests.setBusy(key, false);
        render();
        var dir = str(res && res.path);
        if (dir) {
          then(dir);
        }
      }, function (err) {
        requests.setBusy(key, false);
        setNote(key, plainError("Could not open the file dialog", err), true);
        render();
      });
    }

    function folderFail(lead, err, retry) {
      var code = api.plainText(err);
      var reason = Object.prototype.hasOwnProperty.call(FOLDER_REASONS, code) ? FOLDER_REASONS[code] : FOLDER_UNEXPECTED;
      api.failEnd([code === "restart" || code === "notStopped" ? RESTART_FAIL : lead, reason, OLD_FOLDER], retry);
    }

    function changeFolder() {
      pickFolder("changeFolder", function (dir) {
        if (api.settings() && sameFolder(dir, api.settings().folder)) {
          folderFail(FOLDER_FAIL, "same", changeFolder);
          return;
        }
        askFolder(dir);
      });
    }

    function askFolder(dir) {
      call("folderInfo", { dir: dir }).then(function (res) {
        if (!folderAskDlg) {
          folderAskDlg = api.askDialog(el);
        }
        var back = document.querySelector('[data-key="changeFolder"]');
        folderAskDlg.open(FOLDER_QUESTION, FOLDER_RESTART, back, function () {
          useFolder(dir);
        }, [dir].concat(res && res.hasSettings === true ? FOLDER_HAS : FOLDER_COPY));
      }, function (err) {
        folderFail(FOLDER_FAIL, err, changeFolder);
      });
    }

    function useFolder(dir) {
      requests.setBusy("changeFolder:run", true);
      render();
      call("changeFolder", { dir: dir }).then(function () {
        requests.setBusy("changeFolder:run", false);
      }, function (err) {
        requests.setBusy("changeFolder:run", false);
        render();
        folderFail(FOLDER_FAIL, err, changeFolder);
      });
    }

    function changeLog() {
      pickFolder("changeLog", useLogFolder);
    }

    function useLogFolder(dir) {
      if (!api.settings() || sameFolder(dir, folderOf(api.settings().logPath))) {
        return;
      }
      requests.setBusy("changeLog:run", true);
      render();
      call("changeLogFolder", { dir: dir }).then(function (result) {
        requests.setBusy("changeLog:run", false);
        if (result && result.folder === undefined && api.settings()) {
          api.settings().logPath = str(result.logPath);
        } else {
          api.setSettings(result);
        }
        render();
      }, function (err) {
        requests.setBusy("changeLog:run", false);
        render();
        folderFail(LOG_FOLDER_FAIL, err, changeLog);
      });
    }

    function folderField(s) {
      var folder = el("div", "field");
      folder.appendChild(el("p", "label-caps", "Configuration folder"));
      var row = el("div", "row");
      row.appendChild(el("span", "path", str(s.folder)));
      row.appendChild(button("openFolder", "bsmall", "Open folder", "Opening", function () {
        run("openFolder", "openFolder", undefined, function () {});
      }));
      if (s.portable !== true) {
        row.appendChild(changeButton("changeFolder", changeFolder));
      }
      folder.appendChild(row);
      if (s.portable === true) {
        folder.appendChild(el("p", "note", PORTABLE_NOTE));
      }
      folder.appendChild(noteLine("openFolder"));
      if (s.portable !== true) {
        folder.appendChild(noteLine("changeFolder"));
      }
      return folder;
    }

    function logField(s) {
      var log = el("div", "field");
      log.appendChild(el("p", "label-caps", "Log"));
      var lrow = el("div", "row");
      lrow.appendChild(el("span", "path", str(s.logPath)));
      lrow.appendChild(button("openLog", "bsmall", "Open log", "Opening", function () {
        run("openLog", "openLog", undefined, function () {});
      }));
      lrow.appendChild(changeButton("changeLog", changeLog));
      log.appendChild(lrow);
      if (str(s.logError)) {
        log.appendChild(el("p", "note error", str(s.logError)));
      }
      log.appendChild(el("p", "note", LOG_FOLDER_NOTE));
      log.appendChild(noteLine("openLog"));
      log.appendChild(noteLine("changeLog"));
      return log;
    }

    return { folder: folderField, log: logField };
  }

  window.CommanderSettingsFolders = { create: create };
})();
