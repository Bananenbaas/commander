/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var RUNNING = "Running";
  var OFF = "Off";
  var ICONS_AT_ONCE = 20;
  var SWITCHES = "toggle";

  function listOf(value) {
    return Array.isArray(value) ? value : [];
  }

  function kept(map, key, make) {
    if (!map.has(key)) {
      map.set(key, make());
    }
    return map.get(key);
  }

  function setOf(sets, entry) {
    return kept(kept(sets, entry.group || "", function () {
      return new Map();
    }), entry.set, function () {
      return { choices: new Map(), line: null };
    });
  }

  function iconOf(entry) {
    return entry.symbol ? "symbol" : entry.picture ? "picture" : "";
  }

  function lineOf(plugin, entry, name) {
    return {
      plugin: plugin.id, source: plugin.name || plugin.id, group: entry.group || "", id: entry.id, name: name,
      example: listOf(entry.example), icon: iconOf(entry), confirm: !!entry.confirm, choices: []
    };
  }

  function choiceOf(entry) {
    return { id: entry.id, name: entry.name, choice: entry.choice, relative: !!entry.relative, icon: iconOf(entry), confirm: !!entry.confirm };
  }

  function groupsOf(plugin, entries) {
    var sets = new Map();
    var groups = new Map([["", []]]);
    entries.forEach(function (entry) {
      if (entry.set && entry.choice) {
        kept(setOf(sets, entry).choices, entry.choice, function () {
          return entry;
        });
      }
    });
    entries.forEach(function (entry) {
      var lines = kept(groups, entry.group || "", function () {
        return [];
      });
      var set = entry.set && entry.choice ? setOf(sets, entry) : null;
      if (!set || set.choices.size < 2 || set.choices.get(entry.choice) !== entry) {
        lines.push(lineOf(plugin, entry, entry.name));
        return;
      }
      if (!set.line) {
        set.line = lineOf(plugin, entry, entry.set);
        lines.push(set.line);
      }
      set.line.choices.push(choiceOf(entry));
      set.line.confirm = set.line.confirm || !!entry.confirm;
    });
    return Array.from(groups, function (group) {
      return { name: group[0], lines: group[1] };
    }).filter(function (group) {
      return group.lines.length > 0;
    });
  }

  function isRunning(plugin) {
    return !!plugin.on && plugin.status === RUNNING;
  }

  function whyOff(plugin) {
    var hasStopped = !!plugin.on && !isRunning(plugin) && !String(plugin.status).startsWith(OFF);
    return plugin.off || (hasStopped ? "stopped" : "");
  }

  function entryOf(plugins, id) {
    return listOf(plugins).filter(function (plugin) {
      return plugin.id === id;
    })[0] || null;
  }

  function find(plugins, what, id, line) {
    var plugin = entryOf(plugins, id);
    var out = { plugin: plugin, name: plugin && plugin.name || id, running: !!plugin && isRunning(plugin), why: plugin ? whyOff(plugin) : "", line: null, choice: null };
    [].concat.apply([], plugin ? groupsOf(plugin, listOf(plugin[what])).map(function (group) {
      return group.lines;
    }) : []).some(function (one) {
      var choice = one.choices.filter(function (c) {
        return c.id === line;
      })[0] || null;
      if (choice || one.id === line) {
        out.line = one;
        out.choice = choice;
      }
      return !!out.line;
    });
    return out;
  }

  function nameOf(plugins, what, id, line) {
    var found = find(plugins, what, id, line);
    return (found.choice || found.line || { name: line }).name;
  }

  function isSwitch(choice) {
    return choice.choice.toLowerCase() === SWITCHES;
  }

  function titleOf(found) {
    var line = found.line;
    return !line ? "" : line.name + (found.choice && !isSwitch(found.choice) ? "\n" + found.choice.choice : "");
  }

  function alone(entry) {
    return Object.assign({}, entry, { set: "", choice: "" });
  }

  function together(plugin, canShow, valuesOnly) {
    var out = canShow ? groupsOf(plugin, listOf(plugin.values).map(alone)) : [];
    out.forEach(function (group) {
      group.lines.forEach(function (line) {
        Object.assign(line, { shows: true, does: null });
      });
    });
    if (valuesOnly) {
      return out;
    }
    groupsOf(plugin, listOf(plugin.actions)).forEach(function (group) {
      var there = out.filter(function (one) {
        return one.name === group.name;
      })[0];
      if (!there) {
        there = { name: group.name, lines: [] };
        out[group.name ? "push" : "unshift"](there);
      }
      group.lines.forEach(function (does) {
        var same = there.lines.filter(function (line) {
          return line.shows && !line.does && line.name === does.name;
        })[0];
        if (same) {
          Object.assign(same, { does: does, choices: does.choices, confirm: does.confirm });
        } else {
          there.lines.push(Object.assign({}, does, { shows: false, does: does }));
        }
      });
    });
    return out;
  }

  function pressOf(line) {
    if (!line.does || !line.does.choices.length) {
      return line.does;
    }
    return line.does.choices.filter(isSwitch)[0] || line.does.choices.filter(function (choice) {
      return choice.choice.toLowerCase().startsWith(SWITCHES + " ");
    })[0] || null;
  }

  function pressOfValue(plugins, plugin, id) {
    var line = findChosen(plugins, { plugin: plugin, id: id, action: "" }).line;
    return line ? pressOf(line) : null;
  }

  function doesIt(line, action) {
    return !!line.does && !!action && (line.does.id === action || line.does.choices.some(function (one) {
      return one.id === action;
    }));
  }

  function isIt(line, chosen) {
    return line.plugin === chosen.plugin && (chosen.id ? line.shows && line.id === chosen.id : doesIt(line, chosen.action));
  }

  function findChosen(plugins, chosen) {
    var plugin = entryOf(plugins, chosen.plugin);
    var lines = plugin ? together(plugin, !!chosen.id).map(function (group) {
      return group.lines;
    }) : [];
    return {
      plugin: plugin, name: plugin && plugin.name || chosen.plugin, running: !!plugin && isRunning(plugin), why: plugin ? whyOff(plugin) : "", choice: null,
      line: [].concat.apply([], lines).filter(function (line) {
        return isIt(line, chosen);
      })[0] || null
    };
  }
  function iconFor(line, choice) {
    var from = [choice, line].filter(function (one) {
      return !!one && one.icon === "symbol";
    })[0];
    return { plugin: line.plugin, source: line.source, of: line.plugin + "/" + (choice || line).id, id: from ? from.id : "" };
  }

  function sets(plugins, what, canShow, valuesOnly) {
    return listOf(plugins).map(function (plugin) {
      return {
        plugin: plugin.id, name: plugin.name || plugin.id, running: isRunning(plugin), why: whyOff(plugin),
        groups: what === "all" ? together(plugin, canShow, valuesOnly) : groupsOf(plugin, listOf(plugin[what]))
      };
    }).filter(function (set) {
      return set.groups.length > 0 || !set.running;
    });
  }

  function answers(ctx, changed, tell) {
    var values = new Map();
    var waits = new Set();
    var icons = new Map();
    var over = false;
    var words = window.CommanderButtonWords.menu;

    function ask(args, kind, plugin, notRead, done) {
      function answered(answer, failure) {
        if (!over) {
          done(answer || {});
          tell(kind + " " + plugin.id, failure ? ctx.api.plainError(notRead(plugin.name), failure) : "");
          changed();
        }
      }
      ctx.api.call("plugins", args).then(function (res) {
        answered(res, null);
      }, function (err) {
        answered(null, err);
      });
    }

    return {
      has: function (plugin) {
        return values.has(plugin);
      },
      value: function (line) {
        var of = values.get(line.plugin);
        return of && Object.prototype.hasOwnProperty.call(of, line.id) ? of[line.id] : null;
      },
      icon: function (line) {
        return icons.get(line.plugin + ":" + line.id) || "";
      },
      askValues: function (sets) {
        sets.forEach(function (set) {
          if (!set.running || !set.groups.length || waits.has(set.plugin)) {
            return;
          }
          waits.add(set.plugin);
          ask({ values: set.plugin }, "values", { id: set.plugin, name: set.name }, words.valuesNotRead, function (res) {
            waits.delete(set.plugin);
            values.set(set.plugin, res.values || {});
          });
        });
      },
      askIcons: function (lines) {
        var by = new Map();
        lines.forEach(function (line) {
          var key = line.plugin + ":" + line.id;
          if (!line.icon || icons.has(key)) {
            return;
          }
          icons.set(key, "");
          var kind = line.plugin + ":" + line.icon;
          by.set(kind, (by.get(kind) || []).concat(line));
        });
        by.forEach(function (all) {
          for (var i = 0; i < all.length; i += ICONS_AT_ONCE) {
            var some = all.slice(i, i + ICONS_AT_ONCE);
            var ids = some.map(function (line) {
              return line.id;
            });
            ask({ icons: { plugin: some[0].plugin, kind: some[0].icon, ids: ids } }, "icons", { id: some[0].plugin, name: some[0].source }, words.iconsNotRead, function (res) {
              Object.keys(res.icons || {}).forEach(function (id) {
                icons.set(all[0].plugin + ":" + id, res.icons[id]);
              });
            });
          }
        });
      },
      end: function () {
        over = true;
      }
    };
  }

  window.CommanderOffers = {
    sets: sets, answers: answers, find: find, findChosen: findChosen, nameOf: nameOf, titleOf: titleOf, pressOf: pressOf, pressOfValue: pressOfValue, isIt: isIt, iconOf: iconFor
  };
})();
