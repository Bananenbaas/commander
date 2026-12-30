/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var last = null;
    var error = "";
    var changes = 0;
    var reads = 0;
    var answered = 0;

    function settings() {
      return last;
    }

    function settingsError() {
      return error;
    }

    function isUnread() {
      return !last || !!error;
    }

    function take(result) {
      var isAnswer = !!result && typeof result === "object";
      if (isAnswer) {
        last = result;
        error = "";
        o.changed(result);
      }
      return isAnswer;
    }

    function takeSettings(result) {
      if (take(result)) {
        changes += 1;
      }
    }

    function takeLogPath(path) {
      if (last) {
        changes += 1;
        last.logPath = path;
      }
    }

    function loadSettings(isShown) {
      reads += 1;
      var read = reads;
      var before = changes;
      function isLate() {
        return (isShown && !isShown()) || before !== changes || read < answered;
      }
      return o.call("settings").then(function (result) {
        if (isLate()) {
          return;
        }
        answered = read;
        take(result);
        o.render();
      }, function (err) {
        if (isLate()) {
          return;
        }
        answered = read;
        error = err.message;
        o.render();
      });
    }

    return { settings: settings, settingsError: settingsError, isUnread: isUnread, takeSettings: takeSettings, takeLogPath: takeLogPath, loadSettings: loadSettings };
  }

  window.CommanderSettingsState = { create: create };
})();
