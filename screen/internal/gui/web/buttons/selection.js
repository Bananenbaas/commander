/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function span(from, to) {
    var out = [];
    for (var at = Math.min(from, to); at <= Math.max(from, to); at++) {
      out.push(at);
    }
    return out;
  }

  function create(isThere) {
    var list = [0];
    var here = 0;
    var start = 0;

    function one(position) {
      list = [position];
      here = start = position;
    }

    function take(positions, at) {
      var found = positions.filter(function (position, i) {
        return isThere(position) && positions.indexOf(position) === i;
      }).sort(function (a, b) {
        return a - b;
      });
      list = found.length ? found : [at];
      here = at;
    }

    function places() {
      if (list.length > 1 && !list.every(isThere)) {
        take(list, here);
      }
      return list.slice();
    }

    return {
      one: one, places: places,
      group: function (positions, at) {
        start = at;
        take(positions, at);
      },
      here: function () {
        return here;
      },
      go: function (position) {
        here = position;
      },
      toggle: function (position) {
        var others = places().filter(function (at) {
          return at !== position;
        });
        here = position;
        if (isThere(position)) {
          start = position;
          take(list.indexOf(position) < 0 ? others.concat(position) : others, position);
        }
      },
      range: function (position, adds) {
        take((adds ? list : []).concat(span(start, position)), position);
      },
      every: function (positions) {
        take(positions, here);
      },
      back: function () {
        one(isThere(here) ? here : places()[0]);
      },
      moved: function (from, to) {
        var at = places();
        if (at.length > 1 || at[0] === from) {
          one(to);
        } else if (at[0] === to) {
          one(from);
        }
      }
    };
  }

  window.CommanderButtonSelection = { create: create };
})();