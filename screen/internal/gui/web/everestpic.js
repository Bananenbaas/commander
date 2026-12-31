/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var board = window.CommanderKeyboardPic;
  var UNIT = board.UNIT;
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

  function numberPad(svg, keys, x) {
    chassis(svg, x, UNIT * 4 + 16);
    var screens = shape(svg, "g", { fill: "var(--bg-raised)", "stroke-width": 1.4 });
    function pad(col, row, width, height) {
      board.key(row ? keys : screens, TOP, x + 8 + col * UNIT, row, width || 1, height || 1);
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

  function light(keys, settings, left, right) {
    var colors = settings.kind === "rainbow" ? RAINBOW : [settings.color, settings.color2];
    var gradient = settings.effect === "wave" || settings.effect === "tornado";
    board.light(keys, settings.effect === "off" ? "" : colors[0], settings.brightness);
    if (gradient && colors[1]) {
      Array.from(keys.children).forEach(function (k) {
        var t = (Number(k.getAttribute("x")) - left) / (right - left);
        k.setAttribute("fill", shade(colors, t));
      });
    }
  }

  function create(has, settings, name) {
    var left = has.numpad === "left" ? 16 : LEFT - 10;
    var right = LEFT - 10 + WIDTH + (has.numpad === "right" ? 148 : 0);
    var svg = board.picture(((left + right) / 2 - 480) + " 0 960 330", name);
    chassis(svg, LEFT - 10, WIDTH);
    if (has.dock === "left" || has.dock === "right") {
      dock(svg, has.dock === "left" ? LEFT + 4 : LEFT + WIDTH - 246);
    }
    var keys = shape(svg, "g", { class: "evkeys", stroke: "none" });
    board.rows(keys, LEFT, TOP);
    if (has.numpad === "left" || has.numpad === "right") {
      numberPad(svg, keys, has.numpad === "left" ? left : right - 136);
    }
    svg.appendChild(keys);
    light(keys, settings, left, right);
    return svg;
  }

  window.CommanderEverestPic = { create: create, rainbow: RAINBOW };
})();
