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
    var late = {};
    var settingsTurn = Promise.resolve();

    function tell(name, args) {
      last += 1;
      post({ id: last, call: name, args: args });
      return last;
    }

    function ask(name, args, later) {
      return new Promise(function (resolve, reject) {
        pending[tell(name, args)] = { resolve: resolve, reject: reject, name: name };
        pending[last].later = later;
        if (isForCommander(name)) {
          onAsk();
        }
      });
    }

    function call(name, args, later) {
      if (ALL_SETTINGS.indexOf(name) < 0) {
        return ask(name, args, later);
      }
      var answer = settingsTurn.then(function () {
        return ask(name, args, later);
      });
      settingsTurn = answer.then(function () {}, function () {});
      return answer;
    }

    function save(from, name, args, on) {
      var before = lateFrom(from);
      return before ? waitFor(before).then(on.again, on.failed) : call(name, args, whenLate(from, name, on)).then(function (res) {
        return on.took(res, false);
      }, function (err) {
        return on.failed(err, false);
      });
    }

    function lateFrom(from) {
      return Object.keys(late).map(function (id) {
        return late[id];
      }).filter(function (one) {
        return one.from === from;
      })[0];
    }

    function waitFor(before) {
      return new Promise(function (resolve, reject) {
        last += 1;
        pending[last] = { resolve: resolve, reject: reject, name: before.name };
        before.waiting.push(last);
        onAsk();
      });
    }

    function whenLate(from, name, on) {
      var waiting = [];
      function goOn() {
        waiting.map(take).filter(Boolean).forEach(function (one) {
          one.resolve();
        });
      }
      function end(tell) {
        return function (answer) {
          var counts = !!answer && answer.ok === true || on.waits();
          Promise.resolve(counts ? tell(answer, true) : on.dropped && on.dropped()).then(goOn, goOn);
        };
      }
      return { from: from, name: name, waiting: waiting, resolve: end(on.took), reject: end(on.failed) };
    }

    function takeFrom(list, id) {
      var p = Object.prototype.hasOwnProperty.call(list, id) ? list[id] : null;
      delete list[id];
      return p;
    }

    function take(id) {
      return takeFrom(pending, id) || takeFrom(late, id);
    }

    function waiting() {
      return Object.keys(pending).filter(function (id) {
        return isForCommander(pending[id].name);
      });
    }

    return {
      tell: tell, call: call, save: save, take: take,
      waits: function () {
        return waiting().length > 0;
      },
      letGo: function (why) {
        waiting().forEach(function (id) {
          var p = take(id);
          if (p.later) {
            late[id] = p.later;
          }
          p.reject(Object.assign(new Error(why), { unanswered: !!p.later }));
        });
      }
    };
  }

  window.CommanderCalls = { create: create };
})();
