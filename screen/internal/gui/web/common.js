/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var LINGER_MS = 300;

  function newest() {
    var last = 0;
    return function () {
      last += 1;
      var mine = last;
      return function () {
        return mine === last;
      };
    };
  }

  function replaceKeeping(parent, nodes) {
    var keep = new Set(nodes);
    Array.prototype.slice.call(parent.childNodes).forEach(function (c) {
      if (!keep.has(c)) {
        parent.removeChild(c);
      }
    });
    var at = parent.firstChild;
    nodes.forEach(function (n) {
      if (n === at) {
        at = at.nextSibling;
      } else {
        parent.insertBefore(n, at);
      }
    });
  }

  function linger(end) {
    var timer = 0;

    function stay() {
      clearTimeout(timer);
      timer = 0;
    }

    function leave() {
      if (!timer) {
        timer = setTimeout(function () {
          timer = 0;
          end();
        }, LINGER_MS);
      }
    }

    return { stay: stay, leave: leave };
  }

  window.CommanderCommon = { newest: newest, replaceKeeping: replaceKeeping, linger: linger };
})();
