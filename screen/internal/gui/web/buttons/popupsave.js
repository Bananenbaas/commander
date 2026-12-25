/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;

  function create(api, on) {
    var open = [];
    var now = null;
    var sealed = false;
    var ended = false;
    var told = null;

    function wait(field, promise, stepOf) {
      var mine = promise.then(function (text) {
        return typeof text === "string" ? text : "";
      }, function (err) {
        return api.plainError(W.shows.noFile, err);
      }).then(function (text) {
        open.splice(open.indexOf(mine), 1);
        if (text) {
          on.failed(field, text, stepOf ? stepOf() : -1);
        }
        on.changed();
        return !text;
      });
      open.push(mine);
      on.changed();
    }

    function all(before) {
      return !open.length ? Promise.resolve(before) : Promise.all(open).then(function (fine) {
        return all(before && fine.every(Boolean));
      });
    }

    function start() {
      var mine = now = {};
      on.drawn();
      all(true).then(function (fine) {
        return fine && now === mine ? on.send(function () {
          sealed = sealed || now === mine;
          on.drawn();
          return now === mine;
        }) : null;
      }).then(null, function (err) {
        return { ok: false, kind: "error", errors: [], text: api.plainError(W.page.notSaved, err) };
      }).then(function (res) {
        if (now === mine) {
          on.answered(res);
        }
      });
    }

    function finish(ok) {
      var tell = told || function () {};
      now = told = null;
      sealed = false;
      tell(ok);
    }

    return {
      wait: wait, start: start, finish: finish,
      waiting: function () {
        return open.length > 0;
      },
      busy: function () {
        return !!now;
      },
      sealed: function () {
        return sealed || ended;
      },
      result: function (begin) {
        return new Promise(function (resolve) {
          told = resolve;
          begin();
        });
      },
      stopWaiting: function () {
        var waits = !!now && !sealed;
        if (waits) {
          finish(false);
          on.drawn();
        }
        return waits;
      },
      end: function (saved) {
        finish(saved);
        ended = true;
      }
    };
  }

  window.CommanderButtonPopupSave = { create: create };
})();
