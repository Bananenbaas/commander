/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var SPACE = "http://www.w3.org/2000/svg";
  var SIGNS = {
    help: ["M21 12A9 9 0 1 1 3 12A9 9 0 1 1 21 12", "M9.5 9.5c0-3.5 5-3.2 5 0 0 2-2.5 2-2.5 4M12 17v.1"],
    plus: ["M12 5v14M5 12h14"],
    text: ["M5 7V4.5h14V7M12 4.5v15M9 19.5h6"],
    plugin: ["M9 3v5M15 3v5M6 8h12v3a6 6 0 0 1-12 0zM12 17v4"],
    picture: ["M5 4.5h14a1.5 1.5 0 0 1 1.5 1.5v12a1.5 1.5 0 0 1-1.5 1.5H5a1.5 1.5 0 0 1-1.5-1.5V6A1.5 1.5 0 0 1 5 4.5z",
      "M10.7 10a1.7 1.7 0 1 1-3.4 0a1.7 1.7 0 1 1 3.4 0", "M4 17l5-4 3.5 3 3-3 5 4.5"],
    more: ["M9 5l7 7-7 7"],
    open: ["M6 9.5l6 6 6-6"],
    back: ["M15 5l-7 7 7 7"],
    check: ["M5 12.5l4.5 4.5L19 7.5"],
    search: ["M17 10.5a6.5 6.5 0 1 1-13 0a6.5 6.5 0 1 1 13 0M15.5 15.5L21 21"],
    up: ["M12 19V5M6 11l6-6 6 6"],
    down: ["M12 5v14M6 13l6 6 6-6"],
    remove: ["M6 6l12 12M18 6L6 18"],
    bin: ["M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5"],
    drop: ["M12.5 9.5L5 17v2.5h2.5L15 12M11 8l5.5 5.5M13.5 8.5l3-3a1.8 1.8 0 0 1 2.6 2.6l-3 3"],
    warning: ["M12 4L2.5 20h19zM12 10v4.5M12 17.2v.1"]
  };

  function sign(name) {
    var svg = document.createElementNS(SPACE, "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("aria-hidden", "true");
    svg.setAttribute("class", "bsign");
    SIGNS[name].forEach(function (d) {
      var path = document.createElementNS(SPACE, "path");
      path.setAttribute("d", d);
      svg.appendChild(path);
    });
    return svg;
  }

  window.CommanderSigns = { sign: sign };
})();