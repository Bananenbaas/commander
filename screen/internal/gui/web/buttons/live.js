/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var Offers = window.CommanderOffers;
  var LOOK_EVERY = 1000;

  function stateOf(plugins, answers, plugin, id) {
    var found = Offers.find(plugins, "values", plugin, id);
    return { found: found, key: JSON.stringify([plugin, id, found.running, found.name, found.running && answers.value({ plugin: plugin, id: id })]) };
  }

  function ask(answers, plugin, found) {
    answers.askValues([{ plugin: plugin, name: found.name, running: found.running, groups: [found.line] }]);
  }

  function follow(o) {
    var failed = new Set();
    var asked = new Map();
    var answers = Offers.answers({ api: o.api }, look, function (kind, failure) {
      failed[failure ? "add" : "delete"](kind);
    });

    function plugins() {
      return typeof o.api.plugins === "function" ? o.api.plugins() : [];
    }

    function isKnown(plugin, found) {
      return !found.running || answers.has(plugin) && !failed.has("values " + plugin);
    }

    function compare() {
      return o.shown().filter(function (button) {
        var now = stateOf(plugins(), answers, button.plugin, button.pluginValue);
        return isKnown(button.plugin, now.found) && o.pictures.follow(button, now.key);
      }).length > 0;
    }

    function look() {
      if (compare()) {
        o.changed();
      }
    }

    function askAll(least) {
      var now = Date.now();
      o.shown().forEach(function (button) {
        var last = asked.get(button.plugin);
        if (last !== now && !(now - last < least)) {
          asked.set(button.plugin, now);
          ask(answers, button.plugin, Offers.find(plugins(), "values", button.plugin, button.pluginValue));
        }
      });
    }

    window.setInterval(function () {
      look();
      askAll(0);
    }, LOOK_EVERY);

    return function () {
      askAll(LOOK_EVERY);
      compare();
    };
  }

  window.CommanderLiveValues = { LOOK_EVERY: LOOK_EVERY, stateOf: stateOf, ask: ask, follow: follow };
})();
