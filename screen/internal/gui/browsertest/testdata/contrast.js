/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var TEXT = 4.5;
  var SIGN = 3;
  var CONTROLS = "button, input, select, textarea, [role=option], [role=slider]";
  var OFF = ":disabled, [aria-disabled=true], [aria-disabled=true] *, button:disabled *";
  var COLOR = /(?:rgba?|hsla?|color|color-mix|oklab|oklch|lab|lch)\((?:[^()]|\([^()]*\))*\)/g;
  var pen = document.createElement("canvas").getContext("2d", { willReadFrequently: true });

  function solid(color) {
    pen.clearRect(0, 0, 1, 1);
    pen.fillStyle = "#000";
    pen.fillStyle = color;
    pen.fillRect(0, 0, 1, 1);
    return Array.from(pen.getImageData(0, 0, 1, 1).data);
  }

  function mix(front, back, share) {
    return [0, 1, 2].map(function (i) { return front[i] * share + back[i] * (1 - share); });
  }

  function over(front, back) {
    return mix(front, back, front[3] / 255);
  }

  function light(rgb) {
    return rgb.reduce(function (sum, v, i) {
      v /= 255;
      return sum + [0.2126, 0.7152, 0.0722][i] * (v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4));
    }, 0);
  }

  function ratio(a, b) {
    var one = light(a);
    var two = light(b);
    return Math.round(100 * (Math.max(one, two) + 0.05) / (Math.min(one, two) + 0.05)) / 100;
  }

  function lastColor(images) {
    var all = String(images).match(COLOR) || [];
    return all.length ? all[all.length - 1] : "transparent";
  }

  function chain(n) {
    var up = [];
    for (var e = n; e; e = e.parentElement) {
      up.unshift(e);
      if (e.matches("dialog[open], .btip")) {
        break;
      }
    }
    return up;
  }

  function fillOf(e, back) {
    var style = getComputedStyle(e);
    back = over(solid(style.backgroundColor), back);
    return style.backgroundImage === "none" || e.matches("input") ? back : over(solid(lastColor(style.backgroundImage)), back);
  }

  function covers(e, n) {
    var a = e.getBoundingClientRect();
    var b = n.getBoundingClientRect();
    return getComputedStyle(e).position === "absolute" && a.left <= b.left && a.top <= b.top && a.right >= b.right && a.bottom >= b.bottom;
  }

  function behind(n) {
    var all = Array.from(n.parentElement ? n.parentElement.children : []);
    var lifted = Number(getComputedStyle(n).zIndex) > 0;
    return all.filter(function (e) {
      return e !== n && (lifted || all.indexOf(e) < all.indexOf(n)) && testPage.shows(e) && covers(e, n);
    });
  }

  function paint(n, front) {
    var up = chain(n);
    return (function layer(i, back) {
      if (i === up.length) {
        return front ? over(front, back) : back;
      }
      var under = up[i] === n ? behind(n).reduce(function (color, e) { return fillOf(e, color); }, back) : back;
      return mix(layer(i + 1, fillOf(up[i], under)), under, Number(getComputedStyle(up[i]).opacity));
    }(0, [0, 0, 0]));
  }

  function edgeOf(n, style) {
    var shape = getComputedStyle(n, "::before");
    if (shape.content !== "none" && shape.borderImageSource !== "none") {
      return lastColor(shape.borderImageSource);
    }
    if (["Top", "Right", "Bottom", "Left"].every(function (at) { return parseFloat(style["border" + at + "Width"]) > 0 && style["border" + at + "Style"] !== "none"; })) {
      return style.borderTopColor;
    }
    return /inset/.test(style.boxShadow) ? (style.boxShadow.match(COLOR) || ["transparent"])[0] : "transparent";
  }

  function hasText(n) {
    return Array.from(n.childNodes).some(function (c) { return c.nodeType === 3 && c.data.trim() !== ""; }) || n.matches("select") || n.matches("input:not([type=range], [type=checkbox], [type=radio]), textarea") && n.value !== "";
  }

  function look(n, found) {
    var style = getComputedStyle(n);
    var inside = paint(n);
    function test(kind, color, back, least) {
      var front = solid(color);
      if (front[3] > 0) {
        found(kind, n, ratio(paint(n, front), back), least);
      }
    }
    if (hasText(n)) {
      test("text", style.color, inside, TEXT);
    }
    if (n.matches("svg")) {
      test("sign", style.stroke !== "none" ? style.stroke : style.fill === "none" ? style.color : style.fill, inside, SIGN);
      return;
    }
    var outside = n.parentElement ? paint(n.parentElement) : [0, 0, 0];
    if (style.maskImage !== "none" && style.maskImage !== "") {
      found("sign", n, ratio(inside, outside), SIGN);
    }
    if (n.matches(CONTROLS)) {
      var edge = solid(edgeOf(n, style));
      if (edge[3] > 0 && ratio(paint(n, edge), inside) > 1) {
        found("border", n, ratio(paint(n, edge), outside), SIGN);
      }
    }
  }

  function roots() {
    var dialogs = document.querySelectorAll("dialog[open]");
    var tips = Array.from(document.querySelectorAll(".btip"));
    return [dialogs.length ? dialogs[dialogs.length - 1] : document.getElementById("main")].concat(tips);
  }

  function contrast() {
    var out = { count: 0, lowest: 100, faults: [] };
    function found(kind, n, is, least) {
      out.count += 1;
      out.lowest = Math.min(out.lowest, is);
      if (is < least) {
        out.faults.push(kind + " of " + (n.dataset.key || n.id || String(n.className.baseVal === undefined ? n.className : n.className.baseVal) || n.localName) + " " + JSON.stringify(n.textContent.trim().slice(0, 30)) + ": " + is + ", want " + least);
      }
    }
    roots().forEach(function (root) {
      [root].concat(Array.from(root.querySelectorAll("*"))).forEach(function (n) {
        if (testPage.shows(n) && !n.matches(OFF) && !n.closest("svg *, option")) {
          look(n, found);
        }
      });
    });
    return out;
  }

  window.testLayout.contrast = contrast;
}());
