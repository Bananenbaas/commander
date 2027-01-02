/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var EFFECTS = { color: "One color", off: "Off" };
  var NOT_SET = "Not set by Commander";
  var CANT_BE_SET = "Can't be set in Commander yet";
  var NO_LIGHTS = "No lights connected";
  var ALL_PARTS = "All parts";
  var ABOUT = { mouse: "About this mouse", keyboard: "About this keyboard" };
  var DRAFT = window.CommanderDeviceDraft;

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

  function keyboard(el, controls, name, look, light) {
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

  function mouse(zones) {
    return { cls: "dvstage", label: 200, model: window.CommanderDevicePic.mouse(zones), stage: window.CommanderMousePic.stage };
  }

  function controller(zones) {
    var pic = window.CommanderControllerPic;
    return { cls: "cpstage", label: 158, least: pic.least(zones.length), model: { zones: zones }, stage: pic.stage };
  }

  function summary(kit, zone, look) {
    if (zone.empty) {
      return [kit.words(NO_LIGHTS)];
    }
    if (zone.untried) {
      return [kit.words(CANT_BE_SET)];
    }
    if (!look || !look.effect) {
      return [kit.words(NOT_SET)];
    }
    return look.effect === "color" ? kit.lamp(look, EFFECTS.color, "", look.brightness + "%") : [kit.words(EFFECTS.off)];
  }

  function cardOf(kit, page, zone, look) {
    var about = { id: page.id + "-zone-" + zone.id, title: zone.label, clip: true, sum: summary(kit, zone, look) };
    if (!DRAFT.canSet(zone)) {
      return kit.part(Object.assign(about, { cls: "mpfixedpart" }));
    }
    return kit.part(Object.assign(about, {
      key: page.id + ":zone:" + zone.id, on: page.zones[page.selected] === zone, off: page.locked,
      onPick: function () { page.onPick(zone.id); }
    }));
  }

  function drawn(el, kit, page) {
    var pic = page.kind === DRAFT.CONTROLLER ? controller(page.zones) : mouse(page.zones);
    var box = el("div", "mpstagecard mbstage " + pic.cls);
    var list = el("div", "lpartlist");
    var lit = {};
    var pickable = [];
    var items = page.zones.map(function (z, i) {
      var key = "l" + i;
      var look = page.lighting && DRAFT.of(page.kind).lookIn(page.lighting, z.id);
      if (DRAFT.canSet(z)) {
        pickable.push(key);
        if (look && look.effect === "color") {
          lit[key] = { color: look.color, level: look.brightness };
        }
      }
      return { key: key, node: cardOf(kit, page, z, look) };
    });
    if (page.hasNoCards) {
      items = [];
    }
    items.forEach(function (item) { list.appendChild(item.node); });
    box.appendChild(list);
    return {
      node: box,
      drawing: pic.model && window.CommanderBoardPic.observe(box, pic.model, {
        wide: page.wide, items: items, lit: lit, selected: "l" + page.selected, label: pic.label, least: pic.least,
        pickable: page.locked ? [] : pickable,
        onPick: function (key) { page.onPick(page.zones[Number(key.slice(1))].id); },
        stage: pic.stage
      })
    };
  }

  function parts(el, kit, page, remove) {
    var box = el("div", "lstage");
    var stage = drawn(el, kit, page);
    box.appendChild(stage.node);
    if (remove) {
      box.appendChild(allParts(el, page.id, remove));
    }
    return { node: box, drawing: stage.drawing };
  }

  function readings(el, kit, unit) {
    var lines = [["Firmware", unit.firmware], ["Report rate", unit.reportRate && unit.reportRate + " Hz"]].filter(function (line) { return line[1]; });
    if (!lines.length || !ABOUT[unit.kind]) {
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

  window.CommanderDeviceStage = { EFFECTS: EFFECTS, keyboard: keyboard, parts: parts, readings: readings };
})();
