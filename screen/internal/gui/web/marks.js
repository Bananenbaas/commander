/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var deviceOffer = o.deviceOffer;
    var pluginOffers = o.pluginOffers;

    var SVG_NS = "http://www.w3.org/2000/svg";

    function svgEl(tag, attrs) {
      var n = document.createElementNS(SVG_NS, tag);
      Object.keys(attrs).forEach(function (k) {
        n.setAttribute(k, attrs[k]);
      });
      return n;
    }

    function markSvg() {
      return svgEl("svg", { viewBox: "0 0 16 16", width: "16", height: "16", "aria-hidden": "true", focusable: "false" });
    }

    function plusMark() {
      var s = markSvg();
      s.appendChild(svgEl("path", { d: "M8 3.5v9M3.5 8h9", fill: "none", stroke: "currentColor", "stroke-width": "1.5", "stroke-linecap": "round" }));
      return s;
    }

    function triangleMark(page) {
      var id = "nav-cut-" + page.replace(/[^a-z0-9]/gi, "");
      var s = markSvg();
      var mask = svgEl("mask", { id: id, maskUnits: "userSpaceOnUse", x: "0", y: "0", width: "16", height: "16" });
      mask.appendChild(svgEl("rect", { x: "0", y: "0", width: "16", height: "16", fill: "#fff" }));
      mask.appendChild(svgEl("rect", { x: "7.05", y: "5.2", width: "1.9", height: "4.9", rx: "0.95", fill: "#000" }));
      mask.appendChild(svgEl("circle", { cx: "8", cy: "12.15", r: "1.1", fill: "#000" }));
      s.appendChild(mask);
      s.appendChild(svgEl("path", { "class": "sign", d: "M8 2.1 L14.6 13.9 H1.4 Z", fill: "currentColor", stroke: "currentColor", "stroke-width": "1.6", "stroke-linejoin": "round", mask: "url(#" + id + ")" }));
      return s;
    }

    function iconRow(item, icon) {
      item.firstChild.classList.add("icon");
      item.firstChild.appendChild(icon);
      return item;
    }

    function strokeMark(paths) {
      var s = markSvg();
      var g = svgEl("g", { fill: "none", stroke: "currentColor", "stroke-width": "1.5", "stroke-linecap": "round", "stroke-linejoin": "round" });
      paths.forEach(function (p) {
        g.appendChild(svgEl(p[0], p[1]));
      });
      s.appendChild(g);
      return s;
    }

    function gearPath() {
      var d = "";
      var teeth = 8, ro = 7, ri = 5.35, half = Math.PI / teeth;
      for (var i = 0; i < teeth; i++) {
        var a = (i / teeth) * Math.PI * 2 - Math.PI / 2;
        [[ri, a - half * 0.95], [ro, a - half * 0.42], [ro, a + half * 0.42], [ri, a + half * 0.95]].forEach(function (p, j) {
          var x = (8 + p[0] * Math.cos(p[1])).toFixed(2);
          var y = (8 + p[0] * Math.sin(p[1])).toFixed(2);
          d += (i === 0 && j === 0 ? "M" : "L") + x + " " + y + " ";
        });
      }
      return d + "Z";
    }

    function gearMark() {
      return strokeMark([["path", { d: gearPath() }], ["circle", { cx: "8", cy: "8", r: "2.1" }]]);
    }

    function downloadMark() {
      var s = svgEl("svg", {
        viewBox: "0 0 24 24", width: "16", height: "16", fill: "none", stroke: "currentColor", "stroke-width": "1.8", "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true"
      });
      s.appendChild(svgEl("path", { d: "M12 4v10.5M7.5 10.5 12 15l4.5-4.5M4.5 15.5V19a1.5 1.5 0 0 0 1.5 1.5h12a1.5 1.5 0 0 0 1.5-1.5v-3.5" }));
      return s;
    }

    function updatesMark(offer) {
      var s = strokeMark([
        ["path", { d: "M8 2.25v7.5" }],
        ["path", { d: "M4.75 6.75 8 10l3.25-3.25" }],
        ["path", { d: "M2.25 10.5v2.25a.75.75 0 0 0 .75.75h10a.75.75 0 0 0 .75-.75V10.5" }]
      ]);
      if (offer || deviceOffer() || pluginOffers().length) {
        s.appendChild(o.dot());
      }
      return s;
    }

    function helpMark() {
      var s = strokeMark([
        ["circle", { cx: "8", cy: "8", r: "6.5" }],
        ["path", { d: "M6.15 6.3a1.9 1.9 0 0 1 3.7.55c0 1.25-1.85 1.6-1.85 2.75" }]
      ]);
      s.appendChild(svgEl("circle", { cx: "8", cy: "11.55", r: "0.85", fill: "currentColor" }));
      return s;
    }

    return {
      svgEl: svgEl,
      markSvg: markSvg,
      plusMark: plusMark,
      triangleMark: triangleMark,
      iconRow: iconRow,
      gearMark: gearMark,
      downloadMark: downloadMark,
      updatesMark: updatesMark,
      helpMark: helpMark
    };
  }

  window.CommanderMarks = { create: create };
})();
