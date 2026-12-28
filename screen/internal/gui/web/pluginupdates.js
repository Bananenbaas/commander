/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var pending = "";
  var failure = null;
  var check = "checkPluginUpdates";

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
    if (v) {
      words += words.endsWith(".") ? " Version " + v + "." : ", version " + v;
    }
    field.appendChild(el("p", "note", words));
    if (!updates || !updates.checked) {
      return;
    }
    var listed = info ? info.listed : p.listed;
    var line = el("div", "note lkeep");
    var label = (listed ? "On" : "Not on") + " the Commander plugins page";
    var help = window.CommanderTips.help({
      key: "pluginListing:" + p.id, name: label,
      text: listed ? "We looked at this plugin, and we approve each new version before Commander offers it." :
        "Commander can't update this plugin. To update it, replace its files yourself. Commander then asks again whether you trust it."
    });
    var name = el("span", "", label);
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
      return p.info.listed || p.info.previous;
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
    if (pending) {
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
      if (before === data || info && info.busy && info.action === action) {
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
    } else {
      b.disabled = ui.locked;
    }
    return b;
  }

  function error(box, ui, key, message) {
    if (failure && failure.key === key && failure.data === ui.current()) {
      message = failure.text;
    }
    if (message) {
      var line = ui.el("p", "note error", message);
      line.setAttribute("role", "alert");
      box.appendChild(line);
    }
  }

  function details(box, p, ui) {
    var el = ui.el;
    var n = p.info;
    var prefix = "pluginUpdate:";
    var action = n.action || (n.available ? "update" : "restore");
    var problem = n.error && !n.busy && pending !== prefix + action + ":" + p.id ? n.error : "";

    function add(row, kind, label, working, call, args) {
      var key = prefix + kind + ":" + p.id;
      row.appendChild(control(ui, key, kind === "update", label, working, n.busy && action === kind, function () {
        perform(ui, key, call, args, kind);
      }));
      error(box, ui, key, action === kind ? problem : "");
      if (action === kind) {
        problem = "";
      }
    }

    var title = el("p", "version", installed(p.name, n.installed));
    title.id = "plugin-version-" + p.id;
    box.setAttribute("role", "group");
    box.setAttribute("aria-labelledby", title.id);
    box.appendChild(title);
    if (n.updatedFrom) {
      var from = version(n.updatedFrom);
      box.appendChild(el("p", "note", from ? "Updated from version " + from + "." : "Updated from the previous version."));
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
      box.appendChild(el("p", "note", p.name + " is up to date."));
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
    if (problem) {
      error(box, ui, "", problem);
    }
  }

  function append(out, state, ui) {
    var plugins = ui.plugins();
    var list = entries(state, plugins);
    var data = state.pluginUpdates || {};
    ui.checked = data.checked && !data.checkError && !(failure && failure.key === check && failure.data === ui.current());
    if (!list.length && (!plugins.length || data.checked)) {
      return;
    }
    ui.locked = !!pending || data.checking || list.some(function (p) { return p.info.busy; });
    var card = ui.el("div", "card plugin-updates");
    var button = control(ui, check, false, "Check now", "Checking", data.checking, function () {
      perform(ui, check, check);
    });
    ui.heading(card, "Plugins", button);
    error(card, ui, check, data.checkError);
    list.forEach(function (p) {
      var box = ui.el("div", "plugin-update");
      details(box, p, ui);
      card.appendChild(box);
    });
    out.push(ui.section(card));
  }

  window.CommanderPluginUpdates = { append: append, offers: offers, status: status };
}());
