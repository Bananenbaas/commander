/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var AT_ONCE = 4;
  var KEPT = { large: 12, small: 200 };

  function create(api) {
    var words = window.CommanderButtonWords.page;
    var D = window.CommanderButtonDraft;
    var drawn = {};
    var asked = {};
    var followed = {};
    var frames = {};
    var used = { large: [], small: [] };
    var round = 0;
    var running = 0;
    var told = [];

    function tell() {
      told.forEach(function (fn) {
        fn();
      });
    }

    function use(kind, key) {
      var keys = used[kind] = used[kind].filter(function (k) {
        return k !== key;
      }).concat(key);
      if (keys.length > KEPT[kind]) {
        var old = keys.shift();
        delete drawn[old];
        delete asked[old];
        delete followed[old];
      }
    }

    function forget(button) {
      ["", "large "].forEach(function (size) {
        delete asked[size + D.lookKey(button)];
      });
    }

    function ask(button, key, large) {
      var mine = { round: round };
      asked[key] = mine;
      running += 1;
      function done(entry) {
        if (mine.round === round) {
          running -= 1;
        }
        if (asked[key] === mine) {
          drawn[key] = entry;
        }
        tell();
      }
      var look = Object.assign(D.newButton(api.device, button.page, button.position), D.look(button));
      api.call("renderButton", Object.assign({ button: look, device: api.device.id }, large ? { large: true } : {})).then(function (res) {
        if (!res || typeof res.png !== "string" || !res.png) {
          done({ error: api.plainError(words.notDrawn, words.noReason) });
          return;
        }
        if (button.picture && res.picture) {
          frames[button.picture] = res.picture;
        }
        done({ of: button, src: res.png, cut: res.cut === true, text: (button.pictureText || !button.titleOnKey) && res.text || null });
      }, function (err) {
        done({ error: api.plainError(words.notDrawn, err) });
      });
    }

    function get(button, large) {
      var key = (large ? "large " : "") + D.lookKey(button);
      if ((!asked[key] || asked[key].round !== round) && running < AT_ONCE) {
        ask(button, key, large);
      }
      use(large ? "large" : "small", key);
      return drawn[key] || null;
    }

    return {
      get: get,
      large: function (button) {
        var small = get(button) || {};
        var large = get(button, true) || {};
        return { src: large.src || small.src || "", error: small.error || "" };
      },
      latest: function (isSmall) {
        var asked = null;
        var shown = null;
        return function (button) {
          var before = asked && get(asked, !isSmall);
          if (!asked || before) {
            asked = button;
            shown = get(asked, !isSmall) || before || shown;
          }
          return shown;
        };
      },
      frame: function (path) {
        return frames[path] || null;
      },
      follow: function (button, state) {
        var key = D.lookKey(button);
        var isStale = followed[key] ? followed[key] !== state : !!asked[key];
        followed[key] = state;
        if (isStale) {
          forget(button);
        }
        return isStale;
      },
      fresh: function (button) {
        forget(button);
        tell();
      },
      again: function () {
        round += 1;
        running = 0;
      },
      retry: function () {
        Object.keys(drawn).forEach(function (key) {
          if (drawn[key].error) {
            delete asked[key];
          }
        });
        tell();
      },
      onDrawn: function (fn) {
        told = told.concat(fn);
        return function () {
          told = told.filter(function (f) {
            return f !== fn;
          });
        };
      }
    };
  }

  window.CommanderButtonPictures = { create: create };
})();
