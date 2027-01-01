/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var TABS = [{ id: "lighting", label: "Lighting" }];
  var READ_HELP = { name: "About changing settings", text: "Commander only changes settings on a model after someone has tested that model." };
  var SAYS = window.CommanderLightPage.SAYS;
  var DRAFT = window.CommanderDeviceDraft;
  var STAGE = window.CommanderDeviceStage;
  var at = DRAFT.at;

  function noLights(name) {
    return ["No lights are connected to " + name + ".", "To set lighting here, turn off your PC, then connect a light strip or a fan with lights to " + name + "."];
  }

  function profilesRow(el) {
    var chips = el("div", "chips above");
    chips.setAttribute("role", "group");
    chips.setAttribute("aria-label", "Game profiles");
    return chips;
  }

  function lightingPanel(el, id) {
    var panel = el("div", "tabpanel mppanel evpanel");
    panel.id = "tabpanel-" + id;
    panel.setAttribute("role", "tabpanel");
    panel.setAttribute("aria-labelledby", "tab-" + id + "-" + TABS[0].id);
    return panel;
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

  function create(api, id) {
    var el = api.el;
    var names = api.names;
    var kit = window.CommanderLightParts.create(el);
    var node = el("div", "dpage");
    var chips = profilesRow(el);
    var panel = lightingPanel(el, id);
    var bare = el("div", "tabpanel mppanel evpanel");
    var tabs = api.tabBar(id, TABS, TABS[0].id, function () {});
    var status = el("p", "note");
    status.setAttribute("aria-live", "polite");
    var controls = window.CommanderLightPage.create(el, kit, { id: id, effects: STAGE.EFFECTS, bars: {}, first: DRAFT.FIRST, locked: locked, edit: edit, preview: preview });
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
      return sums().own(zones(), pg.draft, stored(pg.game), fallback());
    }

    function sums() {
      return DRAFT.of(unit().kind);
    }

    function selected() {
      var chosen = zones().findIndex(function (z) { return z.id === pg.zone && DRAFT.canSet(z); });
      return chosen >= 0 ? chosen : zones().findIndex(DRAFT.canSet);
    }

    function hasNoneToSet() {
      return unit().kind === DRAFT.CONTROLLER && zones().length > 0 && selected() < 0;
    }

    function isDirty() {
      return !!pg.draft && !sums().isSame(zones(), own(), stored(pg.game));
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

    function partsStage(lighting, remove, hasNoCards) {
      var page = { id: id, kind: unit().kind, zones: zones(), lighting: lighting, selected: selected(), locked: locked(), wide: isWide, onPick: pick, hasNoCards: hasNoCards };
      var stage = STAGE.parts(el, kit, page, remove);
      drawing = stage.drawing;
      return stage.node;
    }

    function notices() {
      if (held()) {
        return device().heldLines ? [api.problemNotice(id, device().heldLines, device().heldHelp)] : [];
      }
      var reason = api.refusedNotice(id);
      return reason || !device().connected ? [reason || api.awayNotice(id)] : [];
    }

    function partsWithoutChoice() {
      var name = names.inSentence(id);
      var isEmpty = zones().every(function (z) { return z.empty; });
      var calm = isEmpty ? [api.plainNotice(id, noLights(name))] : [];
      var trouble = notices();
      return (trouble.length ? trouble : calm).concat(partsStage(null, null, isEmpty));
    }

    function readParts() {
      var trouble = notices();
      var line ="Commander can read " + names.inSentence(id) + ", but can't change its settings yet.";
      return trouble.length ? trouble : [api.plainNotice(id, [line], READ_HELP)].concat(STAGE.readings(el, kit, unit()));
    }

    function parts() {
      var isKeyboard = unit().kind === "keyboard";
      var zone = zones()[selected()];
      var lighting = own();
      var look = lighting && sums().lookIn(lighting, zone.id);
      var light = look && look.effect ? look : null;
      var line = !lighting && fallback() ? SAYS.fallback(api.profiles()[0].name) : SAYS.nothing;
      var isOne = zones().length === 1;
      var cards = el("div", "ldock leven evdock");
      var card = controls.effects(light, line, { remove: isOne });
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
      var stage = isKeyboard ? STAGE.keyboard(el, controls, names.bare(id), at(shown, zone.id), light) : partsStage(shown, lighting && !isOne && controls.removeButton());
      return notices().concat(stage, cards, status);
    }

    function stopDrawing() {
      if (drawing) {
        isWide = drawing.isWide();
        drawing.stop();
        drawing = null;
      }
    }

    function layOut() {
      if (drawing) {
        drawing.layout();
      }
    }

    function redraw(list) {
      var focus = document.activeElement;
      var key = node.contains(focus) && focus.getAttribute("data-key");
      var error = unit().loadError || state().loadError;
      var top = error ? [api.folderBanner(error)] : [];
      if (unit().readOnly || hasNoneToSet()) {
        stopDrawing();
        window.CommanderCommon.replaceKeeping(node, top.concat(bare));
        replaceOnHelp(bare, unit().readOnly ? readParts() : partsWithoutChoice(), focus, key, id + ":help:");
        layOut();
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
      layOut();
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
      api.takeLighting(id, args.profile, args.lighting);
      pg.draft = sums().left(zones(), pg.draft, now, args.lighting);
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
        if (pg.draft && (!entryIn("modules") || unit().readOnly || hasNoneToSet())) {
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
