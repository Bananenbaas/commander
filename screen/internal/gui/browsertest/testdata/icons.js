/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var SIDE = 64;
  var GRID = 24;
  var LINES = {
    gauge: "M4.5 18a9 9 0 1 1 15 0M12 14l4-5M12 14v.1",
    rise: "M12 15V4M7.5 8.500L12 4l4.500 4.500M4 20h16",
    drop: "M12 3.500c4 5 5.500 7.500 5.500 10.500a5.500 5.500 0 0 1-11 0c0-3 1.500-5.500 5.500-10.500zM9 14.500a3 3 0 0 0 2.500 2.500",
    shield: "M12 3.500l7 2.500v5.500c0 4.500-3 7.500-7 9-4-1.500-7-4.500-7-9V6z",
    ship: "M12 3l3 8 6 5v2l-7-1.500L12 20l-2-3.500L3 18v-2l6-5z",
    lamp: "M10 6v12a6 6 0 0 1 0-12zM14 8l6-2M14 12h7M14 16l6 2",
    gear: "M4 4.500h13M12 4.500v5.500M12 10a4.500 4.500 0 1 0 .1 0M12 14.500v.1",
    door: "M6 20.500V4h12v16.500M3.500 20.500h17M14.500 12v1",
    lock: "M5.500 11h13v9h-13zM8.500 11V8a3.500 3.500 0 0 1 7 0v3M12 14.500v2",
    jump: "M3 12h13M12 7.500l4.500 4.500-4.500 4.500M3 7h4M3 17h4M20.500 4v16",
    eye: "M2.500 12c5-7.500 14-7.500 19 0-5 7.500-14 7.500-19 0zM12 9.500a2.500 2.500 0 1 0 .1 0",
    fall: "M12 4v11M7.500 10.500L12 15l4.500-4.500M4 20h16",
    box: "M12 3.500l8 4v9l-8 4-8-4v-9zM4 7.500l8 4 8-4M12 11.500v9",
    aim: "M12 5a7 7 0 1 0 .1 0M12 2.500v5M12 16.500v5M2.500 12h5M16.500 12h5",
    heat: "M10 14.500V5a2 2 0 0 1 4 0v9.500a4 4 0 1 1-4 0zM12 9v8",
    round: "M8 20.500V10c0-3 2-5 4-6.500 2 1.500 4 3.500 4 6.500v10.500zM8 16h8",
    boost: "M6 12l6-6 6 6M6 18l6-6 6 6",
    compass: "M12 3.500a8.500 8.500 0 1 0 .1 0M15.500 8.500l-2 5-5 2 2-5z",
    power: "M8 6.500a7.500 7.500 0 1 0 8 0M12 3v8",
    other: "M12 3.500l7.500 4.250v8.500L12 20.500l-7.500-4.250v-8.500z"
  };
  var OF = [
    ["speed|limiter", "gauge"], ["altitude", "rise"], ["vertical", "boost"], ["heading", "compass"], ["boost", "boost"], ["fuel", "drop"], ["shield", "shield"], ["hull|ship_model", "ship"],
    ["light", "lamp"], ["gear", "gear"], ["lock", "lock"], ["door", "door"], ["quantum", "jump"], ["vision", "eye"], ["land", "fall"], ["cargo", "box"], ["ammo", "round"], ["heat", "heat"],
    ["weapon", "aim"], ["power|state", "power"], ["g_force", "fall"]
  ];

  function linesOf(id) {
    var found = OF.filter(function (one) {
      return new RegExp(one[0]).test(id);
    })[0];
    return LINES[found ? found[1] : "other"];
  }

  window.testIcon = function (id, side) {
    var c = document.createElement("canvas");
    c.width = c.height = side || SIDE;
    var g = c.getContext("2d");
    g.scale(c.width / GRID, c.height / GRID);
    g.strokeStyle = "#ffffff";
    g.lineWidth = 2;
    g.lineCap = g.lineJoin = "round";
    g.stroke(new Path2D(linesOf(id)));
    return c.toDataURL("image/png");
  };
}());