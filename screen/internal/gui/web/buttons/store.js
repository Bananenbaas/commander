/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(api) {
    var device = api.device;
    var words = window.CommanderButtonWords.page;
    var find = window.CommanderButtonDraft.find;
    var profile = -1;
    var saved = null;
    var problem = "";
    var asked = 0;
    var told = [];

    function changed(fresh) {
      told.forEach(function (fn) {
        fn(fresh);
      });
    }

    function known(p) {
      return p !== -1 && p !== null && p !== undefined && p !== "";
    }

    function load() {
      asked += 1;
      var mine = asked;
      function failed(err) {
        if (mine === asked) {
          problem = api.plainError(words.notRead, err);
          changed(false);
        }
      }
      api.call("deviceProfile", { device: device.id, profile: profile }).then(function (res) {
        if (!res || !Array.isArray(res.buttons)) {
          failed(words.noReason);
        } else if (mine === asked) {
          var fresh = !saved || saved.version !== res.version;
          saved = res;
          problem = "";
          changed(fresh);
        }
      }, failed);
    }

    function show(p) {
      if (p === profile) {
        return false;
      }
      asked += 1;
      profile = p;
      saved = null;
      problem = "";
      changed(false);
      if (known(p)) {
        load();
      }
      return true;
    }

    return {
      show: show,
      refresh: function () {
        if (known(profile)) {
          load();
        }
      },
      profile: function () {
        return profile;
      },
      saved: function () {
        return saved;
      },
      list: function () {
        return saved ? saved.buttons : [];
      },
      at: function (page, position) {
        return saved ? find(saved.buttons, page, position) : null;
      },
      problem: function () {
        return problem;
      },
      onChange: function (fn) {
        told.push(fn);
      }
    };
  }

  window.CommanderButtonStore = { create: create };
})();