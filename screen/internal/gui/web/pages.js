/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var main = o.main;
    var shown = {
      page: "kb7" // "kb7", a device module's id, "desktop", "game:<id>", "new", "settings", "updates"; homePage() while it cannot show
    };

    // homePage is the page the window opens on, and falls back to when the
    // page it was on cannot show: the KB7's while the sidebar shows its row, else
    // that of the first row there, else Settings, where the devices are
    // switched on.
    function homePage() {
      var rows = o.rows();
      return rows.indexOf("kb7") >= 0 ? "kb7" : rows[0] || "settings";
    }

    var visit = 0;

    // goHome opens that page. Settings is it while no device shows: it opens on
    // the tab where the devices are switched on.
    function goHome() {
      visit += 1;
      shown.page = "";
      shown.page = homePage();
      if (shown.page === "settings") {
        o.openSettings("devices");
      }
    }

    function openPage(page) {
      if (shown.page === page) {
        return;
      }
      var go = function () {
        visit += 1;
        shown.page = page;
        main.scrollTop = 0;
        o.ask("opening", page);
        o.setAtRest(false);
        o.putSavedAway();
        o.render();
        o.ask("visited", page);
      };
      o.whenSaved(go);
    }

    function shows(page) {
      var started = visit;
      return function () {
        return shown.page === page && visit === started;
      };
    }

    return {
      page: function () { return shown.page; },
      setPage: function (page) { shown.page = page; },
      goHome: goHome, open: openPage, shows: shows
    };
  }

  window.CommanderShownPage = { create: create };
})();
