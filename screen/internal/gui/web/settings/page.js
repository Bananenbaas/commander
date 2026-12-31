/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var SETTINGS_TABS = [
    { id: "general", label: "General" },
    { id: "devices", label: "Devices" },
    { id: "games", label: "Game profiles" },
    { id: "plugins", label: "Plugins" },
    { id: "files", label: "Logging and files" }
  ];

  function create(o) {
    var el = o.el;
    var openTab = "general";
    var switches = window.CommanderSettingsSwitch.create(o);
    var api = Object.assign({}, o, { saveSetting: switches.save, toggle: switches.toggle });
    var generalCards = window.CommanderSettingsGeneral.create(api);
    var deviceCards = window.CommanderSettingsDevices.create(api);
    var switching = window.CommanderSettingsSwitching.create(api);
    var pluginCards = window.CommanderSettingsPlugins.create(api);
    var folderFields = window.CommanderSettingsFolders.create(api);
    var logFields = window.CommanderSettingsLog.create(api);

    function draw() {
      var out = api.head("Settings");
      var s = api.settings();
      if (!s) {
        var p = el("p", "note error", api.settingsError() ? api.plainError("Could not read the settings", api.settingsError()) : "Loading the settings");
        out.push(p);
        return out;
      }

      var general = generalCards.general(s);
      var look = generalCards.theme(s);
      var files = el("section", "section");
      files.appendChild(el("h2", "", "Files"));
      var fc = el("div", "card");
      fc.appendChild(folderFields.folder(s));
      fc.appendChild(folderFields.log(s));
      fc.appendChild(logFields.detail(s));
      fc.appendChild(logFields.limit(s));
      files.appendChild(fc);

      var devices = deviceCards.card();
      var blocks = {
        general: [general, look, generalCards.battery(s)],
        devices: [devices, devices && api.sidebarDevices.section(el, api.toggle)],
        games: [switching.card(s)],
        plugins: pluginCards.cards(),
        files: [files]
      };
      var shown = SETTINGS_TABS.filter(function (t) {
        blocks[t.id] = blocks[t.id].filter(Boolean);
        return blocks[t.id].length > 0;
      });
      if (!shown.some(function (t) {
        return t.id === openTab;
      })) {
        openTab = shown[0].id;
      }
      shown = shown.map(function (t) {
        return { id: t.id, label: t.label, problem: api.requests.problemIn(blocks[t.id]) };
      });
      out.push(api.tabBar("Settings", shown, openTab, function (id) {
        openTab = id;
        api.render();
      }));
      api.attention.pluginsTab(out[out.length - 1]);
      var panel = settingsGrid(blocks[openTab]);
      panel.classList.add("tabpanel");
      panel.id = "tabpanel-Settings";
      panel.setAttribute("role", "tabpanel");
      panel.setAttribute("aria-labelledby", "tab-Settings-" + openTab);
      out.push(panel);
      return out;
    }

    function settingsGrid(cards) {
      var grid = el("div", "sgrid");
      var pair = null;
      cards.forEach(function (c) {
        if (!c.classList.contains("half")) {
          pair = null;
          grid.appendChild(c);
          return;
        }
        if (!pair || pair.children.length === 2) {
          pair = el("div", "spair");
          grid.appendChild(pair);
        }
        pair.appendChild(c);
      });
      return grid;
    }

    function takes(page) {
      return page === "settings";
    }

    // Fetched anew on every visit: the tray menu changes them while the
    // window is open.
    function opening(page) {
      if (!takes(page)) {
        return;
      }
      api.loadSettings();
      // Commander looks for plugins again: a folder added since shows.
      api.requests.run("plugins", "plugins", undefined, function (res) {
        if (res && Array.isArray(res.plugins) && api.state()) {
          api.receivePlugins(res.plugins);
        }
      });
    }

    return {
      takes: takes, opening: opening, draw: draw, drawn: deviceCards.follow,
      tab: function () {
        return openTab;
      },
      open: function (id) {
        openTab = id;
      }
    };
  }

  window.CommanderSettings = { create: create };
})();
