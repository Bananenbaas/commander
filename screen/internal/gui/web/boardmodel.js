/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var master = {
    size: [244, 305],
    ports: [[16, 12], [32, 12], [54, 16], [84, 16], [106, 12], [124, 20]],
    cover: { x: 12, y: 10, w: 32, h: 138 },
    low: { x: 4, y: 178, w: 26, h: 88 },
    bar: { x: 12, y: 195, w: 8, h: 46 },
    cpuPower: [{ x: 58, y: 5 }, { x: 78, y: 5 }],
    cpu: { x: 116, y: 86, w: 58 },
    memory: { x: 174, y: 20, n: 4 },
    power: { x: 233, y: 70 },
    slots: { x: 44, list: [["x16", 174], ["x1", 194.3], ["x16", 235], ["x1", 255.3], ["x16", 275.6]] },
    chipset: { x: 184, y: 184, w: 40 },
    storage: [240, 263],
    battery: { x: 112, y: 194.3 },
    headers: { y: 297, list: [[96, 20], [168, 20]] },
    led: { c2: [226, 9.5], d2: [226, 24.5], d1: [42, 296], c1: [62.5, 296] },
    lights: [
      { zone: "io_cover", parts: ["cover"], side: "left", lines: [{ from: ["cover", "left", 77] }] },
      { zone: "pcie", parts: ["bar"], side: "left", lines: [{ from: ["bar", "left", 218] }] },
      { zone: "d_led", parts: ["d1", "d2"], side: "left", lines: [
        { from: ["d1", "bottom", 42], via: [[42, 314]] },
        { from: ["d2", "bottom", 221], via: [[221, 214.6], [37, 214.6]], to: ["d1", "top", 37] }
      ] },
      { zone: "led_c", parts: ["c1", "c2"], side: "right", lines: [
        { from: ["c2", "right", 9.5] },
        { from: ["c1", "bottom", 62.5], via: [[62.5, 314]] }
      ] }
    ]
  };

  var models = { x570_aorus_master: master };

  function drawing(product, ids) {
    var key = product.toLowerCase().replace(/ /g, "_");
    var board = models[key];
    if (!board || !board.lights || ids.length !== board.lights.length) {
      return null;
    }
    return board.lights.every(function (light) {
      return ids.indexOf(light.zone) >= 0;
    }) ? board : null;
  }

  window.CommanderBoardModel = { drawing: drawing };
})();
