/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var FIRST = window.CommanderMousePic.CYCLE[3].toUpperCase();
  var FIELDS = ["effect", "color", "brightness"];

  function at(map, key) {
    return map && Object.prototype.hasOwnProperty.call(map, key) ? map[key] : null;
  }

  function lookIn(lighting, zone) {
    var look = at(lighting, zone);
    return look ? { effect: look.effect, color: look.colors[0] || "", brightness: look.brightness } : { effect: "off", color: "", brightness: 75 };
  }

  function changedLook(look, change) {
    var out = Object.assign({}, look, change);
    if (out.effect === "color" && !out.color) {
      out.color = FIRST;
    }
    return out;
  }

  function lightingOf(zones, lookOf) {
    var out = Object.create(null);
    zones.forEach(function (z) {
      var look = lookOf(z.id);
      out[z.id] = { effect: look.effect, colors: look.color ? [look.color] : [], brightness: look.brightness };
    });
    return out;
  }

  function differences(zones, lighting, from) {
    var out = Object.create(null);
    zones.forEach(function (z) {
      var now = lookIn(lighting, z.id);
      var was = lookIn(from, z.id);
      FIELDS.forEach(function (field) {
        if (!from || now[field] !== was[field]) {
          out[z.id] = out[z.id] || {};
          out[z.id][field] = now[field];
        }
      });
    });
    return out;
  }

  function isSame(zones, a, b) {
    return a && b ? !Object.keys(differences(zones, a, b)).length : a === b;
  }

  function own(zones, draft, stored, fallback) {
    var before = draft && draft.isRemoved ? null : stored;
    if (!draft || !zones.some(function (z) { return at(draft.zones, z.id); })) {
      return before;
    }
    return lightingOf(zones, function (zone) {
      return changedLook(lookIn(before || fallback, zone), at(draft.zones, zone));
    });
  }

  function left(zones, now, sent) {
    var changes = now && differences(zones, now, sent);
    if (now ? Object.keys(changes).length : sent) {
      return { isRemoved: !now, zones: changes || Object.create(null) };
    }
    return null;
  }

  window.CommanderDeviceDraft = { FIRST: FIRST, at: at, lookIn: lookIn, isSame: isSame, own: own, left: left };
})();
