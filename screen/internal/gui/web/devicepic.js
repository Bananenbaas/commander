/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var LAMPS = {
    logo: { dot: [100, 240], r: 12, label: "left" },
    wheel: { on: 2, label: "right" },
    strip: { rim: 246 }
  };

  function mouse(zones) {
    var isKnown = zones.every(function (z) {
      return Object.prototype.hasOwnProperty.call(LAMPS, z.id);
    });
    if (!isKnown) {
      return null;
    }
    return Object.assign({
      lamps: zones.map(function (z) {
        return LAMPS[z.id];
      })
    }, window.CommanderMousePic.SHAPE);
  }

  function keyboard(look, name) {
    var isLit = !!look && look.effect === "color";
    return window.CommanderKeyboardPic.full(isLit ? look.colors[0] : "", isLit ? look.brightness : 0, name);
  }

  window.CommanderDevicePic = { mouse: mouse, keyboard: keyboard };
})();