/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var NO_PLUGINS = "No plugins yet. Get one below, or put a plugin's folder in the plugins folder of your configuration folder.";
  var PLUGIN_CHANGED = "The plugin's files changed since you turned it on.";
  var PLUGIN_QUESTION_MORE = "Commander will run this program with the same access to this PC that you have. Only turn on plugins you trust.";

  function pluginQuestion(name) {
    return "Turn on the plugin \"" + name + "\"?";
  }

  function create(api) {
    var el = api.el;
    var str = api.str;
    var call = api.call;
    var render = api.render;
    var requests = api.requests;
    var run = requests.run;
    var button = requests.button;
    var noteLine = requests.noteLine;
    var setNote = requests.setNote;
    var plugins = api.plugins;
    var receivePlugins = api.receivePlugins;
    var pluginAskDlg = null;
    var pluginAskKey = "";
    var pluginAsks = [];

    function askPlugin(id, question) {
      if (pluginAskDlg && pluginAskDlg.isOpen()) {
        pluginAsks.push({ id: id, question: question });
        return;
      }
      var back = document.querySelector('[data-key="plugin:' + id + '"]');
      if (!back) {
        return;
      }
      var name = id;
      plugins().forEach(function (p) {
        if (p.id === id) {
          name = str(p.name) || id;
        }
      });
      if (!pluginAskDlg) {
        pluginAskDlg = api.askDialog(el);
        pluginAskDlg.node.addEventListener("close", function () {
          var key = pluginAskKey;
          pluginAskKey = "";
          var now = key ? document.querySelector('[data-key="' + key.replace(/["\\]/g, "") + '"]') : null;
          if (now && document.activeElement !== now) {
            now.focus();
          }
          while (pluginAsks.length > 0 && !pluginAskDlg.isOpen()) {
            var next = pluginAsks.shift();
            askPlugin(next.id, next.question);
          }
        });
      }
      pluginAskKey = str(back.getAttribute("data-key"));
      pluginAskDlg.open(pluginQuestion(name), "Turn on", back, function () {
        setPlugin(id, true, str(question.files));
      }, [question.changed === true ? PLUGIN_CHANGED : "", PLUGIN_QUESTION_MORE]);
    }

    function setPlugin(id, on, files) {
      var key = "plugin:" + id;
      requests.setLead(key, on ? "Could not turn on the plugin" : "Could not turn off the plugin");
      run(key, "setPlugin", { id: id, on: on, files: files }, function (res) {
        if (res && Array.isArray(res.plugins) && api.state()) {
          receivePlugins(res.plugins);
        }
        if (res && res.question) {
          askPlugin(id, res.question);
        }
      });
    }

    function pluginControls() {
      return {
        el: el, button: button, call: call, render: render, ask: api.askDialog,
        noteLine: noteLine, setNote: setNote, notes: requests.notes,
        locked: api.pluginUpdates.locked(api.state().pluginUpdates || {}),
        holding: !!(api.state().pluginUpdates || {}).holding,
        current: function () { return api.state().pluginUpdates; },
        receive: function (result) {
          api.state().pluginUpdates = result;
          if (Array.isArray(result.installed)) {
            receivePlugins(result.installed);
          }
        }
      };
    }

    function pluginsSection() {
      var ui = pluginControls();
      var sec = el("section", "section cols");
      sec.appendChild(el("h2", "", "Plugins"));
      var card = el("div", "card");
      var list = plugins();
      if (list.length === 0) {
        card.appendChild(el("p", "note", NO_PLUGINS));
      }
      list.forEach(function (p) {
        var key = "plugin:" + p.id;
        var name = str(p.name) || p.id;
        var f = el("div", "field plugin");
        f.setAttribute("role", "group");
        f.setAttribute("aria-label", name);
        var row = el("div", "row");
        var sw = el("button", "toggle");
        sw.type = "button";
        sw.setAttribute("role", "switch");
        sw.setAttribute("data-key", key);
        sw.setAttribute("aria-checked", p.on ? "true" : "false");
        sw.setAttribute("aria-label", name);
        if (requests.isBusy(key)) {
          sw.setAttribute("aria-busy", "true");
        }
        if (p.unfinished || requests.isBusy(key) || ui.holding) {
          sw.setAttribute("aria-disabled", "true");
        }
        var track = el("span", "track");
        track.appendChild(el("span", "knob"));
        sw.appendChild(track);
        sw.appendChild(el("span", "", p.on ? "On" : "Off"));
        sw.addEventListener("click", function () {
          if (p.unfinished || requests.isBusy(key) || ui.holding) {
            return;
          }
          setPlugin(p.id, !p.on, "");
        });
        var pname = el("span", "plugin-name", name);
        pname.title = name;
        row.appendChild(pname);
        row.appendChild(sw);
        f.appendChild(row);
        api.pluginUpdates.status(f, p, api.state().pluginUpdates, el);
        if (str(p.log)) {
          f.appendChild(el("p", "note muted plugin-log", p.log));
        }
        f.appendChild(noteLine(key));
        api.pluginUpdates.remove(f, p, ui);
        card.appendChild(f);
      });
      sec.appendChild(card);
      sec.appendChild(noteLine("plugins"));
      return sec;
    }

    return {
      cards: function () {
        return [pluginsSection(), api.pluginUpdates.get(pluginControls())];
      }
    };
  }

  window.CommanderSettingsPlugins = { create: create };
})();
