/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(api) {
    var words = window.CommanderButtonWords.page;
    var D = window.CommanderButtonDraft;
    var drawn = {};
    var asked = {};
    var frames = {};
    var round = 0;
    var told = [];

    function ask(button, key) {
      var mine = round;
      asked[key] = mine;
      function done(entry) {
        if (asked[key] === mine) {
          drawn[key] = entry;
          told.forEach(function (fn) {
            fn();
          });
        }
      }
      var look = Object.assign(D.newButton(api.device, button.page, button.position), D.look(button));
      api.call("renderButton", { button: look, device: api.device.id }).then(function (res) {
        if (!res || typeof res.png !== "string" || !res.png) {
          done({ error: api.plainError(words.notDrawn, words.noReason) });
          return;
        }
        if (button.picture && res.picture) {
          frames[button.picture] = res.picture;
        }
        done({ src: res.png });
      }, function (err) {
        done({ error: api.plainError(words.notDrawn, err) });
      });
    }

    return {
      get: function (button) {
        var key = D.lookKey(button);
        if (asked[key] !== round) {
          ask(button, key);
        }
        return drawn[key] || null;
      },
      frame: function (path) {
        return frames[path] || null;
      },
      again: function () {
        round += 1;
      },
      onDrawn: function (fn) {
        told.push(fn);
      }
    };
  }

  window.CommanderButtonPictures = { create: create };
})();