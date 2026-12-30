/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var str = o.str;
    var last = null;
    var error = "";
    var taken = 0;

    function update() {
      return last;
    }

    function updateError() {
      return error;
    }

    function isUnread() {
      return !last || !!error;
    }

    function updateOffered() {
      return !!(last && str(last.available));
    }

    function takeUpdate(result) {
      if (result && typeof result === "object") {
        taken += 1;
        last = result;
        error = "";
      }
    }

    function loadUpdate(isShown) {
      var before = taken;
      function isLate() {
        return (isShown && !isShown()) || before !== taken;
      }
      o.call("update").then(function (result) {
        if (isLate()) {
          return;
        }
        takeUpdate(result);
        o.render();
      }, function (err) {
        if (isLate()) {
          return;
        }
        error = err.message;
        o.render();
      });
    }

    return { update: update, updateError: updateError, isUnread: isUnread, updateOffered: updateOffered, takeUpdate: takeUpdate, loadUpdate: loadUpdate };
  }

  window.CommanderUpdateState = { create: create };
})();
