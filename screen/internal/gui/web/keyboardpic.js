/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var UNIT = 30;
  var GAP = 4;
  var EDGE = 14;
  var UNITS_WIDE = 22.5;
  var UNITS_HIGH = 6.35;
  var ROWS = [
    [1, -1].concat(ones(4), -0.5, ones(4), -0.5, ones(4), -0.25, ones(3)),
    ones(13).concat(2, -0.25, ones(3)),
    [1.5].concat(ones(12), 1.5, -0.25, ones(3)),
    [1.75].concat(ones(11), 2.25),
    [2.25].concat(ones(10), 2.75, -1.25, 1),
    [1.25, 1.25, 1.25, 6.25, 1.25, 1.25, 1.25, 1.25, -0.25, 1, 1, 1]
  ];
  var PAD = [[], [-0.25, 1, 1, 1, 1], [-0.25, 1, 1, 1], [-3.5, 1, 1, 1], [-1.25, 1, 1, 1], [-0.25, 2, 1]];
  var node = window.CommanderMousePic.node;

  function ones(count) {
    return Array(count).fill(1);
  }

  function picture(viewBox, name) {
    return node("svg", {
      viewBox: viewBox, role: "img", "aria-label": name, focusable: "false",
      fill: "var(--bg-sunk)", stroke: "var(--text-muted)", "stroke-width": "1.6"
    });
  }

  function key(parent, top, x, row, width, height) {
    var y = top + (row ? row + 0.35 : 0) * UNIT;
    node("rect", {
      x: x + GAP / 2, y: y + GAP / 2, rx: 4,
      width: width * UNIT - GAP, height: height * UNIT - GAP
    }, parent);
  }

  function rows(keys, left, top, more) {
    ROWS.forEach(function (widths, index) {
      var x = left;
      widths.concat(more ? more[index] : []).forEach(function (w) {
        if (w > 0) {
          key(keys, top, x, index, w, 1);
        }
        x += Math.abs(w) * UNIT;
      });
    });
  }

  function level(value) {
    return 0.22 + 0.78 * value / 100;
  }

  function light(keys, color, brightness) {
    keys.setAttribute("fill", color || "var(--line)");
    keys.setAttribute("opacity", color ? level(brightness) : 1);
  }

  function full(color, brightness, name) {
    var width = UNITS_WIDE * UNIT + 2 * EDGE;
    var height = UNITS_HIGH * UNIT + 2 * EDGE;
    var svg = picture("-2 -2 " + (width + 4) + " " + (height + 4), name);
    node("rect", { x: 0, y: 0, width: width, height: height, rx: 10 }, svg);
    var keys = node("g", { class: "evkeys", stroke: "none" }, svg);
    rows(keys, EDGE, EDGE, PAD);
    key(keys, EDGE, EDGE + 21.5 * UNIT, 2, 1, 2);
    key(keys, EDGE, EDGE + 21.5 * UNIT, 4, 1, 2);
    light(keys, color, brightness);
    return svg;
  }

  window.CommanderKeyboardPic = { UNIT: UNIT, picture: picture, key: key, rows: rows, level: level, light: light, full: full };
})();