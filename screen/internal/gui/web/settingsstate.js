/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var last = null;
    var error = "";
    var taken = 0;

    function settings() {
      return last;
    }

    function settingsError() {
      return error;
    }

    function isUnread() {
      return !last || !!error;
    }

    function takeSettings(result) {
      if (result && typeof result === "object") {
        taken += 1;
        last = result;
        error = "";
        o.changed(result);
      }
    }

    function loadSettings(isShown) {
      var before = taken;
      function isLate() {
        return (isShown && !isShown()) || before !== taken;
      }
      return o.call("settings").then(function (result) {
        if (isLate()) {
          return;
        }
        takeSettings(result);
        o.render();
      }, function (err) {
        if (isLate()) {
          return;
        }
        error = err.message;
        o.render();
      });
    }

    return { settings: settings, settingsError: settingsError, isUnread: isUnread, takeSettings: takeSettings, loadSettings: loadSettings };
  }

  window.CommanderSettingsState = { create: create };
})();
