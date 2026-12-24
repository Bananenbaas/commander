/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var RealDate = window.Date;
  var start = RealDate.UTC(2026, 11, 1, 9, 0, 0);
  var now = start;
  var timers = new Map();
  var lastTimer = 0;
  var hop = new MessageChannel();
  var hops = [];

  hop.port1.onmessage = function () {
    hops.shift()();
  };

  function settle() {
    return new Promise(function (resolve) {
      hops.push(resolve);
      hop.port2.postMessage(null);
    });
  }

  function add(fn, ms, every, args) {
    if (typeof fn !== "function") {
      throw new TypeError("a timer needs a function");
    }
    lastTimer += 1;
    var wait = Math.max(0, Number(ms) || 0);
    timers.set(lastTimer, { id: lastTimer, fn: fn, args: args, at: now + wait, every: every ? Math.max(1, wait) : 0 });
    return lastTimer;
  }

  function remove(id) {
    timers.delete(id);
  }

  function due(until) {
    var next = null;
    timers.forEach(function (t) {
      if (t.at <= until && (!next || t.at < next.at)) {
        next = t;
      }
    });
    return next;
  }

  async function forward(ms) {
    var until = now + ms;
    await settle();
    for (var t = due(until); t; t = due(until)) {
      now = Math.max(now, t.at);
      if (t.every) {
        t.at = now + t.every;
      } else {
        timers.delete(t.id);
      }
      try {
        t.fn.apply(window, t.args);
      } catch (err) {
        window.reportError(err);
      }
      await settle();
    }
    now = until;
  }

  window.setTimeout = function (fn, ms) {
    return add(fn, ms, false, Array.prototype.slice.call(arguments, 2));
  };
  window.setInterval = function (fn, ms) {
    return add(fn, ms, true, Array.prototype.slice.call(arguments, 2));
  };
  window.clearTimeout = remove;
  window.clearInterval = remove;
  window.Date = new Proxy(RealDate, {
    construct: function (target, args, made) {
      return Reflect.construct(target, args.length ? args : [now], made);
    },
    apply: function () {
      return new RealDate(now).toString();
    },
    get: function (target, name) {
      return name === "now" ? function () { return now; } : Reflect.get(target, name);
    }
  });
  Object.defineProperty(Event.prototype, "timeStamp", {
    get: function () {
      return now - start;
    }
  });
  window.performance.now = function () {
    return now - start;
  };

  function sleep(ms) {
    now += ms;
    return forward(0);
  }

  window.testClock = { forward: forward, sleep: sleep };
}());
