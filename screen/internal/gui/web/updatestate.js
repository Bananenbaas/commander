/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var str = o.str;
    var last = null;
    var error = "";
    var changes = 0;
    var reads = 0;
    var answered = 0;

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

    function take(result) {
      var isAnswer = !!result && typeof result === "object";
      if (isAnswer) {
        last = result;
        error = "";
      }
      return isAnswer;
    }

    function takeUpdate(result) {
      if (take(result)) {
        changes += 1;
      }
    }

    function loadUpdate(isShown) {
      reads += 1;
      var read = reads;
      var before = changes;
      function isLate() {
        return (isShown && !isShown()) || before !== changes || read < answered;
      }
      o.call("update").then(function (result) {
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

    return { update: update, updateError: updateError, isUnread: isUnread, updateOffered: updateOffered, takeUpdate: takeUpdate, loadUpdate: loadUpdate };
  }

  window.CommanderUpdateState = { create: create };
})();
