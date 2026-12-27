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
  var NOT_SET_HELP = "This part can go dark when another part has a moving effect, such as Breathing or Color cycle. Give it an effect of its own to light it.";
  var FIELDS = ["effect", "color", "brightness", "speed"];
  var SPEEDS = 5;

  function fusionLines(n) {
    return ["RGB Fusion is controlling " + n.inSentence(DEVICE) + ".", "Close RGB Fusion to use " + n.inSentence(DEVICE) + " in Commander."];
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

  function saysOf(z, kit) {
    var name = effectName(z.effect);
    var sum = [kit.words(name)];
    if (z.effect && z.effect !== "off") {
      sum.unshift(kit.dot(z.color, z.effect === "cycle"));
    }
    return {
      sum: sum,
      help: name === NOT_SET ? window.CommanderTips.help({ key: DEVICE + ":about:" + z.id, name: "About " + z.label, text: NOT_SET_HELP }).node : null
    };
  }

  function create(api) {
    var el = api.el;
    var names = api.names;
    var kit = window.CommanderLightParts.create(el);
    var pg = { zone: "", drafts: {}, saving: null, heldBy: null, note: "", waits: false, connected: false, error: "", dirty: false, drawn: "", wasHeld: false };

    var saves = window.CommanderPageSave.create(api, DEVICE, {
      dirty: isDirty, save: save,
      ended: function () { pg.saving = null; },
      say: function (text) { pg.error = text; },
      draw: draw
    });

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
        return Object.assign({}, z, pg.drafts[z.id]);
      });
    }

    function selected() {
      var list = zones();
      return list.filter(function (z) {
        return z.id === pg.zone;
      })[0] || list[0];
    }

    function changed() {
      return saved().map(function (z) {
        var draft = pg.drafts[z.id] || {};
        var out = { id: z.id };
        FIELDS.forEach(function (f) {
          if (f in draft && draft[f] !== z[f]) {
            out[f] = draft[f];
          }
        });
        return out;
      }).filter(function (c) {
        return Object.keys(c).length > 1;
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
      var draft = pg.drafts[zone.id] = pg.drafts[zone.id] || {};
      var was = saved().filter(function (z) {
        return z.id === zone.id;
      })[0];
      if (value === was[field]) {
        delete draft[field];
      } else {
        draft[field] = value;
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
        list.appendChild(kit.part(Object.assign(saysOf(z, kit), {
          key: DEVICE + ":zone:" + z.id,
          id: DEVICE + "-zone-" + z.id,
          title: z.label,
          on: z.id === zone.id,
          onPick: function () {
            pg.zone = z.id;
            draw();
          }
        })));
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
      window.CommanderCrop.holdRedraws(made.input);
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
        return v + "%";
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
      if (refusal || !board().connected && !held()) {
        panel.appendChild(refusal || api.awayNotice(DEVICE));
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

    function keepSaved(list) {
      board().zones = saved().map(function (z) {
        var draft = pg.drafts[z.id] || {};
        var sent = list.filter(function (s) {
          return s.id === z.id;
        })[0] || {};
        FIELDS.forEach(function (f) {
          if (f in sent && draft[f] === sent[f]) {
            delete draft[f];
          }
        });
        return Object.assign({}, z, sent);
      });
    }

    function saveEnded(res, list) {
      var ok = res.ok === true;
      pg.error = "";
      if (ok) {
        keepSaved(list);
      }
      if (res.held || res.refused === "held") {
        pg.heldBy = state().motherboard;
        api.readState();
      } else if (ok) {
        pg.waits = !res.sent;
        pg.note = isDirty() ? "" : res.sent ? "Saved to " + names.inSentence(DEVICE) + "." : api.savedLater(DEVICE);
      } else {
        return saves.refused(res);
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
      pg.saving = saves.send("saveMotherboard", { zones: list }, function (res) {
        return saveEnded(res, list);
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
      changedTabs: function () {
        return [TABS[0].label];
      },
      save: save,
      discard: discard,
      stopRecording: function () {}
    };
  }

  window.CommanderPages = window.CommanderPages || {};
  window.CommanderPages[DEVICE] = { create: create };
})();
