/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var str = o.str;
    var deviceName = o.deviceName;
    var last = null;

    function state() {
      return last;
    }

    function takeState(next) {
      last = next;
    }

    function profiles() {
      var list = state() && Array.isArray(state().profiles) ? state().profiles : [];
      return list.slice().sort(function (a, b) {
        return a.number - b.number;
      });
    }

    function games() {
      return state() && Array.isArray(state().games) ? state().games : [];
    }

    function keyboard() {
      return (state() && state().keyboard) || { connected: false, profile: -1 };
    }

    function device(id) {
      var list = state() && Array.isArray(state().devices) ? state().devices : [];
      for (var i = 0; i < list.length; i++) {
        if (list[i] && list[i].id === id) {
          return list[i];
        }
      }
      return null;
    }

    function listed(id) {
      var d = device(id);
      return !!d && (!!d.known || !!d.connected);
    }

    function refusedLines(id) {
      var d = device(id);
      return d && !d.held && Array.isArray(d.refused) ? d.refused : [];
    }

    function unanswered(id) {
      return refusedLines(id).length > 0 && device(id).unanswered === true;
    }

    function moduleOf(id) {
      var list = state() && Array.isArray(state().modules) ? state().modules : [];
      for (var i = 0; i < list.length; i++) {
        if (list[i] && list[i].id === id) {
          return list[i];
        }
      }
      return null;
    }

    function shownDevices() {
      var list = state() && Array.isArray(state().devices) ? state().devices : [];
      return list.map(function (d) {
        return str(d && d.id);
      }).filter(function (id) {
        return (id === "kb7" || moduleOf(id)) && listed(id);
      });
    }

    function everyDeviceOff() {
      var list = state() && Array.isArray(state().modules) ? state().modules : [];
      return list.length > 0 && list.every(function (m) {
        return !(m && m.on);
      });
    }

    function activeGameId() {
      var i = activeGame();
      return i >= 0 ? str(games()[i].id) : "desktop";
    }

    function atRest() {
      return !!keyboard().rest;
    }

    function mark() {
      var kb = keyboard();
      return {
        phase: str(state() && state().phase),
        changed: !!kb.changed,
        rest: !!kb.rest,
        error: str(state() && state().error)
      };
    }

    function moved(m) {
      var now = mark();
      return now.phase === "applying" ||
        (now.phase === "resting" && m.phase !== "resting") ||
        now.changed !== m.changed ||
        now.rest !== m.rest ||
        (now.error !== "" && now.error !== m.error);
    }

    function profileLabel(n) {
      var list = profiles();
      for (var i = 0; i < list.length; i++) {
        if (list[i].number === n && str(list[i].name)) {
          return list[i].name;
        }
      }
      return "Profile " + (n + 1);
    }

    function gameName(g) {
      return str(g.name) || str(g.program) || "Game profile";
    }

    function deviceProfiles() {
      var desk = (state() || {}).desktop || {};
      return [{ id: "desktop", name: str(desk.name) || "Desktop" }].concat(games().map(function (g) {
        return { id: str(g.id), name: gameName(g) };
      }));
    }

    function buttonTargets() {
      var onKB7 = str((state() || {}).loadError) ? [] : profiles().map(function (p) {
        return { id: p.number, name: profileLabel(p.number) };
      });
      return shownDevices().filter(function (id) {
        return id === "kb7" ? onKB7.length > 0 : moduleOf(id).buttons;
      }).map(function (id) {
        return { id: id, name: deviceName(id), profiles: id === "kb7" ? onKB7 : deviceProfiles() };
      });
    }

    function follower() {
      var a = state() && state().activeGame;
      return a && typeof a === "object" ? a : null;
    }

    function gameProfileNames() {
      var st = state() || {};
      var desk = st.desktop || {};
      var names = [str(desk.name) || "Desktop"];
      games().forEach(function (g) {
        if (str(g.name)) {
          names.push(str(g.name));
        }
      });
      return names;
    }

    function activeGame() {
      var f = follower();
      var name = f ? str(f.name) : "";
      if (!name) {
        return -1;
      }
      var list = games();
      for (var i = 0; i < list.length; i++) {
        if (str(list[i].name) === name) {
          return i;
        }
      }
      return -1;
    }

    function plugins() {
      var list = state() && Array.isArray(state().plugins) ? state().plugins : [];
      return list.filter(function (p) {
        return p && typeof p === "object" && str(p.id);
      });
    }

    function progress() {
      var st = state();
      var p = st && st.phase === "applying" ? st.progress : null;
      return p && typeof p === "object" && str(p.text) ? p : null;
    }

    function withoutProgress(st) {
      var rest = {};
      Object.keys(st).forEach(function (k) {
        if (k !== "progress" && k !== "status") {
          rest[k] = st[k];
        }
      });
      return JSON.stringify(rest, function (k, v) {
        return k === "battery" ? undefined : v;
      });
    }

    function reloading() {
      return !!state() && state().reloading === true;
    }

    function working() {
      return !!state() && state().phase === "applying";
    }

    function takeModules(modules) {
      if (state()) {
        state().modules = modules;
      }
    }

    function takePlugins(list) {
      state().plugins = Array.isArray(list) ? list : [];
    }

    function takePluginUpdates(updates) {
      state().pluginUpdates = updates;
    }

    function takeDeviceUpdate(from, id, update) {
      from[id].update = update;
    }

    function takeOrder(from, part, items) {
      from[part] = items;
    }

    function takePlaces(device, changes, version) {
      device.moved(state(), changes, version);
    }

    function partOf(id) {
      var units = (state() || {}).units || {};
      return Object.prototype.hasOwnProperty.call(units, id) ? units[id] : (state() || {})[id] || {};
    }

    function onlyReads(id) {
      return partOf(id).readOnly === true;
    }

    function takeZones(id, zones) {
      partOf(id).zones = zones;
    }

    function takeLighting(id, profile, lighting) {
      var profiles = partOf(id).profiles;
      if (profiles) {
        profiles[profile] = lighting;
      }
    }

    function takeDockSettings(id, settings) {
      partOf(id).dockSettings = settings;
    }

    return {
      state: state,
      profiles: profiles,
      games: games,
      keyboard: keyboard,
      device: device,
      listed: listed,
      onlyReads: onlyReads,
      refusedLines: refusedLines,
      unanswered: unanswered,
      moduleOf: moduleOf,
      shownDevices: shownDevices,
      everyDeviceOff: everyDeviceOff,
      activeGameId: activeGameId,
      atRest: atRest,
      mark: mark,
      moved: moved,
      gameName: gameName,
      deviceProfiles: deviceProfiles,
      buttonTargets: buttonTargets,
      follower: follower,
      gameProfileNames: gameProfileNames,
      activeGame: activeGame,
      plugins: plugins,
      progress: progress,
      withoutProgress: withoutProgress,
      reloading: reloading,
      working: working,
      takeState: takeState,
      takeModules: takeModules,
      takePlugins: takePlugins,
      takePluginUpdates: takePluginUpdates,
      takeDeviceUpdate: takeDeviceUpdate,
      takeOrder: takeOrder,
      takePlaces: takePlaces,
      takeZones: takeZones,
      takeLighting: takeLighting,
      takeDockSettings: takeDockSettings
    };
  }

  window.CommanderState = { create: create };
})();
