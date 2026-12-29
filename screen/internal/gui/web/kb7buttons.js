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

  function placesOf(state) {
    var kb7 = state.kb7 || {};
    var made = (Array.isArray(state.profiles) ? state.profiles : []).map(function (p) { return p.number; });
    var all = [{ id: "desktop", name: state.desktop && state.desktop.name || "Desktop", kb7: (state.desktop || {}).kb7 }].concat(Array.isArray(state.games) ? state.games : []);
    return {
      isKnown: !state.loadError && kb7.places > 0, max: typeof kb7.places === "number" ? kb7.places : 0, version: kb7.placesVersion || "", names: (state.keyboard || {}).names || [],
      all: all.filter(function (g) { return typeof g.kb7 === "number"; }).map(function (g) {
        return { id: g.id, name: g.name || g.program || "Game profile", place: g.kb7, isMade: made.indexOf(g.kb7) >= 0 };
      })
    };
  }

  function placesMoved(state, changes, version) {
    var to = {};
    changes.forEach(function (c) {
      var g = c.id === "desktop" ? state.desktop : (state.games || []).find(function (one) { return one.id === c.id; });
      if (g) {
        to[g.kb7] = c.place;
        g.kb7 = c.place;
      }
    });
    (state.profiles || []).forEach(function (p) {
      p.number = to[p.number] === undefined ? p.number : to[p.number];
    });
    if (state.keyboard && to[state.keyboard.profile] !== undefined) {
      state.keyboard.profile = to[state.keyboard.profile];
    }
    state.kb7.placesVersion = version;
  }

  function places(call) {
    return {
      id: DEVICE, read: placesOf, moved: placesMoved,
      putOn: function (id, place) {
        return call("gameProfile", { id: id }).then(function (g) {
          return call("saveGameProfile", { id: g.id, version: g.version, name: g.name, shortName: g.shortName, program: g.program, kb7: place });
        });
      }
    };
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
  window.CommanderKB7Buttons = { create: create, sayCounts: sayCounts, places: places };
})();