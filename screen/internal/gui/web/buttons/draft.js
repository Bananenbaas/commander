/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var paints = null;

  function hasPlace(device, page, position) {
    return position >= 0 && position < device.columns * device.rows && device.pages.indexOf(page) >= 0 &&
      !device.missing.some(function (m) {
        return m.page === page && m.position === position;
      });
  }

  function find(list, page, position) {
    return list.filter(function (b) {
      return b.page === page && b.position === position;
    })[0] || null;
  }

  function allPaints() {
    if (!paints) {
      var root = getComputedStyle(document.documentElement);
      paints = Object.keys(W.looks.paints).map(function (id) {
        return { id: id, name: W.looks.paints[id], value: root.getPropertyValue("--paint-" + id).trim().toUpperCase() };
      });
    }
    return paints;
  }

  function newButton(device, page, position) {
    var at = device.newTitle;
    return {
      page: page, position: position, title: "",
      titleX: at ? at.x : null, titleY: at ? at.y : null, titleSize: "", font: "",
      label: "", color: allPaints()[0].value,
      symbol: "", picture: "", pictureZoom: null, pictureX: null, pictureY: null,
      steps: [], hold: false, confirmMs: 0, state: "",
      plugin: "", pluginValue: "", pluginText: ""
    };
  }

  function sorted(list) {
    return list.slice().sort(function (a, b) {
      return a.page - b.page || a.position - b.position;
    });
  }

  function canonical(v) {
    if (Array.isArray(v)) {
      return "[" + v.map(canonical).join(",") + "]";
    }
    if (v && typeof v === "object") {
      return "{" + Object.keys(v).sort().map(function (k) {
        return JSON.stringify(k) + ":" + canonical(v[k]);
      }).join(",") + "}";
    }
    return JSON.stringify(v === undefined ? null : v);
  }

  function same(a, b) {
    return canonical(sorted(a)) === canonical(sorted(b));
  }

  function look(button) {
    var out = {};
    ["title", "titleX", "titleY", "titleSize", "font", "label", "color", "symbol", "picture", "pictureZoom", "pictureX",
      "pictureY", "plugin", "pluginValue", "pluginText"].forEach(function (key) {
      out[key] = button[key];
    });
    return out;
  }

  function lookKey(button) {
    return canonical(look(button));
  }

  function stepKind(step) {
    if (Array.isArray(step.keys)) {
      return "keys";
    }
    if (step.waitMs !== undefined && step.waitMs !== null) {
      return "wait";
    }
    return ["run", "open", "plugin", "game"].filter(function (kind) {
      return typeof step[kind] === "string";
    })[0] || "";
  }

  function splitArgs(text) {
    var out = [];
    var word = "";
    var quoted = false;
    var has = false;
    text.split("").forEach(function (ch) {
      if (ch === "\"") {
        quoted = !quoted;
        has = true;
      } else if (quoted || !/\s/.test(ch)) {
        word += ch;
        has = true;
      } else if (has) {
        out.push(word);
        word = "";
        has = false;
      }
    });
    return has ? out.concat([word]) : out;
  }

  function joinArgs(args) {
    return (Array.isArray(args) ? args : []).map(function (a) {
      a = String(a);
      return a === "" || /[\s"]/.test(a) ? "\"" + a.replace(/"/g, "") + "\"" : a;
    }).join(" ");
  }

  window.CommanderButtonDraft = {
    hasPlace: hasPlace, find: find, newButton: newButton, sorted: sorted, same: same, look: look, lookKey: lookKey,
    stepKind: stepKind, splitArgs: splitArgs, joinArgs: joinArgs, paints: allPaints
  };
})();