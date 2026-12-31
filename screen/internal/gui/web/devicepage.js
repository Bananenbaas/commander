/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var TABS = [{ id: "lighting", label: "Lighting" }];
  var EFFECTS = { color: "One color", off: "Off" };
  var NOT_SET = "Not set by Commander";
  var ALL_PARTS = "All parts";
  var ABOUT = { mouse: "About this mouse", keyboard: "About this keyboard" };
  var READ_HELP = { name: "About changing settings", text: "Commander only changes settings on a model after someone has tested that model." };
  var SAYS = window.CommanderLightPage.SAYS;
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

  function focusOn(node, key, removeKey) {
    var next = Array.from(node.querySelectorAll("[data-key]")).find(function (n) {
      return n.getAttribute("data-key") === key && !n.disabled;
    });
    if (!next && key === removeKey) {
      next = node.querySelector(".ltile:not(:disabled)");
    }
    (next || node.querySelector('[role="tab"][aria-selected="true"]')).focus({ preventScroll: true });
  }

  function replaceOnHelp(node, nodes, focus, key, start) {
    window.CommanderCommon.replaceKeeping(node, nodes);
    var help = node.querySelector(".bhelp > button");
    if (help && key && key.startsWith(start) && focus !== document.activeElement) {
      help.focus({ preventScroll: true });
    }
  }

  function strip(el, name, control) {
    var out = el("div", "lstrip");
    out.append(name, control);
    return out;
  }

  function allParts(el, id, remove) {
    var all = el("span", "label-caps", ALL_PARTS);
    all.id = id + "-all-parts";
    remove.setAttribute("aria-describedby", all.id);
    return strip(el, all, remove);
  }

  function keyboardStage(el, controls, name, look, light) {
    var box = el("div", "lstage");
    var board = el("div", "lboard evboard dvboard");
    board.appendChild(window.CommanderDevicePic.keyboard(look, name));
    box.appendChild(board);
    if (light && light.effect === "color") {
      var bright = el("div", "lbright");
      var slider = controls.range(light, "brightness", 1, 100, "%");
      bright.append(slider.input, slider.value);
      box.appendChild(strip(el, controls.label("brightness", "Brightness"), bright));
    }
    return box;
  }

  function mouseStage(el, kit, page) {
    var box = el("div", "mpstagecard mbstage dvstage");
    var list = el("div", "lpartlist");
    var lit = {};
    var items = page.zones.map(function (z, i) {
      var look = page.lighting && lookIn(page.lighting, z.id);
      var card = kit.part({
        key: page.id + ":zone:" + z.id, id: page.id + "-zone-" + z.id, title: z.label,
        on: i === page.selected, clip: true, off: page.locked,
        sum: !look ? [kit.words(NOT_SET)] : look.effect === "color" ? kit.lamp(look, EFFECTS.color, "", look.brightness + "%") : [kit.words(EFFECTS.off)],
        onPick: function () { page.onPick(z.id); }
      });
      list.appendChild(card);
      if (look && look.effect === "color") {
        lit["l" + i] = { color: look.color, level: look.brightness };
      }
      return { key: "l" + i, node: card };
    });
    box.appendChild(list);
    var model = window.CommanderDevicePic.mouse(page.zones);
    return {
      node: box,
      drawing: model && window.CommanderBoardPic.observe(box, model, {
        wide: page.wide, items: items, lit: lit, selected: "l" + page.selected, label: 200,
        pickable: page.locked ? [] : items.map(function (item) { return item.key; }),
        onPick: function (key) { page.onPick(page.zones[Number(key.slice(1))].id); },
        stage: window.CommanderMousePic.stage
      })
    };
  }

  function readings(el, kit, unit) {
    var lines = [["Firmware", unit.firmware], ["Report rate", unit.reportRate && unit.reportRate + " Hz"]].filter(function (line) { return line[1]; });
    if (!lines.length) {
      return [];
    }
    var card = kit.card("", ABOUT[unit.kind]);
    var list = el("dl", "blines");
    lines.forEach(function (line) {
      var row = el("div", "bline");
      row.append(el("dt", "", line[0]), el("dd", "", line[1]));
      list.appendChild(row);
    });
    card.appendChild(list);
    return [card];
  }

  function create(api, id) {
    var el = api.el;
    var names = api.names;
    var kit = window.CommanderLightParts.create(el);
    var node = el("div", "dpage");
    var chips = el("div", "chips above");
    chips.setAttribute("role", "group");
    chips.setAttribute("aria-label", "Game profiles");
    var panel = el("div", "tabpanel mppanel evpanel");
    panel.id = "tabpanel-" + id;
    panel.setAttribute("role", "tabpanel");
    panel.setAttribute("aria-labelledby", "tab-" + id + "-" + TABS[0].id);
    var bare = el("div", "tabpanel mppanel evpanel");
    var tabs = api.tabBar(id, TABS, TABS[0].id, function () {});
    var status = el("p", "note");
    status.setAttribute("aria-live", "polite");
    var controls = window.CommanderLightPage.create(el, kit, { id: id, effects: EFFECTS, bars: {}, first: FIRST, locked: locked, edit: edit, preview: preview });
    var drawing = null;
    var isWide = true;
    var pg = {
      last: {}, game: "", zone: "", draft: null, dirty: false, saving: null, turn: 0, heldBy: null,
      error: "", note: "", waits: false, connected: false, drawn: "", visible: true
    };

    var saves = window.CommanderPageSave.create(api, id, {
      dirty: isDirty, save: save, draw: draw,
      turn: function () { return pg.turn; },
      ended: function () { pg.saving = null; },
      say: function (text) { pg.error = text; }
    });

    function state() {
      return api.state() || {};
    }

    function unit() {
      pg.last = at(state().units, id) || pg.last;
      return pg.last;
    }

    function zones() {
      return unit().zones || [];
    }

    function entryIn(list) {
      return (state()[list] || []).find(function (one) { return one.id === id; });
    }

    function device() {
      return entryIn("devices") || {};
    }

    function held() {
      return !!device().held || !!pg.heldBy && pg.heldBy === unit();
    }

    function locked() {
      return held() || !!pg.saving || !!unit().loadError || !!state().loadError;
    }

    function stored(game) {
      return at(unit().profiles, game);
    }

    function fallback() {
      return pg.game === "desktop" ? null : stored("desktop");
    }

    function own() {
      var draft = pg.draft;
      var before = draft && draft.isRemoved ? null : stored(pg.game);
      if (!draft || !zones().some(function (z) { return at(draft.zones, z.id); })) {
        return before;
      }
      return lightingOf(zones(), function (zone) {
        return changedLook(lookIn(before || fallback(), zone), at(draft.zones, zone));
      });
    }

    function selected() {
      return Math.max(0, zones().findIndex(function (z) { return z.id === pg.zone; }));
    }

    function isDirty() {
      return !!pg.draft && !isSame(zones(), own(), stored(pg.game));
    }

    function put(field, value) {
      if (locked()) {
        return;
      }
      if (field === "effect" && !value) {
        pg.draft = { isRemoved: true, zones: Object.create(null) };
      } else {
        var zone = zones()[selected()].id;
        pg.draft = pg.draft || { isRemoved: false, zones: Object.create(null) };
        pg.draft.zones[zone] = pg.draft.zones[zone] || {};
        pg.draft.zones[zone][field] = value;
      }
      pg.draft = isDirty() ? pg.draft : null;
      pg.note = "";
      pg.error = "";
    }

    function edit(field, value) {
      put(field, value);
      draw();
    }

    function preview(field, value) {
      put(field, value);
      var keys = node.querySelector(".evkeys");
      if (keys) {
        keys.setAttribute("opacity", window.CommanderKeyboardPic.level(value));
      }
      changed();
    }

    function changed() {
      var dirty = isDirty();
      if (pg.dirty !== dirty) {
        pg.dirty = dirty;
        api.onDirtyChange(dirty);
      }
    }

    function profile(to) {
      api.whenSaved(function () {
        pg.game = to;
        discard();
      });
    }

    function pick(zone) {
      if (!locked()) {
        pg.zone = zone;
        draw();
      }
    }

    function partsStage(lighting, light) {
      var box = el("div", "lstage");
      var stage = mouseStage(el, kit, { id: id, zones: zones(), lighting: lighting, selected: selected(), locked: locked(), wide: isWide, onPick: pick });
      drawing = stage.drawing;
      box.appendChild(stage.node);
      if (light) {
        box.appendChild(allParts(el, id, controls.removeButton()));
      }
      return box;
    }

    function notices() {
      if (held()) {
        return device().heldLines ? [api.problemNotice(id, device().heldLines, device().heldHelp)] : [];
      }
      var reason = api.refusedNotice(id);
      return reason || !device().connected ? [reason || api.awayNotice(id)] : [];
    }

    function readParts() {
      var trouble = notices();
      var line = "Commander can read " + names.inSentence(id) + ", but can't change its settings yet.";
      return trouble.length ? trouble : [api.plainNotice(id, [line], READ_HELP)].concat(readings(el, kit, unit()));
    }

    function parts() {
      var isKeyboard = unit().kind === "keyboard";
      var zone = zones()[selected()];
      var lighting = own();
      var light = lighting && lookIn(lighting, zone.id);
      var line = fallback() ? SAYS.fallback(api.profiles()[0].name) : SAYS.nothing;
      var cards = el("div", "ldock leven evdock");
      var card = controls.effects(light, line, { remove: isKeyboard });
      cards.appendChild(card);
      if (light && light.effect === "color") {
        cards.appendChild(controls.settings(light, {}, { brightness: !isKeyboard }));
      } else {
        card.classList.add("lwide");
      }
      if (!isKeyboard) {
        card.querySelector(".ltiles").setAttribute("aria-labelledby", id + "-zone-" + zone.id + " " + id + "-effect");
      }
      var shown = lighting || fallback();
      var stage = isKeyboard ? keyboardStage(el, controls, names.bare(id), at(shown, zone.id), light) : partsStage(shown, light);
      return notices().concat(stage, cards, status);
    }

    function stopDrawing() {
      if (drawing) {
        isWide = drawing.isWide();
        drawing.stop();
        drawing = null;
      }
    }

    function redraw(list) {
      var focus = document.activeElement;
      var key = node.contains(focus) && focus.getAttribute("data-key");
      var error = unit().loadError || state().loadError;
      var top = error ? [api.folderBanner(error)] : [];
      if (unit().readOnly) {
        stopDrawing();
        window.CommanderCommon.replaceKeeping(node, top.concat(bare));
        replaceOnHelp(bare, readParts(), focus, key, id + ":help:");
        return;
      }
      window.CommanderCommon.profileChips(chips, el, id, list, pg.game, device().connected && unit().active, names.inSentence(id), profile);
      window.CommanderCommon.replaceKeeping(node, top.concat(chips, tabs, panel));
      tabs.setAttribute("aria-label", names.bare(id));
      var line = pg.error || pg.note;
      status.classList.toggle("error", !!pg.error);
      status.hidden = !line;
      if (line !== status.textContent) {
        status.textContent = line;
      }
      stopDrawing();
      window.CommanderCommon.replaceKeeping(panel, parts());
      if (drawing) {
        drawing.layout();
      }
      if (key && focus !== document.activeElement) {
        focusOn(node, key, id + ":remove");
      }
    }

    function renewNote() {
      var isBack = !!device().connected && !pg.connected;
      if (held() || pg.waits && isBack) {
        pg.note = "";
      } else if (pg.note && pg.waits) {
        pg.note = api.savedLater(id);
      }
      pg.connected = !!device().connected;
    }

    function draw() {
      var list = api.profiles();
      function has(game) {
        return list.some(function (g) { return g.id === game; });
      }
      if (!unit().readOnly && !has(pg.game) && !pg.draft) {
        pg.game = has(unit().active) ? unit().active : "desktop";
      }
      renewNote();
      var now = JSON.stringify([
        unit(), device(), pg.game, pg.zone, own(), list, locked(), names.bare(id), names.inSentence(id), state().loadError, pg.error, pg.note
      ]);
      if (pg.visible && now !== pg.drawn && (zones().length || unit().readOnly)) {
        pg.drawn = now;
        redraw(list);
      }
      changed();
    }

    function keepWhatChanged(args) {
      var now = own();
      var sent = args.lighting;
      api.takeLighting(id, args.profile, sent);
      var left = now && differences(zones(), now, sent);
      if (now ? Object.keys(left).length : sent) {
        pg.draft = { isRemoved: !now, zones: left || Object.create(null) };
      } else {
        pg.draft = null;
      }
    }

    function saveEnded(res, args) {
      if (res.ok) {
        keepWhatChanged(args);
        pg.error = "";
        pg.waits = !res.sent && !res.connected;
        pg.note = isDirty() ? "" : res.sent ? "Saved to " + names.inSentence(id) + "." : res.connected ? "Saved." : api.savedLater(id);
      }
      if (res.held || res.refused === "held") {
        pg.heldBy = unit();
        api.readState();
      } else if (!res.ok) {
        return saves.refused(res);
      }
      draw();
      return !!res.ok;
    }

    function save() {
      if (pg.saving) {
        return pg.saving;
      }
      if (!isDirty() || locked()) {
        return Promise.resolve(!isDirty());
      }
      var args = { device: id, profile: pg.game, lighting: own() };
      pg.note = "";
      pg.error = "";
      pg.saving = saves.send("saveUnitLighting", args, function (res) {
        return saveEnded(res, args);
      });
      draw();
      return pg.saving;
    }

    function discard() {
      pg.turn++;
      pg.draft = null;
      pg.note = "";
      pg.error = "";
      draw();
    }

    return {
      node: node,
      lead: function () {
        var battery = device().battery;
        return ((entryIn("modules") || {}).lead || "") + (battery ? " \u00b7 battery " + battery : "");
      },
      draw: function () {
        pg.visible = true;
        draw();
      },
      refresh: function () {
        if (pg.draft && (!entryIn("modules") || unit().readOnly)) {
          discard();
        }
      },
      dirty: isDirty, save: save, discard: discard,
      changedTabs: function () { return [TABS[0].label]; },
      stopRecording: function () {
        pg.visible = false;
        pg.drawn = "";
        stopDrawing();
      }
    };
  }

  window.CommanderDevicePage = { create: create };
})();