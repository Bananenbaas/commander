/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var DEVICE = "everest";
  var TABS = [{ id: "lighting", label: "Lighting" }, { id: "dock", label: "Media dock" }];
  var SAYS = {
    nothing: "You haven't set any lighting here yet. Choose an effect to start.",
    fallback: function (name) { return "This profile uses " + name + "'s lighting. Choose an effect to give it its own."; }
  };
  var EFFECTS = {
    color: "One color", wave: "Wave", tornado: "Tornado", breathing: "Breathing",
    reactive: "Reactive", matrix: "Matrix", yeti: "Yeti", off: "Off"
  };
  var LABELS = {
    one: "One color", two: "Two colors", rainbow: "Rainbow",
    left: "Left", right: "Right", up: "Up", down: "Down",
    clockwise: "Clockwise", counterclockwise: "Counterclockwise"
  };
  var lights = window.CommanderEverestPic.rainbow;
  var FIRST = lights[3].toUpperCase();
  var SECOND = lights[5].toUpperCase();
  var BARS = {
    wave: window.CommanderMousePic.cycleLook(),
    tornado: "linear-gradient(90deg, " + [SECOND, lights[4], FIRST, lights[4], SECOND].join(", ") + ")",
    reactive: "linear-gradient(90deg, " + FIRST + " 0 42%, " + SECOND + " 42% 58%, " + FIRST + " 58%)",
    matrix: "repeating-linear-gradient(90deg, " + lights[2] + " 0 8px, transparent 8px 20px)",
    yeti: "linear-gradient(90deg, " + SECOND + ", " + FIRST + ")"
  };

  function campLines(names) {
    var name = names.inSentence(DEVICE);
    return ["Base Camp is controlling " + name + ".", "Close Base Camp to use " + name + " in Commander."];
  }

  window.CommanderService.baseCampLighting(DEVICE);
  window.CommanderHeld = window.CommanderHeld || {};
  window.CommanderHeld[DEVICE] = campLines;

  function lighting(draft, can) {
    if (!draft.effect) {
      return null;
    }
    var out = { effect: draft.effect, brightness: can.brightness ? draft.brightness : 75 };
    if (can.kinds) {
      out.kind = can.kinds.includes(draft.kind) ? draft.kind : draft.effect === "breathing" ? "one" : "rainbow";
    }
    if (can.colors && out.kind !== "rainbow") {
      out.color = draft.color;
      if (can.colors === 2 && out.kind !== "one") {
        out.color2 = draft.color2;
      }
    }
    if (can.speed) {
      out.speed = draft.speed;
    }
    if (can.directions) {
      out.direction = can.directions.includes(draft.direction) ? draft.direction : can.directions.includes("right") ? "right" : can.directions[0];
    }
    return out;
  }

  function controlsFor(el, kit, page) {
    function label(field, text) {
      var lab = el("label", "label-caps", text);
      lab.htmlFor = DEVICE + "-" + field;
      lab.id = lab.htmlFor + "-label";
      return lab;
    }

    function range(light, field, min, max, suffix) {
      var made = kit.slider(DEVICE + ":" + field, DEVICE + "-" + field + "-label", min, max, light[field], function (v) {
        return (v === null ? light[field] : v) + suffix;
      }, page.locked(), function (v) {
        page.edit(field, v);
      });
      made.input.addEventListener("input", function () {
        page.preview(field, Number(made.input.value));
      });
      window.CommanderCrop.holdRedraws(made.input);
      return made;
    }

    function choices(light, field, options, title) {
      var group = el("div", "seg");
      var head = el("span", "label-caps", title);
      head.id = DEVICE + "-" + field + "-label";
      group.setAttribute("role", "group");
      group.setAttribute("aria-labelledby", head.id);
      options.forEach(function (value) {
        var b = el("button", "", LABELS[value]);
        b.type = "button";
        b.disabled = page.locked();
        b.setAttribute("data-key", DEVICE + ":" + field + ":" + value);
        b.setAttribute("aria-pressed", String(value === light[field]));
        b.addEventListener("click", function () {
          page.edit(field, value);
        });
        group.appendChild(b);
      });
      return kit.field(head, group);
    }

    function color(light, field, title) {
      var input = el("input", "lcolor");
      input.type = "color";
      input.id = DEVICE + "-" + field;
      input.disabled = page.locked();
      input.value = light[field];
      input.setAttribute("data-key", DEVICE + ":" + field);
      input.setAttribute("aria-label", title);
      input.addEventListener("change", function () {
        page.edit(field, input.value.toUpperCase());
      });
      return input;
    }

    function settings(light, can) {
      var box = kit.card("", EFFECTS[light.effect]);
      var controls = el("div", "lctl");
      if (can.kinds) {
        controls.appendChild(choices(light, "kind", can.kinds, "Colors"));
      }
      if (light.color) {
        var colors = el("div", "lcolors");
        colors.appendChild(color(light, "color", light.color2 ? "First color" : "Color"));
        if (light.color2) {
          colors.appendChild(color(light, "color2", "Second color"));
        }
        controls.appendChild(can.kinds ? colors : kit.field(label("color", light.color2 ? "Colors" : "Color"), colors));
      }
      if (can.speed) {
        var speed = range(light, "speed", 1, 5, "");
        var row = el("div", "row lrange-row");
        row.append(el("span", "muted", "Slow"), speed.input, el("span", "muted", "Fast"));
        controls.appendChild(kit.field(label("speed", "Speed"), row));
      }
      if (can.directions) {
        controls.appendChild(choices(light, "direction", can.directions, "Direction"));
      }
      box.appendChild(controls);
      return box;
    }

    function effects(light, line) {
      var box = kit.card("", "Effect");
      var tiles = el("div", "ltiles");
      box.firstChild.id = "everest-effect";
      tiles.setAttribute("role", "group");
      tiles.setAttribute("aria-labelledby", box.firstChild.id);
      Object.keys(EFFECTS).forEach(function (effect) {
        var tile = kit.tile({
          key: DEVICE + ":effect:" + effect, name: EFFECTS[effect], effect: effect,
          color: light && light.effect === "color" ? light.color : FIRST,
          on: !!light && light.effect === effect, off: page.locked(),
          onPick: function () {
            if (!light || light.effect !== effect) {
              page.edit("effect", effect);
            }
          }
        });
        if (BARS[effect]) {
          tile.lastChild.style.background = BARS[effect];
        }
        tiles.appendChild(tile);
      });
      box.appendChild(tiles);
      if (light) {
        var row = el("div", "lremove");
        var remove = el("button", "bsmall danger", "Remove lighting");
        remove.type = "button";
        remove.disabled = page.locked();
        remove.setAttribute("data-key", "everest:remove");
        remove.addEventListener("click", function () {
          page.edit("effect", "");
        });
        row.appendChild(remove);
        box.appendChild(row);
      } else {
        box.appendChild(el("p", "note", line));
      }
      return box;
    }

    return { label: label, range: range, settings: settings, effects: effects };
  }

  function messages(api, notice, board, held) {
    var service = notice.node();
    var list = [];
    if (service) {
      list.push(service);
    }
    if (held) {
      if (!notice.running() && !notice.busy()) {
        list.push(api.problemNotice(DEVICE, campLines(api.names)));
      }
    } else {
      var reason = api.refusedNotice(DEVICE);
      if (!reason && board.unanswered) {
        reason = api.problemNotice(DEVICE, [api.noAnswer(DEVICE)]);
      }
      if (reason || !board.connected) {
        list.push(reason || api.awayNotice(DEVICE));
      }
    }
    return list;
  }

  function create(api) {
    var el = api.el;
    var names = api.names;
    var kit = window.CommanderLightParts.create(el);
    var node = el("div", "dpage");
    var chips = el("div", "chips above");
    chips.setAttribute("role", "group");
    chips.setAttribute("aria-label", "Game profiles");
    var panel = el("div", "tabpanel mppanel evpanel");
    panel.id = "tabpanel-everest";
    panel.setAttribute("role", "tabpanel");
    var status = el("p", "note");
    status.setAttribute("aria-live", "polite");
    var controls = controlsFor(el, kit, { locked: locked, edit: edit, preview: preview });
    var pg = {
      tab: "", game: "", draft: null, dirty: "", saving: null, turn: 0, heldBy: null,
      error: "", note: "", waits: false, connected: false, drawn: "", visible: true
    };

    var tabs = null;
    var dock = window.CommanderEverestDock.create({
      api: api, kit: kit, board: board, draw: draw, held: held,
      locked: function () { return held() || !!board().loadError || !!state().loadError; },
      taken: function () {
        pg.heldBy = state().everest;
        api.readState();
      }
    });
    openTab("lighting");

    var saves = window.CommanderPageSave.create(api, DEVICE, {
      dirty: lightDirty, save: saveLight, draw: draw,
      turn: function () { return pg.turn; },
      ended: function () { pg.saving = null; },
      say: function (text) { pg.error = text; }
    });

    var notice = window.CommanderService.create(api, {
      device: DEVICE,
      redraw: function () {
        pg.drawn = "";
        draw();
      },
      shown: function () { return !!board().connected || held(); },
      taken: held
    });

    function state() {
      return api.state() || {};
    }

    function board() {
      return state().everest || {};
    }

    function moduleInfo() {
      return (state().modules || []).find(function (m) {
        return m.id === DEVICE;
      }) || {};
    }

    function held() {
      return !!board().held || !!pg.heldBy && pg.heldBy === state().everest;
    }

    function locked() {
      return held() || !!pg.saving || !!board().loadError || !!state().loadError;
    }

    function stored(id) {
      return (board().profiles || {})[id] || null;
    }

    function adjusts(effect) {
      return (board().adjusts || {})[effect] || {};
    }

    function own() {
      return pg.draft ? lighting(pg.draft, adjusts(pg.draft.effect)) : stored(pg.game);
    }

    function openTab(id) {
      pg.tab = id;
      tabs = api.tabBar(DEVICE, TABS, id, function (to) {
        pg.tab = to;
        draw();
      });
    }

    function changedTabs() {
      return TABS.filter(function (t) {
        return t.id === "dock" ? dock.dirty() : lightDirty();
      }).map(function (t) { return t.label; });
    }

    function isDirty() {
      return changedTabs().length > 0;
    }

    function lightDirty() {
      if (!pg.draft) {
        return false;
      }
      var before = stored(pg.game);
      var after = own();
      return !before || !after ? before !== after : Object.keys(after).some(function (key) {
        return before[key] !== after[key];
      });
    }

    function profile(id) {
      api.whenSaved(function () {
        pg.game = id;
        discard();
      });
    }

    function put(field, value) {
      if (locked()) {
        return;
      }
      if (!pg.draft) {
        var current = stored(pg.game);
        pg.draft = Object.assign({ color: FIRST, color2: SECOND, brightness: 75, speed: 3 }, current || stored("desktop"));
        if (!current) {
          delete pg.draft.kind;
          delete pg.draft.direction;
        }
      }
      pg.draft[field] = value;
      pg.note = "";
      pg.error = "";
    }

    function preview(field, value) {
      put(field, value);
      if (field === "brightness") {
        node.querySelector(".evkeys").setAttribute("opacity", window.CommanderEverestPic.level(value));
      }
      changed();
    }

    function edit(field, value) {
      put(field, value);
      draw();
    }

    function changed() {
      var dirty = changedTabs().join();
      if (pg.dirty !== dirty) {
        pg.dirty = dirty;
        api.onDirtyChange(!!dirty);
      }
    }

    function stage(light) {
      var box = el("div", "lstage");
      var boardPic = el("div", "lboard evboard");
      boardPic.appendChild(window.CommanderEverestPic.create(board(), light || { effect: "off" }, names.bare(DEVICE)));
      box.appendChild(boardPic);
      if (light && adjusts(light.effect).brightness) {
        var strip = el("div", "lstrip");
        var bright = el("div", "lbright");
        var slider = controls.range(light, "brightness", 0, 100, "%");
        bright.append(slider.input, slider.value);
        strip.append(controls.label("brightness", "Brightness"), bright);
        box.appendChild(strip);
      }
      return box;
    }

    function parts() {
      var kids = messages(api, notice, board(), held());
      if (pg.tab === "dock") {
        return kids.concat(dock.parts());
      }
      var light = own();
      var fallback = pg.game !== "desktop" && stored("desktop");
      kids.push(stage(light || fallback));
      var cards = el("div", "ldock leven evdock");
      var card = controls.effects(light, fallback ? SAYS.fallback(api.profiles()[0].name) : SAYS.nothing);
      var can = light && adjusts(light.effect);
      cards.appendChild(card);
      if (can && (can.colors || can.speed || can.directions)) {
        cards.appendChild(controls.settings(light, can));
      } else {
        card.classList.add("lwide");
      }
      kids.push(cards, status);
      return kids;
    }

    function redraw(list) {
      var focus = document.activeElement;
      var key = node.contains(focus) && focus.getAttribute("data-key");
      var kids = [];
      var error = board().loadError || state().loadError;
      if (error) {
        kids.push(api.folderBanner(error));
      }
      window.CommanderCommon.profileChips(chips, el, DEVICE, list, pg.game, board().connected && board().active,
        names.inSentence(DEVICE), profile);
      if (pg.tab === "lighting") {
        kids.push(chips);
      }
      kids.push(tabs, panel);
      panel.setAttribute("aria-labelledby", "tab-everest-" + pg.tab);
      window.CommanderCommon.replaceKeeping(node, kids);
      var line = pg.error || pg.note;
      status.classList.toggle("error", !!pg.error);
      status.hidden = !line;
      if (line !== status.textContent) {
        status.textContent = line;
      }
      window.CommanderCommon.replaceKeeping(panel, parts());
      if (key && focus !== document.activeElement) {
        var next = Array.from(node.querySelectorAll("[data-key]")).find(function (n) {
          return n.getAttribute("data-key") === key && !n.disabled;
        });
        if (!next && key === "everest:remove") {
          next = node.querySelector(".ltile:not(:disabled)");
        }
        (next || tabs.querySelector('[aria-selected="true"]')).focus({ preventScroll: true });
      }
    }

    function draw() {
      var list = api.profiles();
      if (!list.some(function (g) { return g.id === pg.game; }) && !pg.draft) {
        pg.game = list.some(function (g) { return g.id === board().active; }) ? board().active : "desktop";
      }
      if (held() || pg.waits && board().connected && !pg.connected) {
        pg.note = "";
      } else if (pg.note && pg.waits) {
        pg.note = api.savedLater(DEVICE);
      }
      pg.connected = !!board().connected;
      var now = JSON.stringify([board(), pg.game, own(), list, locked(), names.bare(DEVICE), state().loadError, pg.error, pg.note, pg.tab, dock.key()]);
      if (pg.visible && now !== pg.drawn) {
        pg.drawn = now;
        redraw(list);
      }
      changed();
    }

    function saveEnded(res, args) {
      if (res.ok) {
        board().profiles[args.profile] = args.lighting;
        pg.draft = null;
        pg.waits = !res.sent;
        pg.note = res.sent ? "Saved to " + names.inSentence(DEVICE) + "." : api.savedLater(DEVICE);
      }
      if (res.held || res.refused === "held") {
        pg.heldBy = state().everest;
        api.readState();
      } else if (!res.ok) {
        return saves.refused(res);
      }
      draw();
      return !!res.ok;
    }

    function save() {
      return saveLight().then(function (ok) {
        return ok ? dock.save().then(function (done) { return done ? "" : "dock"; }) : "lighting";
      }).then(function (failed) {
        if (failed && failed !== pg.tab) {
          openTab(failed);
          draw();
        }
        if (failed === "dock") {
          dock.focusWrong();
        }
        return !failed;
      });
    }

    function saveLight() {
      if (pg.saving) {
        return pg.saving;
      }
      if (!lightDirty() || locked()) {
        return Promise.resolve(!lightDirty());
      }
      var args = { profile: pg.game, lighting: own() };
      pg.note = "";
      pg.error = "";
      pg.saving = saves.send("saveEverest", args, function (res) {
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
      dock.discard();
      draw();
    }

    function refresh() {
      if (pg.visible) {
        notice.load();
      }
    }

    return {
      node: node,
      lead: function () {
        return moduleInfo().lead || "";
      },
      draw: function () {
        pg.visible = true;
        if (!node.isConnected || pg.wasHeld !== held()) {
          notice.load();
        }
        pg.wasHeld = held();
        draw();
      },
      refresh: refresh, dirty: isDirty, save: save, discard: discard,
      changedTabs: changedTabs,
      stopRecording: function () {
        pg.visible = false;
        pg.drawn = "";
      }
    };
  }

  window.CommanderPages = window.CommanderPages || {};
  window.CommanderPages[DEVICE] = { create: create };
})();
