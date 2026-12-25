/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var DEVICE = "kb7";

  function describe() {
    return {
      id: DEVICE, columns: 3, rows: 4, ratio: 1.042, pages: [1, 2, 3], missing: [{ page: 3, position: 11 }],
      frame: null, newTitle: null, can: { value: false },
      count: function (res) {
        return window.CommanderButtonWords.page.picturesInUse(res.picturesUsed, res.pictureSlots);
      }
    };
  }

  function create(api) {
    return window.CommanderButtonPage.create(Object.assign({}, api, { device: describe() }));
  }

  function sayCounts(lead, profiles, editor, el) {
    var about = el("span", "blead-text", lead.textContent);
    var counts = el("span", "blead-counts", " \u00b7 " + profiles);
    about.title = lead.textContent;
    counts.appendChild(editor.count);
    lead.classList.add("blead");
    lead.replaceChildren(about, counts);
  }

  window.CommanderKB7Buttons = { create: create, sayCounts: sayCounts };
})();