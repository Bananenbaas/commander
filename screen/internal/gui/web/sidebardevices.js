/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var KEY = "showDisconnected";
  var NAME = "Show devices that aren't connected";
  var ABOUT = "Turn this off to see only connected devices in the sidebar. A device comes back there as soon as you connect it.";

  function create(o) {
    var wasAway = {};

    function isAway(id) {
      var is = o.isAway(id);
      if (is !== null) {
        wasAway[id] = is;
      }
      return wasAway[id] !== false;
    }

    function isShown(id) {
      var settings = o.settings() || {};
      return !isAway(id) || settings[KEY] !== false || id === o.page();
    }

    function shown() {
      return o.devices().filter(isShown);
    }

    function beside(id) {
      var all = o.devices();
      var at = all.indexOf(id);
      if (at < 0) {
        return "";
      }
      return all.slice(at + 1).find(isShown) || all.slice(0, at).filter(isShown).pop() || "settings";
    }

    function section(el, toggle) {
      var settings = o.settings() || {};
      var out = el("section", "section cols");
      var card = el("div", "card");
      out.appendChild(el("h2", "", "Sidebar"));
      card.appendChild(toggle(KEY, NAME, settings[KEY] !== false, KEY, ABOUT));
      out.appendChild(card);
      return out;
    }

    return { shown: shown, beside: beside, section: section };
  }

  window.CommanderSidebarDevices = { create: create };
})();
