/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var DEVICE = "motherboard";
  var TABS = [{ id: "lighting", label: "Lighting" }];
  var EFFECTS = [
    { effect: "color", label: "One color" },
    { effect: "cycle", label: "Color cycle" },
    { effect: "breathing", label: "Breathing" },
    { effect: "off", label: "Off" }
  ];
  var NOT_SET = "Not set by Commander";
  var FIELDS = ["effect", "color", "brightness", "speed"];
  var SPEEDS = 5;

  function fusionLines(n) {
    return ["RGB Fusion is running and controls " + n.inSentence(DEVICE) + ".", "Close RGB Fusion to use " + n.inSentence(DEVICE) + " here."];
  }
  window.CommanderHeld = window.CommanderHeld || {};
  window.CommanderHeld[DEVICE] = fusionLines;

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  function effectName(effect) {
    var found = EFFECTS.filter(function (e) {
      return e.effect === effect;
    })[0];
    return found ? found.label : NOT_SET;
  }

  function same(a, b) {
    return FIELDS.every(function (f) {
      return a[f] === b[f];
    });
  }

  function look(zone) {
    var out = { id: zone.id, label: zone.label };
    FIELDS.forEach(function (f) {
      out[f] = zone[f];
    });
    return out;
  }

  function create(api) {
    var el = api.el;
    var names = api.names;
    var kit = window.CommanderLightParts.create(el);
    var pg = { zone: "", drafts: {}, saving: null, heldBy: null, note: "", waits: false, connected: false, error: "", dirty: false, drawn: "", wasHeld: false };

    var node = el("div", "dpage");
    var status = el("p", "note");
    status.setAttribute("aria-live", "polite");

    var notice = window.CommanderService.create(api, {
      device: DEVICE,
      redraw: function () {
        pg.drawn = "";
        draw();
      },
      shown: function () {
        return !held();
      }
    });

    function state() {
      return api.state() || {};
    }

    function board() {
      return state().motherboard || {};
    }

    function saved() {
      return Array.isArray(board().zones) ? board().zones : [];
    }

    function zones() {
      return saved().map(function (z) {
        return pg.drafts[z.id] || z;
      });
    }

    function selected() {
      var list = zones();
      return list.filter(function (z) {
        return z.id === pg.zone;
      })[0] || list[0];
    }

    function changed() {
      return saved().filter(function (z) {
        return pg.drafts[z.id] && !same(pg.drafts[z.id], z);
      }).map(function (z) {
        return pg.drafts[z.id];
      });
    }

    function isDirty() {
      return changed().length > 0;
    }

    function held() {
      return !!board().held || (!!pg.heldBy && pg.heldBy === state().motherboard);
    }

    function locked() {
      return held() || !!pg.saving;
    }

    function adjusts(effect) {
      var all = board().adjusts || {};
      return all[effect] || {};
    }

    function put(field, value) {
      var zone = selected();
      if (locked() || !zone) {
        return;
      }
      var next = look(zone);
      next[field] = value;
      var was = saved().filter(function (z) {
        return z.id === zone.id;
      })[0];
      if (same(next, was)) {
        delete pg.drafts[zone.id];
      } else {
        pg.drafts[zone.id] = next;
      }
      pg.note = "";
      pg.error = "";
    }

    function edit(field, value) {
      put(field, value);
      draw();
    }

    function zoneCard(zone) {
      var box = kit.card("lparts", "Lighting");
      var list = el("div", "lpartlist");
      zones().forEach(function (z) {
        var sum = [el("span", "lpart-text", effectName(z.effect))];
        if (z.effect && z.effect !== "off") {
          sum.unshift(kit.dot(z.color, z.effect === "cycle"));
        }
        list.appendChild(kit.part({
          key: DEVICE + ":zone:" + z.id,
          id: DEVICE + "-zone-" + z.id,
          title: z.label,
          sum: sum,
          on: z.id === zone.id,
          onPick: function () {
            pg.zone = z.id;
            draw();
          }
        }));
      });
      box.appendChild(list);
      return box;
    }

    function effectCard(zone) {
      var box = kit.card("", "Effect");
      box.firstChild.id = DEVICE + "-effect";
      var tiles = el("div", "ltiles");
      tiles.setAttribute("role", "group");
      tiles.setAttribute("aria-labelledby", DEVICE + "-zone-" + zone.id + " " + box.firstChild.id);
      EFFECTS.forEach(function (e) {
        tiles.appendChild(kit.tile({
          key: DEVICE + ":effect:" + e.effect,
          name: e.label,
          effect: e.effect,
          color: zone.color,
          on: zone.effect === e.effect,
          off: locked(),
          onPick: function () {
            edit("effect", e.effect);
          }
        }));
      });
      box.appendChild(tiles);
      return box;
    }

    function labelFor(id, text) {
      var lab = el("label", "label-caps", text);
      lab.id = id + "-label";
      lab.htmlFor = id;
      return lab;
    }

    function colorField(zone) {
      var id = DEVICE + "-color";
      var input = el("input", "lcolor");
      input.type = "color";
      input.id = id;
      input.value = str(zone.color).toLowerCase();
      input.disabled = locked();
      input.setAttribute("data-key", DEVICE + ":color");
      input.addEventListener("change", function () {
        edit("color", input.value.toUpperCase());
      });
      return kit.field(labelFor(id, "Color"), input);
    }

    function range(field, min, max, zone, say) {
      var key = DEVICE + ":" + field;
      var made = kit.slider(key, DEVICE + "-" + field + "-label", min, max, zone[field], function (v) {
        return say(v === null ? zone[field] : v);
      }, locked(), function (v) {
        edit(field, v);
      });
      made.input.addEventListener("input", function () {
        put(field, Number(made.input.value));
      });
      if (api.buttons) {
        api.buttons.logic.holdRedraws(made.input);
      }
      return made;
    }

    function speedField(zone) {
      var made = range("speed", 1, SPEEDS, zone, String);
      var row = el("div", "row lrange-row");
      row.appendChild(el("span", "muted", "Slow"));
      row.appendChild(made.input);
      row.appendChild(el("span", "muted", "Fast"));
      return kit.field(labelFor(made.input.id, "Speed"), row);
    }

    function brightnessField(zone) {
      var made = range("brightness", 1, 100, zone, function (v) {
        return v + " %";
      });
      var row = el("div", "row lrange-row");
      row.appendChild(made.input);
      row.appendChild(made.value);
      return kit.field(labelFor(made.input.id, "Brightness"), row);
    }

    function ownCard(zone) {
      var can = adjusts(zone.effect);
      var fields = [];
      if (zone.effect === "color" || zone.effect === "breathing") {
        fields.push(colorField(zone));
      }
      if (can.speed) {
        fields.push(speedField(zone));
      }
      if (can.brightness) {
        fields.push(brightnessField(zone));
      }
      if (!fields.length) {
        return null;
      }
      var box = kit.card("", effectName(zone.effect));
      var ctl = el("div", "lctl");
      fields.forEach(function (f) {
        ctl.appendChild(f);
      });
      box.appendChild(ctl);
      return box;
    }

    function dock(zone) {
      var box = el("div", "ldock leven");
      var effect = effectCard(zone);
      var own = ownCard(zone);
      box.appendChild(zoneCard(zone));
      box.appendChild(effect);
      if (own) {
        box.appendChild(own);
      } else {
        effect.classList.add("lwide");
      }
      return box;
    }

    function parts() {
      var kids = [];
      var refusal = held() ? null : api.refusedNotice(DEVICE);
      if (!board().connected && !held() && !refusal) {
        var banner = el("div", "banner");
        banner.appendChild(el("span", "", api.notConnected(DEVICE)));
        kids.push(banner);
      }
      if (str(board().loadError)) {
        kids.push(api.folderBanner(board().loadError));
      }
      kids.push(api.tabBar(DEVICE, TABS, TABS[0].id, function () {}));
      var panel = el("div", "tabpanel mppanel");
      panel.id = "tabpanel-" + DEVICE;
      panel.setAttribute("role", "tabpanel");
      panel.setAttribute("aria-labelledby", "tab-" + DEVICE + "-" + TABS[0].id);
      if (held()) {
        panel.appendChild(api.problemNotice(DEVICE, fusionLines(names)));
      }
      var box = notice.node();
      if (box) {
        panel.appendChild(box);
      }
      if (refusal) {
        panel.appendChild(refusal);
      }
      var zone = selected();
      if (zone) {
        panel.appendChild(dock(zone));
      }
      panel.appendChild(status);
      kids.push(panel);
      return kids;
    }

    function refusalText() {
      var refusal = api.refusedNotice(DEVICE);
      return refusal ? refusal.textContent : "";
    }

    function redraw() {
      var focused = document.activeElement;
      var key = focused && node.contains(focused) ? focused.getAttribute("data-key") : null;
      node.replaceChildren.apply(node, parts());
      var line = pg.error || pg.note;
      if (status.textContent !== line) {
        status.textContent = line;
      }
      status.classList.toggle("error", !!pg.error);
      status.hidden = !line;
      var again = key ? node.querySelector('[data-key="' + key + '"]') : null;
      if (!again && key && key.indexOf(DEVICE + ":service:") === 0) {
        again = node.querySelector('[role="tab"][aria-selected="true"]');
      }
      if (again && again.disabled) {
        again = node.querySelector('[data-key="' + DEVICE + ":zone:" + selected().id + '"]');
      }
      if (again) {
        again.focus({ preventScroll: true });
      }
    }

    function renewNote() {
      var connected = !!board().connected;
      if (held() || (pg.waits && connected && !pg.connected)) {
        pg.note = "";
      } else if (pg.waits && pg.note) {
        pg.note = api.savedLater(DEVICE);
      }
      pg.connected = connected;
    }

    function draw() {
      renewNote();
      var now = JSON.stringify([
        zones(), pg.zone, held(), locked(), !!board().connected, str(board().loadError), board().adjusts,
        names.bare(DEVICE), names.inSentence(DEVICE), pg.note, pg.error, refusalText()
      ]);
      if (now !== pg.drawn) {
        pg.drawn = now;
        redraw();
      }
      var dirty = isDirty();
      if (dirty !== pg.dirty) {
        pg.dirty = dirty;
        api.onDirtyChange(dirty);
      }
    }

    function readNotice() {
      var now = held();
      if (!now && pg.wasHeld) {
        notice.forget();
      }
      if (!now && (pg.wasHeld || !node.isConnected)) {
        notice.load();
      }
      pg.wasHeld = now;
    }

    function saveEnded(res) {
      pg.saving = null;
      var ok = res.ok === true;
      if (ok) {
        board().zones = zones();
        pg.drafts = {};
      }
      if (res.held || res.refused === "held") {
        pg.heldBy = state().motherboard;
      } else if (ok) {
        pg.waits = !res.sent;
        pg.note = res.sent ? "Saved to " + names.inSentence(DEVICE) + "." : api.savedLater(DEVICE);
      } else {
        pg.error = api.plainError("Could not save", str(res.error) || "Commander did not say why");
      }
      draw();
      return ok;
    }

    function save() {
      if (pg.saving) {
        return pg.saving;
      }
      var list = changed();
      if (!list.length) {
        return Promise.resolve(true);
      }
      if (held()) {
        return Promise.resolve(false);
      }
      pg.note = "";
      pg.error = "";
      pg.saving = api.call("saveMotherboard", { zones: list }).then(function (res) {
        return saveEnded(res || {});
      }, function (err) {
        return saveEnded({ ok: false, error: err });
      });
      draw();
      return pg.saving;
    }

    function discard() {
      pg.drafts = {};
      pg.note = "";
      pg.error = "";
      draw();
    }

    draw();

    return {
      node: node,
      lead: function () {
        var own = (state().modules || []).filter(function (m) {
          return m.id === DEVICE;
        })[0];
        return own ? str(own.lead) : "";
      },
      draw: function () {
        readNotice();
        draw();
      },
      refresh: function () {
        if (!held()) {
          notice.load();
        }
      },
      dirty: isDirty,
      save: save,
      discard: discard,
      stopRecording: function () {}
    };
  }

  window.CommanderPages = window.CommanderPages || {};
  window.CommanderPages[DEVICE] = { create: create };
})();
