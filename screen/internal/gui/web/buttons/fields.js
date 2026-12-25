/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function rove(row, choose) {
    function choices() {
      return Array.prototype.slice.call(row.querySelectorAll("button"));
    }

    row.addEventListener("keydown", function (e) {
      var by = { ArrowLeft: -1, ArrowUp: -1, ArrowRight: 1, ArrowDown: 1 }[e.key];
      var all = choices();
      var at = all.indexOf(document.activeElement);
      if (at < 0 || !by) {
        return;
      }
      e.preventDefault();
      var to = all[(at + by + all.length) % all.length];
      to.focus();
      choose(to);
    });

    return function () {
      choices().forEach(function (b) {
        b.tabIndex = b.getAttribute("aria-pressed") === "true" ? 0 : -1;
      });
    };
  }

  window.CommanderFields = { rove: rove };
  window.CommanderButtonParts = {};
})();