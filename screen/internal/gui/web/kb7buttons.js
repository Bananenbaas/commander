/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var DEVICE = "kb7";
  var SHAPE = { id: DEVICE, columns: 3, rows: 4, ratio: 1.042, pages: [1, 2, 3], missing: [{ page: 3, position: 11 }], can: { value: false } };

  function describe(api) {
    function resting() {
      return typeof api.atRest === "function" && !!api.atRest();
    }

    return Object.assign({
      frame: null, newTitle: null,
      count: function (res) {
        return window.CommanderButtonWords.page.picturesInUse(res.picturesUsed, res.pictureSlots);
      },
      notes: function (res) {
        var words = window.CommanderButtonWords.page;
        res.rest = res.rest === undefined ? resting() : res.rest;
        return [
          words.saved,
          res.change === "apply" && !res.rest ? words.savingTo(api.names.inSentence(DEVICE)) : "",
          res.change === "reload" ? words.newSteps : "",
          res.backups && res.backups.length ? words.filesKept(res.backups) : "",
          res.migrated ? words.programsMoved : ""
        ].filter(Boolean);
      }
    }, SHAPE);
  }

  function create(api) {
    return window.CommanderButtonPage.create(Object.assign({}, api, { device: describe(api) }));
  }

  function sayCounts(lead, profiles, editor, el) {
    var about = el("span", "blead-text", lead.textContent);
    var counts = el("span", "blead-counts", " \u00b7 " + profiles);
    window.CommanderTips.whole(about, "head:lead");
    counts.appendChild(editor.count);
    lead.classList.add("blead");
    lead.replaceChildren(about, counts);
  }

  window.CommanderButtonPlace.shapes[DEVICE] = SHAPE;
  window.CommanderKB7Buttons = { create: create, sayCounts: sayCounts };
})();