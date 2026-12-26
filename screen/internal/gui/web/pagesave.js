/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var LEAD = "Could not save";

  function create(api, from, page) {
    var outside = 0;

    function say(why) {
      page.say(api.plainError(LEAD, why));
      page.draw();
      return false;
    }

    function send(name, args, took) {
      var seen = outside;
      var turn = page.turn ? page.turn() : 0;
      function isStill() {
        return !page.turn || page.turn() === turn;
      }
      function again() {
        page.ended(false);
        page.draw();
        if (outside !== seen) {
          return false;
        }
        return isStill() && page.dirty() ? page.save() : isStill();
      }
      function end(late, then) {
        page.ended(late);
        if (isStill()) {
          return then();
        }
        page.draw();
        return false;
      }
      return api.save(from, name, args, {
        waits: page.dirty, again: again,
        took: function (res, late) {
          return end(late, function () {
            res = res && typeof res === "object" ? res : {};
            outside += late && (res.changed || res.refused === "changed") ? 1 : 0;
            return took(res, late);
          });
        },
        failed: function (err, late) {
          return end(late, function () {
            return say(err);
          });
        }
      });
    }

    return {
      send: send,
      refused: function (res) {
        return say(typeof res.error === "string" && res.error || "The reason is unknown");
      }
    };
  }

  window.CommanderPageSave = { create: create };
})();
