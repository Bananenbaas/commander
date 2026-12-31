/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var ANSWER_MS = 3;
  var EVENT_MS = 50;
  var MOST_LETTERS = 22;
  var files = window.testAnswers;
  var setup = window.testSetup;
  var states = window.testStates;
  var now = {};
  var LISTED = ["devices", "modules"];
  var NEEDS_FOLDER = ["deviceLight", "deviceProfile", "gameProfile"];
  var listeners = [];
  var calls = [];
  var plans = window.testPlans;
  var held = [];
  var drafts = {};
  var lights = {};
  var services = {};
  var shortNames = {};
  var saves = 0;

  function copy(v) {
    return JSON.parse(JSON.stringify(v));
  }

  function file(name) {
    if (!Object.prototype.hasOwnProperty.call(files, name)) {
      throw new Error("the stand-in has no answer " + name);
    }
    return copy(files[name]);
  }

  function filled(name, changes) {
    var out = file(name);
    Object.keys(changes).forEach(function (key) {
      if (!Object.prototype.hasOwnProperty.call(out, key)) {
        throw new Error("Commander's answer " + name + " has no " + key);
      }
      out[key] = changes[key];
    });
    return out;
  }

  function merge(into, change) {
    Object.keys(change).forEach(function (key) {
      var v = change[key];
      if (LISTED.indexOf(key) >= 0) {
        v.forEach(function (part) {
          var entry = find(into[key], "id", part.id);
          if (entry) {
            merge(entry, part);
          } else if (part.isNew) {
            into[key].push(copy(part));
          }
        });
      } else if (v && typeof v === "object" && !Array.isArray(v) && into[key] && typeof into[key] === "object") {
        merge(into[key], v);
      } else {
        into[key] = copy(v);
      }
    });
  }

  Object.keys(setup).forEach(function (name) {
    var changed = file(name);
    merge(changed, setup[name]);
    files[name] = changed;
  });

  var state = file("state");
  merge(state, situation("running"));
  now = situation(window.testState);
  var settings = file("settings");
  var deviceUpdate;
  var deviceChosen = false;
  var mouse = file("mouse");
  var kept = file("keptGameProfiles").profiles.map(function (k) {
    return { id: k.id, name: k.name, game: { id: "profiles/" + k.id + ".toml", name: k.name, program: "", kb7: null, file: pathOf(k.id) } };
  });
  var allDevices = copy(state.devices);

  function pathOf(id) {
    return state.folder + "\\profiles\\" + id + ".toml";
  }

  function send(o) {
    var data = JSON.stringify(o);
    listeners.forEach(function (fn) {
      fn({ data: data });
    });
  }

  function emit(event, data) {
    send({ event: event, data: data });
  }

  function updateList() {
    return copy(state.pluginUpdates || { checked: "", plugins: {} });
  }

  function stateNow() {
    var out = copy(state);
    merge(out, now);
    out.keyboard.names = now.keyboard && now.keyboard.names;
    if (deviceUpdate) {
      out.kb7.update = copy(deviceUpdate);
    }
    out.devices = out.devices.filter(function (d) {
      return find(out.modules, "id", d.id).on;
    });
    Object.keys(out.units || {}).forEach(function (id) {
      if (!find(out.modules, "id", id).on) {
        delete out.units[id];
      }
    });
    return out;
  }

  function changedState() {
    setTimeout(function () {
      emit("state", stateNow());
    }, EVENT_MS);
  }

  function situation(name) {
    if (!Object.prototype.hasOwnProperty.call(states, name)) {
      throw new Error("the stand-in knows no state " + name);
    }
    return states[name];
  }

  function become(name) {
    now = situation(name);
    emit("state", stateNow());
  }

  function batteryIs(id, level) {
    find(state.devices, "id", id).battery = level;
    emit("state", stateNow());
  }

  function nameIs(id, name) {
    var out = stateNow();
    [out.devices, out.modules].forEach(function (list) {
      Object.assign(find(list, "id", id), { name: name, renamed: true });
    });
    emit("state", out);
  }

  function saved(name, more) {
    saves += 1;
    return filled(name || "save", Object.assign({ version: "s" + saves }, more));
  }

  function find(list, field, value) {
    return list.filter(function (e) {
      return e[field] === value;
    })[0];
  }

  function without(list, gone) {
    return list.filter(function (e) {
      return e !== gone;
    });
  }

  function onKB7(except) {
    var all = [{ number: state.desktop.kb7, name: state.desktop.name, id: "desktop" }].concat(state.games.map(function (g) {
      return { number: g.kb7, name: g.name, id: g.id };
    }));
    return all.filter(function (p) {
      return typeof p.number === "number" && p.id !== except;
    }).map(function (p) {
      return { number: p.number, name: p.name };
    });
  }

  function placeKB7() {
    var old = state.profiles;
    state.profiles = onKB7().sort(function (a, b) {
      return a.number - b.number;
    }).map(function (p) {
      var was = find(old, "name", p.name);
      return { number: p.number, name: p.name, file: was ? was.file : pathOf(p.name), buttons: was ? was.buttons : 0, lit: was ? was.lit : false };
    });
    state.kb7.inUse = state.profiles.length;
  }

  function gameProfile(id) {
    var taken = onKB7(id);
    var g = id === "desktop" ? { id: id, name: state.desktop.name, program: "", kb7: state.desktop.kb7 } : find(state.games, "id", id);
    if (!g && id !== "") {
      throw new Error("gameProfile: no game profile \"" + id + "\"");
    }
    g = g || { id: "", name: "", program: "", kb7: null };
    var out = filled("gameProfile", {
      id: g.id, name: g.name, shortName: shortNames[g.id] || "", program: g.program, kb7: g.kb7, desktop: id === "desktop", taken: taken,
      file: id === "desktop" ? "profiles/desktop.toml" : g.id, version: id === "" ? "" : "g" + saves,
      profiles: state.profiles.map(function (p) {
        return { number: p.number, name: p.name };
      })
    });
    out.places.forEach(function (p) {
      p.taken = taken.map(function (t) {
        return t.number;
      }).sort();
    });
    if (out.desktop) {
      delete out.displaypad;
    }
    return out;
  }

  function saveGameProfile(a) {
    var g = find(state.games, "id", a.id);
    if (a.id === "desktop") {
      state.desktop.name = a.name;
      state.desktop.kb7 = a.kb7;
    } else if (g) {
      g.name = a.name;
      g.program = a.program;
      g.kb7 = a.kb7;
    } else {
      g = { id: "profiles/" + a.name.toLowerCase().replace(/[^a-z0-9]+/g, "-") + ".toml", name: a.name, program: a.program, kb7: a.kb7 };
      g.file = pathOf(g.name);
      state.games.push(g);
    }
    shortNames[a.id === "desktop" ? a.id : g.id] = a.shortName;
    placeKB7();
    changedState();
    return saved("saveGameProfile", { id: a.id === "desktop" ? "profiles/desktop.toml" : g.id, version: "g" + (saves + 1) });
  }

  function makeDefault(id) {
    var g = find(state.games, "id", id);
    var old = { id: "profiles/desktop.toml", name: state.desktop.name, program: "", kb7: state.desktop.kb7, file: pathOf("desktop") };
    state.games = [old].concat(without(state.games, g));
    state.desktop = { name: g.name, kb7: g.kb7 };
    placeKB7();
    changedState();
    return saved();
  }

  function deleteGame(g, files) {
    state.games = without(state.games, g);
    if (!files) {
      kept.push({ id: g.id.replace(/^profiles\/|\.toml$/g, ""), name: g.name, game: g });
    }
    placeKB7();
    changedState();
    return filled("deleteGameProfile", {
      moved: files ? ["", "devices-kb7-", "devices-displaypad-"].map(function (from) {
        return "backup/changed/" + from + g.id.replace(/\//g, "-").replace(".toml", "-20261225-124640.toml");
      }) : []
    });
  }

  function loadKept(id) {
    var k = find(kept, "id", id);
    kept = without(kept, k);
    state.games.push(k.game);
    changedState();
    return saved("saveGameProfile", { id: k.game.id });
  }

  function freePlace() {
    return [0, 1, 2, 3, 4].filter(function (n) {
      return !find(state.profiles, "number", n);
    })[0];
  }

  function duplicateGame(id) {
    var from = id === "desktop" ? state.desktop : find(state.games, "id", id);
    var ending = " copy";
    for (var n = 2; find(state.games, "name", from.name + ending); n += 1) {
      ending = " copy " + n;
    }
    var free = freePlace();
    var g = { name: from.name + ending, program: "", kb7: typeof from.kb7 === "number" && free !== undefined ? free : null };
    g.id = "profiles/" + g.name.toLowerCase().replace(/[^a-z0-9]+/g, "-") + ".toml";
    g.file = pathOf(g.name);
    shortNames[g.id] = shortNames[id] ? shortNames[id] + ending : "";
    state.games.push(g);
    placeKB7();
    changedState();
    return saved("saveGameProfile", { id: g.id });
  }

  function moveRead(all, to, numbered) {
    var out = {};
    Object.keys(all).forEach(function (key) {
      var n = Number(key.split(" ").pop());
      if (numbered(key) && to[n] !== undefined) {
        all[key].profile = to[n];
        out[key.replace(/\d+$/, to[n])] = all[key];
      } else if (!numbered(key) || !Object.keys(to).some(function (from) { return to[from] === n; })) {
        out[key] = all[key];
      }
    });
    return out;
  }

  function moveProfiles(a) {
    if (a.version !== state.kb7.placesVersion) {
      return file("save.changed");
    }
    var to = {};
    a.places.map(function (p) {
      return { place: p.place, one: p.id === "desktop" ? state.desktop : find(state.games, "id", p.id) };
    }).forEach(function (p) {
      to[p.one.kb7] = p.place;
      p.one.kb7 = p.place;
    });
    drafts = moveRead(drafts, to, function (key) { return key.indexOf("kb7 ") === 0; });
    lights = moveRead(lights, to, function () { return true; });
    var on = stateNow().keyboard.profile;
    now = copy(now);
    now.keyboard = Object.assign({}, now.keyboard, { profile: to[on] === undefined ? on : to[on] });
    placeKB7();
    var out = saved();
    state.kb7.placesVersion = out.version;
    changedState();
    return out;
  }

  function addProfile(a) {
    var free = a && typeof a.place === "number" ? a.place : freePlace();
    var name = "Profile " + (free + 1);
    state.games.push({ id: "profiles/profile-" + (free + 1) + ".toml", name: name, program: "", kb7: free, file: pathOf(name) });
    placeKB7();
    changedState();
    return saved("newProfile", { newProfile: free });
  }

  function buttonsOf(a) {
    var key = a.device + " " + a.profile;
    if (!drafts[key]) {
      drafts[key] = file("deviceProfile." + a.device);
      drafts[key].profile = a.profile;
      if (a.device === "kb7") {
        drafts[key].name = (find(state.profiles, "number", a.profile) || { name: "" }).name;
        drafts[key].file = "devices/kb7/profiles/" + (a.profile ? "profile-" + (a.profile + 1) : "desktop") + ".toml";
      } else {
        drafts[key].file = "devices/displaypad/profiles/" + String(a.profile).replace(/^profiles\/|\.toml$/g, "") + ".toml";
      }
    }
    return drafts[key];
  }

  function saveButtons(a) {
    var out = saved(a.device === "kb7" ? "save" : "saveDisplayPad");
    var draft = buttonsOf(a);
    draft.buttons = copy(a.buttons);
    draft.version = out.version;
    return out;
  }

  function lightOf(a) {
    if (!lights[a.profile]) {
      lights[a.profile] = file("deviceLight");
      lights[a.profile].name = (find(state.profiles, "number", a.profile) || { name: "" }).name;
      lights[a.profile].file = "devices/kb7/profiles/" + (a.profile ? "profile-" + (a.profile + 1) : "desktop") + ".toml";
    }
    return lights[a.profile];
  }

  function saveLight(a) {
    var light = lightOf(a);
    var out = saved();
    if (a.simple !== undefined) {
      light.simple = copy(a.simple);
    }
    if (a.light !== undefined) {
      light.light = copy(a.light);
      light.simple = null;
    }
    if (a.stored) {
      light.stored = copy(a.stored);
    }
    light.version = out.version;
    return out;
  }

  function shortened(text) {
    return text.split("\n").map(function (line) {
      return line.length > MOST_LETTERS ? line.slice(0, MOST_LETTERS + 1).replace(/ [^ ]*$/, "") : line;
    }).join("\n");
  }

  function arrived(button, device, page, position, states, same) {
    var placed = Object.assign({}, button, { page: page, position: position });
    delete placed.confirmOff;
    var light = placed.state && states.indexOf(placed.state) < 0 && !same ? placed.state : "";
    placed.state = light ? "" : placed.state;
    if (device !== "displaypad" && placed.plugin) {
      placed.title = placed.title || placed.pluginText.split("{value}")[0].trim();
      placed.plugin = placed.pluginValue = placed.pluginText = "";
    }
    var fits = same || placed.picture ? placed.title : shortened(placed.title || "");
    var isCut = fits !== (placed.title || "");
    placed.title = isCut ? fits : placed.title;
    return { button: placed, light: light, isCut: isCut };
  }

  function placeGroup(a) {
    var shape = window.CommanderButtonPlace.shapes[a.to.device];
    var target = a.target || buttonsOf(a.to);
    var goesWith = a.group.map(function (at) {
      return find(a.source.filter(function (b) { return b.page === at.page; }), "position", at.position);
    });
    var group = goesWith.filter(function (b) {
      return shape.can.value || !b.plugin || b.steps.length;
    });
    var list = target.buttons.filter(function (b) {
      return !a.replace || b.page !== a.to.page || b.position !== a.to.positions[0];
    });
    var page = a.to.page;
    var spots = a.to.positions;
    shape.pages.forEach(function (n) {
      var free = window.CommanderButtonLanding.empty(shape, n, list);
      if (!spots && free.length >= group.length) {
        page = n;
        var goal = free.indexOf(group[0].position) < 0 ? free[0] : group[0].position;
        spots = window.CommanderButtonLanding.landing(shape, n, list, group, { columns: a.to.columns, position: group[0].position }, goal, false).spots;
      }
    });
    if (!spots) {
      var room = shape.pages.reduce(function (sum, n) { return sum + window.CommanderButtonLanding.empty(shape, n, list).length; }, 0);
      return { ok: false, why: room ? "room" : "full", room: room };
    }
    var arrivals = group.map(function (button, i) {
      var here = arrived(button, a.to.device, page, spots[i], target.states, false);
      list = list.concat(here.button);
      return { page: page, position: spots[i], labelDropped: a.device !== a.to.device && !!button.label, lightDropped: here.light, titleCut: here.isCut };
    });
    return {
      ok: true, source: a.mode === "move" ? a.source.filter(function (b) { return group.indexOf(b) < 0; }) : a.source, target: list,
      file: target.file || "", version: target.version, states: target.states, page: page, position: spots[0], arrivals: arrivals, skipped: goesWith.length - group.length
    };
  }

  function placeButton(a) {
    if (a.group) {
      return placeGroup(a);
    }
    var same = a.device === a.to.device && a.profile === a.to.profile;
    var target = same ? { version: "", buttons: a.source, states: [] } : a.target || buttonsOf(a.to);
    var chosen = typeof a.to.page === "number";
    var page = chosen ? a.to.page : 1;
    var free = chosen ? a.to.position : 0;
    var taken = function () {
      return target.buttons.some(function (b) { return b.page === page && b.position === free; });
    };
    if (chosen && taken()) {
      return filled("placeButton.taken", { error: "Could not " + a.mode + " the button. That spot already has a button." });
    }
    while (taken()) {
      free += 1;
    }
    var button = a.source.filter(function (b) {
      return b.page === a.page && b.position === a.position;
    })[0];
    var here = arrived(button, a.to.device, page, free, target.states, same);
    var placed = here.button;
    var light = here.light;
    var isCut = here.isCut;
    if (!placed.steps.length && !placed.state && !placed.plugin) {
      return filled("placeButton.taken", { error: "Could not " + a.mode + " the button. Add at least one step first." });
    }
    var list = target.buttons.concat([placed]);
    return filled("placeButton", {
      source: same ? list : a.mode === "move" ? without(a.source, button) : a.source,
      target: list, file: target.file || "", version: target.version, states: target.states, lightDropped: light, titleCut: isCut, page: page, position: free
    });
  }

  function drawn(b, w, h, times) {
    var c = document.createElement("canvas");
    c.width = w * (times || 1);
    c.height = h * (times || 1);
    var g = c.getContext("2d");
    g.scale(times || 1, times || 1);
    g.fillStyle = "#0b0f1c";
    g.fillRect(0, 0, w, h);
    g.strokeStyle = g.fillStyle = b.color || "#e8edf7";
    g.lineWidth = 4;
    g.beginPath();
    g.arc(w / 2, h * 0.4, w * 0.2, 0, Math.PI * 2);
    g.stroke();
    g.textAlign = "center";
    var lines = String(b.hideTitle ? "" : b.title || "").toUpperCase().split("\n");
    if (lines.length > 1 && lines[0] && lines[1]) {
      g.font = "600 " + Math.round(w * 0.1) + "px 'Barlow Condensed', sans-serif";
      g.fillText(lines.shift(), w / 2, h * 0.74);
    }
    g.font = "600 " + Math.round(w * 0.15) + "px 'Barlow Condensed', sans-serif";
    g.fillText(lines.join(""), w / 2, h * 0.86);
    return c.toDataURL("image/png");
  }

  function isTooLong(b) {
    if (b.hideTitle) {
      return false;
    }
    var values = file("plugins.values").values;
    var now = Object.prototype.hasOwnProperty.call(values, b.pluginValue) ? values[b.pluginValue] : { text: "-" };
    var value = now.text || "";
    var says = b.picture || b.plugin && now.picture ? "" : b.plugin ? String(b.pluginText).split("{value}").join(value) : String(b.title || "");
    return says.split("\n").some(function (line) {
      return line.length > MOST_LETTERS;
    });
  }

  function plugins(a) {
    if (a && a.icons) {
      return pluginIcons(a.icons);
    }
    return a && a.values ? file("plugins.values") : filled("plugins", { plugins: state.plugins });
  }

  function pluginIcons(a) {
    var out = file("plugins.icons");
    var p = find(state.plugins, "id", a.plugin) || { values: [], actions: [], signals: [] };
    p.values.concat(p.actions, p.signals).forEach(function (e) {
      if (e[a.kind] && a.ids.indexOf(e.id) >= 0) {
        out.icons[e.id] = window.testIcon(e.id);
      }
    });
    return out;
  }

  function iconOfAPlugin(path) {
    var stem = path.replace(/^media\/symbols\/|(-\d+)?\.png$/g, "");
    return state.plugins.map(function (p) {
      return p.values.concat(p.actions, p.signals).filter(function (e) {
        return e.symbol && p.id + "-" + e.id === stem;
      })[0];
    }).filter(Boolean)[0];
  }

  function symbols(a) {
    var out = file("symbols");
    (a && a.used || []).forEach(function (path) {
      var own = find(out.symbols, "id", path.replace(/^media\/symbols\/|(-\d+)?\.png$/g, ""));
      var plugins = iconOfAPlugin(path);
      out.files[path] = own ? own.png : plugins ? window.testIcon(plugins.id) : drawn({}, 64, 64);
      if (own) {
        out.of[path] = own.id;
      }
    });
    return out;
  }

  function useSymbol(a) {
    if (!find(file("symbols").symbols, "id", a.id)) {
      throw new Error("useSymbol: there is no symbol \"" + a.id + "\"");
    }
    return filled("path", { path: "media/symbols/" + a.id + ".png" });
  }

  function setPlugin(a) {
    var p = find(state.plugins, "id", a.id);
    var ask = a.on && !p.asked && !a.files;
    if (!ask) {
      p.on = a.on;
      p.asked = p.asked || a.on;
      p.status = a.on ? "Running" : "Off";
      delete p.off;
      delete p.unseen;
      changedState();
    }
    return filled("setPlugin", ask ? { plugins: state.plugins } : { plugins: state.plugins, question: null });
  }

  function pluginSeen(a) {
    var p = find(state.plugins, "id", a.id);
    if (p.unseen === a.files) {
      delete p.unseen;
      changedState();
    }
    return null;
  }

  function pluginsAre(list) {
    state.plugins = copy(list);
    emit("state", stateNow());
  }

  function setModule(id, changes) {
    Object.assign(find(state.modules, "id", id), changes);
    if (id === "kb7" && typeof changes.on === "boolean") {
      now = situation(changes.on ? "running" : "without KB7");
    }
    state.devices = allDevices.filter(function (d) {
      return find(state.modules, "id", d.id).on;
    });
    changedState();
    return filled("setDevice", { modules: state.modules });
  }

  function inOrder(list, ids) {
    var moved = ids.map(function (id) { return find(list, "id", id); }).filter(Boolean);
    return list.map(function (e) { return ids.indexOf(e.id) < 0 ? e : moved.shift(); });
  }

  function saveOrder(a) {
    if (a.list === "profiles") {
      state.games = inOrder(state.games, a.ids);
    } else {
      state.devices = inOrder(state.devices, a.ids);
      state.modules = inOrder(state.modules, a.ids);
      allDevices = inOrder(allDevices, a.ids);
    }
    changedState();
    return file("ok");
  }

  function rename(a) {
    var m = find(state.modules, "id", a.id);
    var name = String(a.name).trim() || m.product;
    var d = find(allDevices, "id", a.id);
    d.name = name;
    d.renamed = name !== m.product;
    if (!d.renamed) {
      delete d.renamed;
    }
    return setModule(a.id, { name: name, renamed: name !== m.product });
  }

  function saveDisplayPad(a) {
    Object.keys(a).forEach(function (key) {
      state.displaypad[key] = a[key];
    });
    changedState();
    return saved("saveDisplayPad");
  }

  function saveMotherboard(a) {
    a.zones.forEach(function (z) {
      Object.assign(find(state.motherboard.zones, "id", z.id), z);
    });
    changedState();
    return file("saveMotherboard");
  }

  function saveEverest(a) {
    state.everest.profiles[a.profile] = a.lighting;
    changedState();
    return file("saveMotherboard");
  }

  function saveUnitLighting(a) {
    state.units[a.device].profiles[a.profile] = a.lighting;
    changedState();
    return file("saveMotherboard");
  }

  function saveEverestDock(a) {
    state.everest.dockSettings = Object.assign({ saved: true }, a.settings);
    changedState();
    return file("saveMotherboard");
  }

  function serviceOf(a) {
    var names = { g703: "Logitech LampArray Service", displaypad: "BaseCampService", everest: "BaseCampService", motherboard: "RGBFusion.exe" };
    return filled("service", { device: a.device, service: names[a.device], state: services[a.device] || (a.device === "motherboard" ? "none" : file("service").state) });
  }

  function fetchFile() {
    state.devices.forEach(function (d) {
      if (d.missing) {
        Object.assign(d, { missing: "", failed: false, connected: true });
      }
    });
    changedState();
    return file("ok");
  }

  function done() {
    return file("ok");
  }

  function nothing() {
    return null;
  }

  var ANSWERS = {
    alive: nothing,
    changeFolder: done,
    changeLogFolder: function (a) {
      settings.logPath = a.dir + "\\commander.log";
      return settings;
    },
    checkPluginUpdates: updateList,
    updatePlugin: updateList,
    installPlugin: updateList,
    removePlugin: updateList,
    restorePlugin: updateList,
    pluginIcons: updateList,
    checkUpdate: function () { return file("update"); },
    checkDeviceUpdate: function () { return { firmware: "1.41" }; },
    hideDeviceUpdate: function () { return { firmware: deviceUpdate.firmware }; },
    defaults: function () { return file("defaults"); },
    deleteGameProfile: function (a) { return deleteGame(find(state.games, "id", a.id), a.files); },
    deviceLight: lightOf,
    deviceProfile: buttonsOf,
    duplicateGameProfile: function (a) { return duplicateGame(a.id); },
    factoryReset: done,
    fetchFile: fetchFile,
    fitTitle: function (a) { return filled("fitTitle", { title: a.title, titleSize: a.titleSize || "" }); },
    folderInfo: function (a) { return filled("folderInfo", { dir: a.dir }); },
    gameProfile: function (a) { return gameProfile(a.id); },
    importFont: function () { return filled("path", { path: "media/fonts/example.ttf" }); },
    importPicture: function (a) { return filled("path", { path: a.plugin ? "media/symbols/" + a.plugin + "-" + a.id + ".png" : "media/pictures/example.png" }); },
    installUpdate: function () { return file("update"); },
    keepAsIs: done,
    keptGameProfiles: function () {
      return filled("keptGameProfiles", {
        profiles: kept.map(function (k) {
          return { id: k.id, name: k.name };
        })
      });
    },
    lightFrames: function (a) {
      var out = file("lightFrames");
      return filled("lightFrames", { simple: a.simple || out.simple, light: a.light || out.light });
    },
    lightingInfo: function () { return file("lightingInfo"); },
    loadGameProfile: function (a) { return loadKept(a.id); },
    mixer: function () { return file("mixer"); },
    mouse: function () { return mouse; },
    newProfile: addProfile,
    openFolder: nothing,
    openHelp: nothing,
    openLog: nothing,
    openProject: nothing,
    placeButton: placeButton,
    pluginSeen: pluginSeen,
    plugins: plugins,
    putProfilesBack: done,
    renameDevice: rename,
    renderButton: function (a) {
      var times = a.large ? 4 : 1;
      var out = { png: a.device === "displaypad" ? drawn(a.button, 102, 102, times) : drawn(a.button, 142, 148, times) };
      if (a.large && isTooLong(a.button)) {
        out.cut = true;
      }
      if (a.large && a.device === "displaypad" && !a.button.picture) {
        out.text = typeof a.button.titleX === "number" ? { x: a.button.titleX, y: a.button.titleY } : { x: 0.5, y: a.button.symbol ? 0.78 : 0.5 };
      }
      return out;
    },
    renderLockPicture: function () { return filled("renderLockPicture", { png: drawn({ title: "Lock" }, 800, 240) }); },
    restoreDefaults: done,
    restoreMouseDefaults: function () { return filled("restoreMouseDefaults", { mouse: mouse }); },
    runningPrograms: function () { return file("runningPrograms"); },
    saveBegin: done,
    saveDefaultsAgain: done,
    saveDeviceLight: saveLight,
    saveDeviceProfile: saveButtons,
    saveDeviceProfiles: function (a) {
      return filled("saveDeviceProfiles", {
        versions: a.sides.map(function (side) {
          return saveButtons(side).version;
        })
      });
    },
    saveDisplayPad: saveDisplayPad,
    saveEnd: done,
    saveEverest: saveEverest,
    saveEverestDock: saveEverestDock,
    saveGameProfile: saveGameProfile,
    saveMotherboard: saveMotherboard,
    saveMouse: function (a) {
      Object.assign(mouse.profile, a.profile);
      return filled("saveMouse", { mouse: mouse });
    },
    saveOrder: saveOrder,
    saveProfilePlaces: moveProfiles,
    saveScreen: function (a) {
      state.kb7.screenOffAfter = a.minutes;
      state.keyboard.screenOff = a.minutes;
      changedState();
      return saved();
    },
    saveUnitLighting: saveUnitLighting,
    saveSettings: function (a) {
      settings = Object.assign({}, settings, a);
      deviceChosen = deviceChosen || a.checkDeviceUpdates !== undefined;
      if (!deviceChosen) {
        settings.checkDeviceUpdates = settings.checkUpdates;
      }
      return settings;
    },
    saveToKB7: done,
    service: serviceOf,
    serviceHelp: nothing,
    setDefaultProfile: function (a) { return makeDefault(a.id); },
    setDevice: function (a) { return setModule(a.id, { on: a.on }); },
    setPlugin: setPlugin,
    settings: function () { return settings; },
    state: stateNow,
    switchService: function (a) {
      services[a.device] = a.on ? "running" : "off";
      return filled("switchService", { on: a.on, state: services[a.device] });
    },
    symbols: symbols,
    update: function () { return file("update"); },
    useSymbol: useSymbol,
    __pickFile: function () { return file("path"); },
    __pickFolder: function () { return file("path"); },
    __pickFont: function () { return file("path"); },
    __pickPicture: function () { return file("path"); },
    __pickProgram: function () { return file("path"); }
  };
  var UNANSWERED = ["__theme", "__height", "__unsaved", "__close"];

  function answerTo(m, plan) {
    if (plan.error !== undefined) {
      return { id: m.id, error: plan.error };
    }
    var result;
    try {
      if (!Object.prototype.hasOwnProperty.call(ANSWERS, m.call)) {
        throw new Error("the stand-in does not know the call " + m.call);
      }
      if (NEEDS_FOLDER.indexOf(m.call) >= 0 && stateNow().loadError) {
        return { id: m.id, error: m.call + ": " + stateNow().loadError };
      }
      result = plan.file ? file(plan.file) : ANSWERS[m.call](m.args);
      if (plan.change) {
        result = copy(result);
        merge(result, plan.change);
      }
    } catch (err) {
      console.error(String(err && err.stack || err));
      return { id: m.id, error: String(err) };
    }
    return copy({ id: m.id, result: result });
  }

  function isSilent() {
    return held.concat(plans.alive || []).some(function (one) {
      return one.wait || one.call === "alive" && !one.isExtra;
    });
  }

  function onCall(text) {
    var m = JSON.parse(text);
    setTimeout(function () {
      send(m);
    }, 0);
    calls.push({ call: m.call, args: m.args === undefined ? null : m.args });
    if (UNANSWERED.indexOf(m.call) >= 0) {
      return;
    }
    var plan = (plans[m.call] || []).shift() || {};
    var early = plan.early ? answerTo(m, plan) : null;
    var go = function () {
      var answer = early || answerTo(m, plan);
      if (answer.result && (m.call === "checkDeviceUpdate" || m.call === "hideDeviceUpdate")) {
        deviceUpdate = answer.result;
        changedState();
      }
      send(answer);
    };
    if (isSilent() && (m.call === "alive" && !plan.wait || m.call === "plugins" && m.args && m.args.values)) {
      held.push({ call: "alive", go: go, isExtra: true });
      return;
    }
    if (plan.wait) {
      held.push({ call: m.call, go: go });
      return;
    }
    setTimeout(go, plan.after || ANSWER_MS);
  }

  window.chrome = window.chrome || {};
  window.chrome.webview = {
    postMessage: onCall,
    addEventListener: function (type, fn) {
      if (type === "message") {
        listeners.push(fn);
      }
    }
  };

  window.standIn = {
    calls: calls,
    become: become,
    state: stateNow,
    pluginsAre: pluginsAre,
    batteryIs: batteryIs,
    nameIs: nameIs,
    setPlaces: function (s) {
      state.games = copy(s.games);
      state.profiles = copy(s.profiles);
      state.desktop = copy(s.desktop);
      state.kb7.placesVersion = s.kb7.placesVersion;
      changedState();
    },
    next: function (call, plan) {
      (plans[call] = plans[call] || []).push(plan);
    },
    release: function (call) {
      var waiting = held.filter(function (h) {
        return h.call === call;
      });
      held = held.filter(function (h) {
        return h.call !== call;
      });
      waiting.forEach(function (h) {
        h.go();
      });
      return waiting.filter(function (h) {
        return !h.isExtra;
      }).length;
    },
    pluginUpdates: function (data) {
      state.pluginUpdates = data;
      emit("state", stateNow());
    },
    deviceUpdate: function (n) {
      deviceUpdate = n;
      emit("state", stateNow());
    },
    emit: emit
  };
}());
