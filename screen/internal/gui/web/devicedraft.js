/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var CONTROLLER = "lighting_controller";
  var FIRST = window.CommanderMousePic.CYCLE[3].toUpperCase();
  var FIELDS = ["effect", "color", "brightness"];

  function at(map, key) {
    return map && Object.prototype.hasOwnProperty.call(map, key) ? map[key] : null;
  }

  function canSet(zone) {
    return !zone.empty && !zone.untried;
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
      var look = lookOf(z);
      out[z.id] = { effect: look.effect, colors: look.color ? [look.color] : [], brightness: look.brightness };
    });
    return out;
  }

  function of(kind) {
    var leavesUnset = kind === CONTROLLER;

    function lookIn(lighting, zone) {
      var look = at(lighting, zone);
      return look ? { effect: look.effect, color: look.colors[0] || "", brightness: look.brightness } : { effect: leavesUnset ? "" : "off", color: "", brightness: 75 };
    }

    function changed(zone, now, was) {
      return FIELDS.filter(function (field) {
        return lookIn(now, zone.id)[field] !== lookIn(was, zone.id)[field];
      });
    }

    function isSame(zones, a, b) {
      return a && b ? zones.every(function (z) { return !changed(z, a, b).length; }) : a === b;
    }

    function own(zones, draft, stored, fallback) {
      var before = draft && draft.isRemoved ? null : stored;
      var base = before || fallback;
      function changeOf(z) {
        return draft && canSet(z) ? at(draft.zones, z.id) : null;
      }
      if (!zones.some(changeOf)) {
        return before;
      }
      return lightingOf(zones.filter(function (z) {
        return !z.untried && (!leavesUnset || changeOf(z) || at(base, z.id));
      }), function (z) {
        return changedLook(lookIn(base, z.id), changeOf(z));
      });
    }

    function left(zones, draft, now, sent) {
      var open = zones.filter(canSet);
      var wasSent = open.some(function (z) { return at(sent, z.id); });
      var isAskedFor = !!draft && draft.isRemoved || wasSent;
      if (isSame(open, now, sent) || !now && !isAskedFor) {
        return null;
      }
      var isRemoved = !now || open.some(function (z) {
        return !lookIn(now, z.id).effect && !!at(sent, z.id);
      });
      var out = Object.create(null);
      open.forEach(function (z) {
        var look = lookIn(now, z.id);
        if (!now || !look.effect) {
          return;
        }
        (isRemoved || !sent ? FIELDS : changed(z, now, sent)).forEach(function (field) {
          out[z.id] = out[z.id] || {};
          out[z.id][field] = look[field];
        });
      });
      return { isRemoved: isRemoved, zones: out };
    }

    return { lookIn: lookIn, isSame: isSame, own: own, left: left };
  }

  window.CommanderDeviceDraft = { CONTROLLER: CONTROLLER, FIRST: FIRST, at: at, canSet: canSet, of: of };
})();
