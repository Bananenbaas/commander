/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var PULSE_MS = 3 * 1600;
  var PLUGIN_OFF = "plugin turned off";

  function create(o) {
    var since = Object.create(null);
    var told = Object.create(null);
    var seenHere = Object.create(null);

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

    function names(list) {
      return "Plugin" + (list.length > 1 ? "s" : "") + " turned off: " + list.map(function (p) { return p.name || p.id; }).join(", ");
    }

    // A plugin seen on the open tab keeps the dots until that tab is left, so
    // the tabs don't move under the pointer.
    function dotted() {
      return withDot().length > 0;
    }

    function withDot() {
      if (!o.atPlugins()) {
        seenHere = Object.create(null);
      }
      o.plugins().forEach(function (p) {
        if (!p.off || p.on) {
          delete seenHere[p.id];
        }
      });
      return o.plugins().filter(function (p) {
        return !!p.unseen || !!seenHere[p.id];
      });
    }

    function settingsRow(item) {
      if (!dotted()) {
        still("settings");
        still("tab");
        return item;
      }
      pluginOff(item, item.firstChild, item.firstChild.querySelector("svg"), dot(), "settings");
      return o.tell(item, [names(withDot())], true);
    }

    function pluginOff(control, slot, svg, mark, row) {
      mark.classList.add("sign");
      svg.appendChild(mark);
      pulse(slot, row, PLUGIN_OFF);
      control.appendChild(o.el("span", "sr-only", " " + PLUGIN_OFF));
    }

    function pluginsTab(tabs) {
      var tab = tabs.querySelector('[data-key="tab:Settings:plugins"]');
      if (!tab || !dotted()) {
        return;
      }
      var slot = o.el("span", "nav-mark tab-dot");
      var svg = o.svgEl("svg", { viewBox: "0 0 8 8", width: "8", height: "8", focusable: "false" });
      slot.setAttribute("aria-hidden", "true");
      slot.appendChild(svg);
      tab.insertBefore(slot, tab.firstChild.nextSibling);
      pluginOff(tab, slot, svg, o.svgEl("circle", { "class": "offer-dot", cx: "4", cy: "4", r: "3.6" }), "tab");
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
          seenHere[p.id] = true;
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
