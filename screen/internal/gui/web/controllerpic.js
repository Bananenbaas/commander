/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var MOUSE = window.CommanderMousePic;
  var node = MOUSE.node;
  var MOST_IN_ONE_COLUMN = 4;
  var WIDTH = { one: 100, two: 180 };
  var LEAST_FOR_TWO = 550;
  var MIDDLE = 160;
  var CORNER = 16;
  var SCREW = { in: 17, r: 4.5 };
  var PORT = { x: 13, w: 46, h: 30, r: 5 };
  var PINS = [0.2, 0.4, 0.6, 0.8];
  var NUMBER = { beside: 13, down: 5.6 };
  var GAP = 2.4;
  var RING = 2.2;
  var REACH = GAP + RING + 1.5;

  var uid = 0;

  function f1(v) {
    return (Math.round(v * 10) / 10).toString();
  }

  function rows(count) {
    return count > MOST_IN_ONE_COLUMN ? Math.ceil(count / 2) : count;
  }

  function isTall(count) {
    return rows(count) > 3;
  }

  function sizeOf(count) {
    var high = Math.max(130, rows(count) * (isTall(count) ? 88 : 104));
    return { w: count > MOST_IN_ONE_COLUMN ? WIDTH.two : WIDTH.one, h: high, top: MIDDLE - high / 2 };
  }

  function places(count, size) {
    var left = rows(count);
    var out = [];
    for (var i = 0; i < count; i++) {
      var isLeft = i < left;
      out.push({
        dir: isLeft ? -1 : 1,
        x: isLeft ? PORT.x : size.w - PORT.x - PORT.w,
        y: size.top + size.h * ((isLeft ? i : i - left) + 0.5) / left
      });
    }
    return out;
  }

  function port(g, at, more, cls) {
    return node("rect", {
      x: f1(at.x - more), y: f1(at.y - PORT.h / 2 - more), width: f1(PORT.w + 2 * more), height: f1(PORT.h + 2 * more), rx: f1(PORT.r + more), "class": cls
    }, g);
  }

  function number(g, at, text, isEmpty) {
    var x = at.dir < 0 ? at.x + PORT.w + NUMBER.beside : at.x - NUMBER.beside;
    node("text", { x: f1(x), y: f1(at.y + NUMBER.down), "text-anchor": "middle", "class": "cp-num" + (isEmpty ? " cp-none" : "") }, g).textContent = text;
  }

  function open(g, at) {
    port(g, at, 0, "mb-quiet cp-open");
    PINS.forEach(function (part) {
      node("path", { d: "M" + f1(at.x + PORT.w * part) + " " + f1(at.y - 4) + "v8", "class": "mb-quiet cp-pin" }, g);
    });
  }

  function used(g, at, light) {
    port(g, at, 0, "mb-well");
    if (light) {
      var fill = port(g, at, 0, "cp-light");
      fill.style.fill = light.color;
      fill.style.opacity = String(MOUSE.levelOpacity(light.level));
    }
    port(g, at, 0, "mb-edge");
  }

  function ring(g, defs, at, size) {
    var id = "cp" + (++uid);
    var area = { x: -20, y: -40, width: size.w + 40, height: 420 };
    var mask = node("mask", Object.assign({ id: id, maskUnits: "userSpaceOnUse" }, area), defs);
    node("rect", Object.assign({ fill: "var(--paint-text)" }, area), mask);
    port(mask, at, GAP, "").setAttribute("fill", "var(--button-back)");
    port(g, at, GAP + RING, "cp-ring").setAttribute("mask", "url(#" + id + ")");
  }

  function draw(g, model, opts) {
    var size = sizeOf(model.zones.length);
    var defs = node("defs", {}, g);
    var out = Object.create(null);
    node("rect", { x: 0, y: f1(size.top), width: size.w, height: size.h, rx: CORNER, "class": "mp-body" }, g);
    [size.top + SCREW.in, size.top + size.h - SCREW.in].forEach(function (y) {
      node("circle", { cx: size.w / 2, cy: f1(y), r: SCREW.r, "class": "mb-quiet" }, g);
    });
    var all = places(model.zones.length, size).map(function (at, i) {
      return { key: "l" + i, at: at, isEmpty: !!model.zones[i].empty, text: String(i + 1) };
    });
    all.forEach(function (one) {
      var at = one.at;
      number(g, at, one.text, one.isEmpty);
      if (one.isEmpty) {
        open(g, at);
        out[one.key] = { dir: at.dir, y: at.y, lines: [] };
        return;
      }
      used(g, at, (opts.lit || {})[one.key]);
      if (opts.selected === one.key) {
        ring(g, defs, at, size);
      }
      out[one.key] = { dir: at.dir, y: at.y, start: [at.dir < 0 ? at.x - REACH : at.x + PORT.w + REACH, at.y] };
    });
    all.forEach(function (one) {
      if (!one.isEmpty && (opts.pickable || []).indexOf(one.key) >= 0) {
        port(g, one.at, 5, "mp-hit").addEventListener("click", function () {
          opts.onPick(one.key);
        });
      }
    });
    return out;
  }

  function stage(model, opts) {
    var count = model.zones.length;
    var high = isTall(count) ? 380 : 340;
    var made = MOUSE.stage(model, Object.assign({}, opts, {
      view: { y: MIDDLE - high / 2, h: high },
      edges: [0, sizeOf(count).w],
      edge: 4,
      draw: draw
    }));
    made.node.classList.toggle("cp-tall", isTall(count));
    return made;
  }

  function least(count) {
    return count > MOST_IN_ONE_COLUMN ? LEAST_FOR_TWO : 0;
  }

  window.CommanderControllerPic = { stage: stage, least: least };
})();
