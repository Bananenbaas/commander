/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var P = window.CommanderButtonParts;
  var EDGE_LEAST = 3;
  var INK_TURNS = 0.18;
  var TILE = 0.09;
  var MOST = [360, 100, 100];

  function partsOf(color) {
    return /^#(..)(..)(..)/.exec(color).slice(1).map(function (two) {
      return parseInt(two, 16);
    });
  }

  function light(parts) {
    return parts.map(function (part) {
      var v = part / 255;
      return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
    }).reduce(function (sum, v, i) {
      return sum + v * [0.2126, 0.7152, 0.0722][i];
    }, 0);
  }

  function isColor(color) {
    return /^#[0-9A-F]{6}/i.test(color);
  }

  function isFaint(color, onTile) {
    var root = getComputedStyle(document.documentElement);
    var text = partsOf(root.getPropertyValue("--text").trim());
    var card = partsOf(root.getPropertyValue("--bg-raised").trim()).map(function (v, i) {
      return onTile ? v + (text[i] - v) * TILE : v;
    });
    var a = light(partsOf(color));
    var b = light(card);
    return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05) < EDGE_LEAST;
  }

  function paint(node, color, onTile) {
    if (isColor(color)) {
      node.style.setProperty("--paint", color);
      node.classList.toggle("faint", isFaint(color, onTile));
      node.classList.toggle("bright", light(partsOf(color)) > INK_TURNS);
    }
  }

  function toHsv(color) {
    var parts = partsOf(color).map(function (v) {
      return v / 255;
    });
    var r = parts[0];
    var g = parts[1];
    var b = parts[2];
    var most = Math.max(r, g, b);
    var span = most - Math.min(r, g, b);
    var turn = !span ? 0 : most === r ? (g - b) / span + 6 : most === g ? (b - r) / span + 2 : (r - g) / span + 4;
    return [60 * (turn % 6), most ? 100 * span / most : 0, 100 * most];
  }

  function toHex(hsv) {
    return "#" + [5, 3, 1].map(function (n) {
      var k = (n + hsv[0] / 60) % 6;
      var v = 255 * hsv[2] / 100 * (1 - hsv[1] / 100 * Math.max(0, Math.min(k, 4 - k, 1)));
      return ("0" + Math.round(v).toString(16)).slice(-2);
    }).join("").toUpperCase();
  }

  function tracks(hsv) {
    function band(colors) {
      return "linear-gradient(90deg, " + colors.map(toHex).join(", ") + ")";
    }
    return [
      band([0, 60, 120, 180, 240, 300, 360].map(function (h) {
        return [h, 100, 100];
      })),
      band([[hsv[0], 0, hsv[2]], [hsv[0], 100, hsv[2]]]),
      band([[hsv[0], hsv[1], 0], [hsv[0], hsv[1], 100]])
    ];
  }

  function create(ctx, field) {
    var F = ctx.fields;
    var words = ctx.words.looks;
    var node = ctx.api.el("div", "bstyle bcolor");
    var hsv = [0, 0, 0];
    var sliders = ["hue", "saturation", "brightness"].map(function (name, i) {
      var slider = F.slider({
        key: "pop:" + name, min: 0, max: MOST[i], step: 1,
        say: function (v) {
          return v + (i ? "%" : "\u00b0");
        },
        onInput: function (v) {
          hsv[i] = v;
          setColor(toHex(hsv));
        }
      });
      node.appendChild(F.row(words[name], slider.node).node);
      return slider;
    });
    var input = F.text({ key: "pop:code", onInput: function (text) {
      var code = /^#?([0-9a-f]{6})$/i.exec(text.trim());
      if (code) {
        setColor("#" + code[1].toUpperCase());
      }
    } });
    var chip = ctx.api.el("span", "bpaint");
    var box = ctx.api.el("div", "bcode");
    input.maxLength = 7;
    chip.setAttribute("aria-hidden", "true");
    box.appendChild(chip);
    box.appendChild(input);
    var code = F.row(words.code, box);
    node.appendChild(code.node);
    input.addEventListener("blur", writeCode);

    function now() {
      var color = ctx.read(field);
      return color === window.CommanderMixed.ID ? ctx.mixed(field)[0] : color;
    }

    function setColor(color) {
      ctx.edit(field, function (w) {
        w[field] = color;
      });
    }

    function writeCode() {
      F.setValue(input, now());
    }

    return {
      node: node,
      refresh: function () {
        var color = now();
        if (isColor(color) && color.slice(0, 7) !== toHex(hsv)) {
          hsv = toHsv(color);
        }
        var bands = tracks(hsv);
        sliders.forEach(function (slider, i) {
          slider.node.style.setProperty("--track", bands[i]);
          slider.set(Math.round(hsv[i]));
        });
        paint(chip, color);
        if (document.activeElement !== input) {
          writeCode();
        }
        code.say(ctx.errors(field));
      },
      focus: function () {
        input.focus();
        input.select();
      },
      end: function () {}
    };
  }

  window.CommanderColors = { paint: paint };
  P.color = { create: create };
})();
