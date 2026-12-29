/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var SIZE = 260;
  var MID = SIZE / 2;
  var ARC = 280;
  var BOX = "M4 5h16v14H4z";
  var CHIP = "M7 7h10v10H7z";
  var ICONS = {
    clock: ["M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18", "M12 7v5l3.5 2"],
    profile: ["M12 4a4 4 0 1 0 0 8a4 4 0 0 0 0-8", "M4.5 20c1-4 4-5.5 7.5-5.5s6.5 1.5 7.5 5.5"],
    lighting: ["M12 3a6 6 0 0 0-3.5 10.9c.8.7 1 1.3 1 2.1h5c0-.8.2-1.4 1-2.1A6 6 0 0 0 12 3", "M10 20h4"],
    volume: ["M4 9.5v5h3.5l4.5 4v-13l-4.5 4z", "M15.5 9a4 4 0 0 1 0 6", "M18 6.5a8 8 0 0 1 0 11"],
    brightness: ["M12 8a4 4 0 1 0 0 8a4 4 0 0 0 0-8", "M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4"],
    pcInfo: ["M4 17a8.5 8.5 0 1 1 16 0", "M12 15l4-5"],
    apm: ["M12 6a7.5 7.5 0 1 0 0 15a7.5 7.5 0 0 0 0-15", "M12 10v3.5M9.5 2.5h5"],
    stopwatch: ["M12 6a7.5 7.5 0 1 0 0 15a7.5 7.5 0 0 0 0-15", "M12 13.5l3-3M9.5 2.5h5M12 2.5V6M18.2 6.3l1.3 1.3"],
    timer: ["M7 3h10M7 21h10", "M8 3v3.5c0 2.5 4 3.5 4 5.5s-4 3-4 5.5V21M16 3v3.5c0 2.5-4 3.5-4 5.5s4 3 4 5.5V21"],
    cpu: [CHIP, "M10 10h4v4h-4z", "M9.5 7V4M14.5 7V4M9.5 20v-3M14.5 20v-3M7 9.5H4M7 14.5H4M20 9.5h-3M20 14.5h-3"],
    gpu: ["M3 6v14", "M3 8h18v9H3", "M9 10a2.5 2.5 0 1 0 0 5a2.5 2.5 0 0 0 0-5M16 10a2.5 2.5 0 1 0 0 5a2.5 2.5 0 0 0 0-5", "M7 17v2.5h6V17"],
    disk: ["M12 4c-4.4 0-8 1.3-8 3s3.6 3 8 3s8-1.3 8-3s-3.6-3-8-3", "M4 7v10c0 1.7 3.6 3 8 3s8-1.3 8-3V7", "M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"],
    internet: ["M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18", "M3 12h18", "M12 3c-5 5-5 13 0 18M12 3c5 5 5 13 0 18"],
    memory: ["M3 7h18v9H3z", "M7 10v3M11 10v3M15 10v3M18 10v3", "M6 16v2.5M10 16v2.5M14 16v2.5M18 16v2.5"],
    picture: [BOX, "M4 16l4.5-4.5l4 4l2.5-2.5l5 5", "M15.5 8a1.3 1.3 0 1 0 0 2.6a1.3 1.3 0 0 0 0-2.6"]
  };

  function shape(tag, attrs, parent) {
    return window.CommanderMousePic.node(tag, attrs, parent);
  }

  function lines(parent, name) {
    ICONS[name].forEach(function (d) {
      shape("path", { d: d, "stroke-width": 1.8 }, parent);
    });
  }

  function icon(name) {
    var svg = shape("svg", { width: 20, height: 20, viewBox: "0 0 24 24", "aria-hidden": "true", focusable: "false", class: "evicon" });
    lines(svg, name);
    return svg;
  }

  function write(svg, y, size, words, quiet) {
    shape("text", { x: MID, y: y, "font-size": size, class: quiet ? "evquiet" : "" }, svg).textContent = words;
  }

  function dial(title) {
    return shape("svg", { viewBox: "0 0 " + SIZE + " " + SIZE, role: "img", "aria-label": title, focusable: "false" });
  }

  function at(angle, radius) {
    return [MID + radius * Math.cos(angle), MID + radius * Math.sin(angle)].join(" ");
  }

  function menu(title, menus, picked, color) {
    var svg = dial(title);
    menus.forEach(function (m, i) {
      var turn = menus.length > 1 ? i * ARC / (menus.length - 1) - ARC / 2 : 0;
      var angle = (turn - 90) * Math.PI / 180;
      var on = m.id === picked;
      var g = shape("g", { class: "evmenuicon" + (on ? "" : " evdim"), transform: "translate(" + at(angle, 92) + ") scale(1.17) translate(-12 -12)" }, svg);
      lines(g, m.id);
      if (on) {
        shape("path", { d: "M" + at(angle - 0.24, 119) + " A119 119 0 0 1 " + at(angle + 0.24, 119), class: "evmark", stroke: color, "stroke-width": 7 }, svg);
        write(svg, 137, 20, m.name);
      }
    });
    return svg;
  }

  function analog(svg, color) {
    for (var i = 0; i < 12; i++) {
      var angle = i * Math.PI / 6;
      shape("path", { d: "M" + at(angle, 104) + "L" + at(angle, 114), class: "evdim", "stroke-width": i % 3 ? 2 : 4 }, svg);
    }
    shape("path", { d: "M130 130L88 106M130 130L178 62", "stroke-width": 6 }, svg);
    shape("circle", { cx: MID, cy: MID, r: 6, fill: color }, svg);
  }

  function screen(title, shows, form, color) {
    var svg = dial(title);
    if (shows.id !== "clock") {
      lines(shape("g", { class: "evshows", transform: "translate(94 62) scale(3)" }, svg), shows.id);
      write(svg, 178, 20, shows.name);
    } else if (form === "analog") {
      analog(svg, color);
    } else {
      write(svg, 146, 52, "10:42");
      write(svg, 178, 17, "Dec 29", true);
    }
    return svg;
  }

  window.CommanderEverestDockPic = { icon: icon, menu: menu, screen: screen };
})();
