/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var BATTERY_HEADING = "System tray";
  var BATTERY_LABEL = "Battery";
  var BATTERY_SHOW = "Show it as";
  var BATTERY_MAIN_NOTE = "Commander's icon turns into a battery. If something is wrong, Commander's helmet icon comes back with a warning. Point to the icon to see the exact level.";
  var BATTERY_OWN_NOTE = "Shows a battery icon next to Commander's icon. Windows hides new icons behind the arrow at first, so drag it onto the taskbar once. Point to it to see the exact level.";

  function create(api) {
    var el = api.el;
    var str = api.str;
    var requests = api.requests;
    var noteLine = requests.noteLine;
    var saveSetting = api.saveSetting;
    var toggle = api.toggle;
    var moduleOf = api.moduleOf;
    var deviceName = api.names.bare;

    function generalSection(s) {
      var general = el("section", "section half");
      general.appendChild(el("h2", "", "General"));
      var card = el("div", "card");
      card.appendChild(toggle("startWithWindows", "Start with Windows", !!s.startWithWindows, "startWithWindows"));
      card.appendChild(toggle("checkUpdates", "Check for updates automatically", !!s.checkUpdates, "checkUpdates"));
      card.appendChild(api.deviceUpdates.setting(s, toggle));
      card.appendChild(toggle("autoPlugins", "Update plugins automatically", !!s.autoPlugins, "autoPlugins",
        "Installs new versions of plugins on the Commander plugins page, but never while a game is running. You can always go back to the previous version."));
      general.appendChild(card);
      return general;
    }

    function themeSection(s) {
      var look = el("section", "section half");
      look.appendChild(el("h2", "", "Theme"));
      var lc = el("div", "card");
      var seg = el("div", "seg");
      seg.setAttribute("role", "group");
      seg.setAttribute("aria-label", "Theme");
      if (requests.isBusy("theme")) {
        seg.setAttribute("aria-busy", "true");
      }
      [["system", "Follow Windows"], ["light", "Light"], ["dark", "Dark"]].forEach(function (o) {
        var b = el("button", "", o[1]);
        b.type = "button";
        b.setAttribute("data-key", "theme:" + o[0]);
        b.setAttribute("aria-pressed", s.theme === o[0] ? "true" : "false");
        if (requests.isBusy("theme")) {
          b.setAttribute("aria-disabled", "true");
        }
        b.addEventListener("click", function () {
          if (!requests.isBusy("theme") && api.settings().theme !== o[0]) {
            saveSetting("theme", { theme: o[0] });
          }
        });
        seg.appendChild(b);
      });
      lc.appendChild(seg);
      lc.appendChild(noteLine("theme"));
      look.appendChild(lc);
      return look;
    }

    function batterySection(s) {
      var devices = (Array.isArray(s.batteryDevices) ? s.batteryDevices : []).filter(function (d) {
        return d && typeof d === "object" && str(d.id) && str(d.name);
      });
      var chosen = str(s.batteryTray);
      if (devices.length === 0 && !chosen) {
        return null;
      }
      var sec = el("section", "section half");
      sec.appendChild(el("h2", "", BATTERY_HEADING));
      var card = el("div", "card");
      card.appendChild(el("p", "label-caps", BATTERY_LABEL));
      var seg = el("div", "seg names");
      seg.setAttribute("role", "group");
      seg.setAttribute("aria-label", BATTERY_LABEL);
      seg.dataset.order = "devices";
      if (requests.isBusy("batteryTray")) {
        seg.setAttribute("aria-busy", "true");
      }
      var choices = [["", "Off"]].concat(devices.map(function (d) {
        return [d.id, moduleOf(d.id) ? deviceName(d.id) : d.name];
      }));
      choices.forEach(function (o) {
        var b = el("button", "", o[1]);
        if (o[0]) {
          b.title = o[1];
        }
        b.type = "button";
        b.setAttribute("data-key", "batteryTray:" + (o[0] || "off"));
        b.dataset.place = o[0];
        b.setAttribute("aria-pressed", chosen === o[0] ? "true" : "false");
        if (requests.isBusy("batteryTray")) {
          b.setAttribute("aria-disabled", "true");
        }
        b.addEventListener("click", function () {
          if (!requests.isBusy("batteryTray") && str(api.settings().batteryTray) !== o[0]) {
            saveSetting("batteryTray", { batteryTray: o[0] });
          }
        });
        seg.appendChild(b);
      });
      card.appendChild(seg);
      if (chosen) {
        var own = s.batteryOwnIcon === true;
        card.appendChild(el("p", "pline", BATTERY_SHOW));
        var how = el("div", "seg");
        how.setAttribute("role", "group");
        how.setAttribute("aria-label", BATTERY_SHOW);
        if (requests.isBusy("batteryTray")) {
          how.setAttribute("aria-busy", "true");
        }
        [[false, "Commander's icon"], [true, "Separate icon"]].forEach(function (o) {
          var b = el("button", "", o[1]);
          b.type = "button";
          b.setAttribute("data-key", "batteryOwnIcon:" + (o[0] ? "own" : "commander"));
          b.setAttribute("aria-pressed", own === o[0] ? "true" : "false");
          if (requests.isBusy("batteryTray")) {
            b.setAttribute("aria-disabled", "true");
          }
          b.addEventListener("click", function () {
            if (!requests.isBusy("batteryTray") && (api.settings().batteryOwnIcon === true) !== o[0]) {
              saveSetting("batteryTray", { batteryOwnIcon: o[0] });
            }
          });
          how.appendChild(b);
        });
        card.appendChild(how);
        card.appendChild(el("p", "note", own ? BATTERY_OWN_NOTE : BATTERY_MAIN_NOTE));
      }
      card.appendChild(noteLine("batteryTray"));
      sec.appendChild(card);
      return sec;
    }

    return { general: generalSection, theme: themeSection, battery: batterySection };
  }

  window.CommanderSettingsGeneral = { create: create };
})();
