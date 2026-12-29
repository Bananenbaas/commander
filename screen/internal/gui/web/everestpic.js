/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var UNIT = 30;
  var GAP = 4;
  var TOP = 94;
  var LEFT = 170;
  var WIDTH = 18.25 * UNIT + 20;
  var HEIGHT = 6.35 * UNIT + 26;
  var RAINBOW = window.CommanderMousePic.CYCLE;

  function shape(parent, tag, attrs) {
    return window.CommanderMousePic.node(tag, attrs, parent);
  }

  function chassis(svg, x, width) {
    shape(svg, "rect", { x: x, y: TOP - 10, width: width, height: HEIGHT, rx: 10 });
  }

  function dock(svg, x) {
    var body = shape(svg, "g", { transform: "translate(" + x + " 18)" });
    shape(body, "rect", { width: 222, height: 58, rx: 29 });
    for (var i = 0; i < 5; i++) {
      shape(body, "circle", { cx: 32 + i * 26, cy: 29, r: 9, fill: "none", "stroke-width": 1.4 });
    }
    shape(body, "circle", { cx: 190, cy: 29, r: 32, fill: "var(--bg-raised)" });
    shape(body, "circle", { cx: 190, cy: 29, r: 25, fill: "none", "stroke-width": 1 });
  }

  function key(parent, x, row, width, height) {
    var y = TOP + (row ? row + 0.35 : 0) * UNIT;
    shape(parent, "rect", {
      x: x + GAP / 2, y: y + GAP / 2, rx: 4,
      width: width * UNIT - GAP, height: height * UNIT - GAP
    });
  }

  function keyboard(keys) {
    function ones(count) {
      return Array(count).fill(1);
    }

    function row(index, widths) {
      var x = LEFT;
      widths.forEach(function (w) {
        if (w > 0) {
          key(keys, x, index, w, 1);
        }
        x += Math.abs(w) * UNIT;
      });
    }

    row(0, [1, -1].concat(ones(4), -0.5, ones(4), -0.5, ones(4), -0.25, ones(3)));
    row(1, ones(13).concat(2, -0.25, ones(3)));
    row(2, [1.5].concat(ones(12), 1.5, -0.25, ones(3)));
    row(3, [1.75].concat(ones(11), 2.25));
    row(4, [2.25].concat(ones(10), 2.75, -1.25, 1));
    row(5, [1.25, 1.25, 1.25, 6.25, 1.25, 1.25, 1.25, 1.25, -0.25, 1, 1, 1]);
  }

  function numberPad(svg, keys, x) {
    chassis(svg, x, UNIT * 4 + 16);
    var screens = shape(svg, "g", { fill: "var(--bg-raised)", "stroke-width": 1.4 });
    function pad(col, row, width, height) {
      key(row ? keys : screens, x + 8 + col * UNIT, row, width || 1, height || 1);
    }

    for (var col = 0; col < 4; col++) {
      pad(col, 0);
      pad(col, 1);
      if (col < 3) {
        pad(col, 2);
        pad(col, 3);
        pad(col, 4);
      }
    }
    pad(3, 2, 1, 2);
    pad(3, 4, 1, 2);
    pad(0, 5, 2);
    pad(2, 5);
  }

  function shade(colors, position) {
    var place = position * (colors.length - 1);
    var i = Math.floor(place);
    var part = place - i;
    var rgb = [1, 3, 5].map(function (start) {
      var a = parseInt(colors[i].slice(start, start + 2), 16);
      var b = parseInt(colors[i + 1].slice(start, start + 2), 16);
      return Math.round(a + (b - a) * part);
    });
    return "#" + rgb.map(function (value) {
      return value.toString(16).padStart(2, "0");
    }).join("");
  }

  function level(value) {
    return 0.22 + 0.78 * value / 100;
  }

  function light(keys, settings, left, right) {
    var colors = settings.kind === "rainbow" ? RAINBOW : [settings.color, settings.color2];
    var gradient = settings.effect === "wave" || settings.effect === "tornado";
    keys.setAttribute("fill", settings.effect === "off" ? "var(--line)" : colors[0]);
    keys.setAttribute("opacity", settings.effect === "off" ? 1 : level(settings.brightness));
    if (gradient && colors[1]) {
      Array.from(keys.children).forEach(function (k) {
        var t = (Number(k.getAttribute("x")) - left) / (right - left);
        k.setAttribute("fill", shade(colors, t));
      });
    }
  }

  function create(board, settings, name) {
    var svg = window.CommanderMousePic.node("svg");
    var left = board.numpad === "left" ? 16 : LEFT - 10;
    var right = LEFT - 10 + WIDTH + (board.numpad === "right" ? 148 : 0);
    svg.setAttribute("viewBox", ((left + right) / 2 - 480) + " 0 960 330");
    svg.setAttribute("role", "img");
    svg.setAttribute("aria-label", name);
    svg.setAttribute("focusable", "false");
    svg.setAttribute("fill", "var(--bg-sunk)");
    svg.setAttribute("stroke", "var(--text-muted)");
    svg.setAttribute("stroke-width", "1.6");
    chassis(svg, LEFT - 10, WIDTH);
    if (board.dock === "left" || board.dock === "right") {
      dock(svg, board.dock === "left" ? LEFT + 4 : LEFT + WIDTH - 246);
    }
    var keys = shape(svg, "g", { class: "evkeys", stroke: "none" });
    keyboard(keys);
    if (board.numpad === "left" || board.numpad === "right") {
      numberPad(svg, keys, board.numpad === "left" ? left : right - 136);
    }
    svg.appendChild(keys);
    light(keys, settings, left, right);
    return svg;
  }

  window.CommanderEverestPic = { create: create, level: level, rainbow: RAINBOW };
})();
