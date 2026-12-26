/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var PULSE_MS = 3 * 1600;
  var PLUGIN_OFF = "plugin turned off";

  function create(o) {
    var since = {};
    var told = {};

    function dot() {
      return o.svgEl("circle", { "class": "offer-dot", cx: "13.4", cy: "2.9", r: "2.9" });
    }

    function still(row) {
      delete since[row];
    }

    function pulse(slot, row, label) {
      var from = since[row];
      if (!from || from.label !== label) {
        from = since[row] = { label: label, at: Date.now() };
      }
      var gone = Date.now() - from.at;
      if (gone < PULSE_MS) {
        slot.classList.add("pulse");
        slot.style.setProperty("--pulse-at", "-" + gone + "ms");
      }
    }

    function unseen() {
      return o.plugins().filter(function (p) {
        return !!p.unseen;
      });
    }

    function settingsRow(item) {
      if (!unseen().length) {
        still("settings");
        return item;
      }
      var mark = dot();
      mark.classList.add("sign");
      item.firstChild.querySelector("svg").appendChild(mark);
      pulse(item.firstChild, "settings", PLUGIN_OFF);
      item.appendChild(o.el("span", "sr-only", " " + PLUGIN_OFF));
      return item;
    }

    function isInView(note) {
      var r = note.getBoundingClientRect();
      var room = o.main.getBoundingClientRect();
      return document.visibilityState === "visible" && r.height > 0 && r.top >= room.top && r.bottom <= room.bottom;
    }

    function look() {
      unseen().forEach(function (p) {
        var note = o.main.querySelector('.plugin:has([data-key="plugin:' + p.id + '"]) .note');
        if (!note) {
          delete told[p.id];
        } else if (told[p.id] !== p.unseen && isInView(note)) {
          told[p.id] = p.unseen;
          o.call("pluginSeen", { id: p.id, files: p.unseen }).catch(function () {});
        }
      });
    }

    o.main.addEventListener("scroll", look);
    window.addEventListener("resize", look);
    document.addEventListener("visibilitychange", look);

    return { dot: dot, pulse: pulse, still: still, settingsRow: settingsRow, look: look };
  }

  window.CommanderAttention = { create: create };
})();
