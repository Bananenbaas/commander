/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var ALL_SETTINGS = ["saveSettings", "changeLogFolder"];

  function isForCommander(name) {
    return name !== "alive" && name.indexOf("__") !== 0;
  }

  function create(post, onAsk) {
    var last = 0;
    var pending = {};
    var settingsTurn = Promise.resolve();

    function tell(name, args) {
      last += 1;
      post({ id: last, call: name, args: args });
      return last;
    }

    function ask(name, args) {
      return new Promise(function (resolve, reject) {
        pending[tell(name, args)] = { resolve: resolve, reject: reject, name: name };
        if (isForCommander(name)) {
          onAsk();
        }
      });
    }

    function call(name, args) {
      if (ALL_SETTINGS.indexOf(name) < 0) {
        return ask(name, args);
      }
      var answer = settingsTurn.then(function () {
        return ask(name, args);
      });
      settingsTurn = answer.then(function () {}, function () {});
      return answer;
    }

    function take(id) {
      var p = Object.prototype.hasOwnProperty.call(pending, id) ? pending[id] : null;
      delete pending[id];
      return p;
    }

    function waiting() {
      return Object.keys(pending).filter(function (id) {
        return isForCommander(pending[id].name);
      });
    }

    return {
      tell: tell, call: call, take: take,
      waits: function () {
        return waiting().length > 0;
      },
      letGo: function (why) {
        waiting().forEach(function (id) {
          take(id).reject(new Error(why));
        });
      }
    };
  }

  window.CommanderCalls = { create: create };
})();
