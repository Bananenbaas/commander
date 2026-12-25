/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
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

  // replaceKeeping makes nodes the children of parent. A node already in
  // parent stays where it is instead of being taken out and put back, so
  // the focus inside it survives.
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

  window.CommanderCommon = { newest: newest, replaceKeeping: replaceKeeping };
})();
