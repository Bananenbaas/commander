/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var pending = "";
  var failure = null;
  var check = "checkPluginUpdates";
  var removeDialog = null;
  var removeKey = "";
  var getCheckError = "Could not check for plugins. Try again later.";
  var notChecked = "Select Check now to look for a newer version.";
  var wentBack = "You went back from {version} to this one.";
  var LISTINGS = {
    ours: {
      label: "On the Commander plugins page",
      help: "We looked at this plugin, and we approve each new version before Commander offers it."
    },
    other: {
      label: "Not installed by Commander",
      help: "This plugin has the same name as one on the Commander plugins page, but Commander didn't install its files. They may not be the ones we looked at."
    },
    unlisted: {
      label: "Not on the Commander plugins page",
      help: "Commander can't update this plugin. To update it, replace its files yourself. Commander then asks again whether you trust it."
    }
  };

  function version(v) {
    return v && v !== "unknown" ? v.replace(/^v/, "") : "";
  }

  function installed(name, v) {
    return version(v) ? name + " " + version(v) : name;
  }

  function status(field, p, updates, el) {
    var info = updates && updates.plugins && updates.plugins[p.id];
    var v = version(info ? info.installed : p.installed);
    var words = p.status || "";
    if (info && info.fresh && !p.on) {
      words = "Installed, version " + v + ". Turn it on to use it.";
    } else if (v) {
      words += words.endsWith(".") ? " Version " + v + "." : ", version " + v;
    }
    field.appendChild(el("p", "note", words));
    if (!updates || !updates.checked) {
      return;
    }
    var listing = LISTINGS[(info ? info.listed : p.listed) ? info && info.files : "unlisted"];
    if (!listing) {
      return;
    }
    var line = el("div", "note lkeep");
    var help = window.CommanderTips.help({ key: "pluginListing:" + p.id, name: listing.label, text: listing.help });
    var name = el("span", "", listing.label);
    name.setAttribute("aria-describedby", help.id);
    line.appendChild(name);
    line.appendChild(help.node);
    field.appendChild(line);
  }

  function entries(state, plugins) {
    var data = state.pluginUpdates || {};
    return plugins.map(function (p) {
      var info = data.plugins && data.plugins[p.id];
      return { id: p.id, name: p.name || p.id, info: info || p };
    }).filter(function (p) {
      return p.info.listed || p.info.previous || p.info.wentBack;
    }).sort(function (a, b) {
      return a.name.localeCompare(b.name);
    });
  }

  function offers(state, plugins) {
    return entries(state || {}, plugins).filter(function (p) {
      return p.info.available;
    }).map(function (p) {
      return installed(p.name, p.info.available);
    });
  }

  function perform(ui, key, call, args, action) {
    if (pending || ui.locked) {
      return;
    }
    pending = key;
    failure = null;
    var before = ui.current();
    ui.render();
    ui.call(call, args).then(function (result) {
      if (before === ui.current() && result && result.plugins) {
        ui.receive(result);
      }
    }, function (err) {
      var data = ui.current();
      var info = args && data && data.plugins && data.plugins[args.id];
      if (action === "install") {
        info = data && (data.available || []).find(function (p) { return p.id === args.id; });
      }
      if (before === data || key === check && data && data.checking || info && info.busy && (action === "install" || info.action === action)) {
        failure = { key: key, data: data, text: args ? err.message : "Could not check for plugin updates. Try again later." };
      }
    }).then(function () {
      pending = "";
      ui.render();
    });
  }

  function control(ui, key, primary, label, working, active, click) {
    var busy = pending === key || active;
    var b = ui.button(key, primary ? "btn primary" : "bsmall", busy ? working : label, working, function () {
      if (!busy && !ui.locked) {
        click();
      }
    });
    if (busy) {
      b.setAttribute("aria-busy", "true");
      b.setAttribute("aria-disabled", "true");
    } else if (ui.locked && pending.startsWith("removePlugin:") && (key === check || key.startsWith("removePlugin:"))) {
      b.setAttribute("aria-disabled", "true");
    } else {
      b.disabled = !!ui.locked;
    }
    return b;
  }

  function error(box, ui, key, message) {
    if (failure && failure.key === key && failure.data === ui.current()) {
      message = failure.text;
    }
    if (key === check && ui.get && message) {
      message = getCheckError;
    }
    var name = (ui.get ? "get:" : "") + "pluginError:" + key;
    if (message) {
      ui.setNote(name, message, true);
    } else {
      delete ui.notes[name];
    }
    box.appendChild(ui.noteLine(name));
    return !!message;
  }

  function details(box, p, ui) {
    var el = ui.el;
    var n = p.info;
    var prefix = "pluginUpdate:";
    var action = n.action || (n.available ? "update" : "restore");
    var problem = action !== "remove" && n.error && !n.busy && pending !== prefix + action + ":" + p.id ? n.error : "";

    function add(row, kind, label, working, call, args) {
      var key = prefix + kind + ":" + p.id;
      row.appendChild(control(ui, key, kind === "update", label, working, n.busy && action === kind, function () {
        perform(ui, key, call, args, kind);
      }));
      error(row.classList.contains("row") ? box : row, ui, key, action === kind ? problem : "");
      if (action === kind) {
        problem = "";
      }
    }

    var title = el("p", "version", installed(p.name, n.installed));
    title.id = "plugin-version-" + p.id;
    title.tabIndex = -1;
    title.setAttribute("data-key", prefix + "title:" + p.id);
    box.setAttribute("role", "group");
    box.setAttribute("aria-labelledby", title.id);
    box.appendChild(title);
    if (n.updatedFrom) {
      var from = version(n.updatedFrom);
      from = from ? "version " + from : "the previous version";
      box.appendChild(el("p", "note", n.wentBack ? wentBack.replace("{version}", from) : "Updated from " + from + "."));
    }
    if (n.needsCommander) {
      box.appendChild(el("p", "note", "A newer version needs a newer Commander. Update Commander first."));
    }
    if (n.available) {
      box.appendChild(el("p", "release", installed(p.name, n.available) + " is available"));
      var list = el("ul");
      (n.changes || []).forEach(function (line) {
        list.appendChild(el("li", "", line));
      });
      if (list.firstChild) {
        box.appendChild(list);
      }
      add(box, "update", "Update", "Updating", "updatePlugin", { id: p.id, version: n.available });
    } else if (ui.checked && !n.needsCommander && !n.updatedFrom && n.listed) {
      box.appendChild(el("p", "note", version(n.installed) ? p.name + " is up to date." :
        "There are no new updates for " + p.name + "."));
    }
    if (n.newIcons) {
      box.appendChild(el("p", "icons", "This version has new icons. Use them on your buttons?"));
      var row = el("div", "row");
      box.appendChild(row);
      add(row, "use", "Use new icons", "Using", "pluginIcons", { id: p.id, use: true });
      add(row, "keep", "Keep my icons", "Keeping", "pluginIcons", { id: p.id, use: false });
    }
    if (n.previous) {
      var back = version(n.previous);
      var restore = el("div", "restore");
      box.appendChild(restore);
      add(restore, "restore", back ? "Go back to version " + back : "Go back to the previous version", "Going back", "restorePlugin", { id: p.id });
    }
    error(box, ui, "other:" + p.id, problem);
  }

  function locked(data) {
    var byID = data.plugins || {};
    return !!pending || data.checking || Object.keys(byID).some(function (id) {
      return byID[id].busy;
    }) || (data.available || []).some(function (p) { return p.busy; });
  }

  function remove(field, p, ui) {
    var data = ui.current() || {};
    var info = data.plugins && data.plugins[p.id] || p;
    var key = "removePlugin:" + p.id;
    var busy = info.busy && info.action === "remove";
    var b = control(ui, key, false, "Remove", "Removing", busy, function () {
      if (!removeDialog) {
        removeDialog = ui.ask(ui.el);
        removeDialog.node.addEventListener("close", function () {
          var back = document.querySelector('[data-key="' + removeKey + '"]');
          if (back && document.activeElement === document.body) {
            back.focus();
          }
        });
      }
      removeKey = key;
      var first = info.listed ? "Your buttons stay, but they do nothing until you install it again." :
        "Your buttons stay, but they do nothing until you put it back.";
      removeDialog.open("Remove " + (p.name || p.id) + "?", "Remove", b, function () {
        var back = document.querySelector('[data-key="' + key + '"]');
        if (back) {
          back.focus();
          perform(ui, key, "removePlugin", { id: p.id }, "remove");
        }
      }, [first, "Commander keeps the plugin's own data."]);
    });
    b.classList.add("danger");
    field.appendChild(b);
    error(field, ui, key, !busy && pending !== key && info.action === "remove" ? info.error : "");
  }

  function availableTile(ui, p) {
    var el = ui.el;
    var tile = el("div", "field plugin");
    var name = el("span", "plugin-name", p.name || p.id);
    name.id = "available-" + p.id;
    tile.setAttribute("role", "group");
    tile.setAttribute("aria-labelledby", name.id);
    tile.appendChild(name);
    if (p.description) {
      tile.appendChild(el("p", "note", p.description));
    }
    var key = "installPlugin:" + p.id;
    if (p.needsCommander) {
      tile.appendChild(el("p", "note", "Needs a newer Commander."));
    } else if (p.version) {
      tile.appendChild(el("p", "note", "Version " + version(p.version)));
      tile.appendChild(control(ui, key, false, "Install", "Installing", p.busy, function () {
        perform(ui, key, "installPlugin", { id: p.id, version: p.version }, "install");
      }));
    }
    error(tile, ui, key, !p.busy && pending !== key ? p.error : "");
    return tile;
  }

  function get(ui) {
    var data = ui.current() || {};
    ui.get = true;
    var section = ui.el("section", "section cols get-plugins");
    var card = ui.el("div", "card");
    var head = ui.el("div", "row update-head");
    head.appendChild(ui.el("h2", "", "Get plugins"));
    head.appendChild(control(ui, check, false, "Check now", "Checking", data.checking, function () {
      perform(ui, check, check);
    }));
    card.appendChild(head);
    var list = data.available || [];
    var failed = error(card, ui, check, !data.checking && pending !== check ? data.checkError : "");
    if (!failed && !list.length) {
      var text = data.checkedNow ? "You have all plugins from the Commander plugins page." :
        "Select Check now to see the plugins on the Commander plugins page.";
      card.insertBefore(ui.el("p", "note", text), card.lastChild);
    }
    list.forEach(function (p) {
      card.appendChild(availableTile(ui, p));
    });
    section.appendChild(card);
    return section;
  }

  function append(out, state, ui) {
    var plugins = ui.plugins();
    var list = entries(state, plugins);
    var data = state.pluginUpdates || {};
    if (!list.length && (!plugins.length || data.checked)) {
      return;
    }
    ui.locked = locked(data);
    var card = ui.el("div", "card plugin-updates");
    var button = control(ui, check, false, "Check now", "Checking", data.checking, function () {
      perform(ui, check, check);
    });
    ui.heading(card, "Plugins", button);
    var failed = error(card, ui, check, data.checkError);
    ui.checked = data.checkedNow && !failed;
    if (!data.checkedNow && !failed && !offers(state, plugins).length) {
      card.appendChild(ui.el("p", "note", notChecked));
    }
    list.forEach(function (p) {
      var box = ui.el("div", "plugin-update");
      details(box, p, ui);
      card.appendChild(box);
    });
    out.push(ui.section(card));
  }

  window.CommanderPluginUpdates = { append: append, offers: offers, status: status, get: get, remove: remove, locked: locked };
}());
