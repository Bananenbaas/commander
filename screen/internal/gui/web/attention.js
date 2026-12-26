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
        still("tab");
        return item;
      }
      pluginOff(item, item.firstChild, item.firstChild.querySelector("svg"), "settings");
      return item;
    }

    function pluginOff(control, slot, svg, row) {
      var mark = dot();
      mark.classList.add("sign");
      svg.appendChild(mark);
      pulse(slot, row, PLUGIN_OFF);
      control.appendChild(o.el("span", "sr-only", " " + PLUGIN_OFF));
    }

    function pluginsTab(tabs) {
      var tab = tabs.querySelector('[data-key="tab:Settings:plugins"]');
      if (!tab || !unseen().length) {
        return;
      }
      var slot = o.el("span", "nav-mark tab-dot");
      var svg = o.svgEl("svg", { viewBox: "10.4 -0.1 6 6", width: "6", height: "6", focusable: "false" });
      slot.setAttribute("aria-hidden", "true");
      slot.appendChild(svg);
      tab.insertBefore(slot, tab.firstChild.nextSibling);
      pluginOff(tab, slot, svg, "tab");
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

    return { dot: dot, pulse: pulse, still: still, settingsRow: settingsRow, pluginsTab: pluginsTab, look: look };
  }

  window.CommanderAttention = { create: create };
})();
