/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var M = window.CommanderMenuParts;
  var Find = window.CommanderOfferSearch;

  function isDangerous(line, choice) {
    return choice ? choice.confirm : line.confirm;
  }

  function actionSays(item) {
    var line = item.line;
    var parts = item.choice ? [item.choice.choice] : line.choices.length ? [line.choices.map(function (one) {
      return one.choice;
    }).join(", ")] : [];
    if (isDangerous(line, item.choice)) {
      parts.push(W.danger.held);
    } else if (!parts.length && item.danger) {
      parts.push(W.danger.rightAway);
    }
    return { text: parts.join(" \u00b7 ") };
  }

  function valueSays(item, value) {
    var line = item.line;
    var now = !item.running || !value ? "" : value.picture ? W.shows.picture : value.text || "";
    function example(list) {
      return { text: (item.running ? W.menu.example + ": " : "") + list.join(", "), soft: true };
    }
    if (item.byExample && !Find.hasIn(line.name + " " + now, item.words)) {
      return example(line.example.filter(function (one) {
        return item.words.some(function (word) {
          return Find.hasIn(one, [word]);
        });
      }));
    }
    if (now) {
      return { text: now };
    }
    return line.example.length && !(item.running && value) ? example(line.example) : { text: W.menu.noValue, soft: true };
  }

  function pressSays(item) {
    var line = item.line;
    if (!line.does) {
      return { text: "" };
    }
    var press = item.choice || window.CommanderOffers.pressOf(line);
    if (!press) {
      return { text: W.menu.toChoose, soft: true };
    }
    return { text: press.confirm ? W.danger.held : press.choice || W.danger.rightAway };
  }

  function captionOf(lines) {
    return lines.some(function (line) { return line.confirm; }) ? W.menu.runs : lines.some(function (line) { return line.choices.length > 0; }) ? W.menu.actions : "";
  }

  function hasExample(lines) {
    return lines.some(function (line) {
      return line.shows && line.example.length > 0;
    });
  }

  function lineItem(line, of) {
    var name = M.build("span", "bfind-name", [M.write(M.build("span", "bfind-cut"), line.name, of.words)]);
    var item = {
      line: line, choice: of.choice, words: of.words || [], byExample: of.byExample, running: of.running, danger: of.danger,
      value: of.columns.value ? M.build("span", "bfind-value" + (of.columns.value === "wraps" ? " wraps" : " bfind-cut")) : null,
      presses: of.columns.presses ? M.build("span", "bfind-value wraps") : null, icon: of.icons ? M.build("span", "bfind-icon") : null, said: null
    };
    if (of.danger) {
      name.prepend(isDangerous(line, of.choice) ? M.sign("warning", "bfind-warning") : M.build("span", "bfind-warning"));
    }
    if (item.icon) {
      name.prepend(item.icon);
    }
    if (of.chosen) {
      name.append(M.sign("check", "bfind-check"));
    }
    item.node = M.option((line.own ? "own:" : "line:" + line.plugin + ":") + line.id, "bfind-line" + (item.value && item.presses ? " three" : ""), [name, item.value, item.presses].filter(Boolean), of.chosen);
    return item;
  }

  function groupItem(set, group, chosen) {
    var danger = group.lines.some(function (line) { return line.confirm; });
    return { node: M.group("group:" + set.plugin + ":" + group.name, group.name, group.lines.length, chosen, danger), open: { of: set.plugin, group: group.name } };
  }

  function stepItem(line) {
    return { node: M.group("own:" + line.id, line.name, null, false, false), line: line, choice: null };
  }

  function plain(list) {
    return list.map(function (line) {
      return { line: line };
    });
  }

  function painter(o, isChosen) {
    var isAll = o.what === "all";
    var several = false;

    function columnsOf(list) {
      var shows = list.some(function (one) { return one.line.shows; });
      return isAll ? { value: shows ? "cut" : "", presses: list.some(function (one) { return !!one.line.does; }) } : { value: "wraps", presses: false };
    }

    function headsOf(list, running) {
      var mine = list.map(function (one) { return one.line; });
      var has = columnsOf(list);
      if (!isAll) {
        return { says: captionOf(mine) };
      }
      var seen = running || !hasExample(mine) ? W.menu.values : W.menu.example;
      return !has.presses ? { says: seen } : has.value ? { says: seen, presses: W.menu.presses } : { says: W.menu.presses };
    }

    function lines(list, more) {
      var icons = list.some(function (one) { return !!one.line.icon; });
      var danger = list.some(function (one) { return isDangerous(one.line, one.choice); });
      return list.map(function (one) {
        return lineItem(one.line, {
          choice: one.choice || null, words: more.words, byExample: one.score === Find.IN_CHOICE_OR_EXAMPLE && !one.choice && one.line.example.length > 0, running: more.running, danger: danger,
          icons: icons, columns: one.line.own ? { value: "wraps" } : more.columns || columnsOf(list), chosen: isChosen(one.line)
        });
      });
    }

    function noteOf(set) {
      if (set.running) {
        return [];
      }
      var examples = set.groups.some(function (group) {
        return hasExample(group.lines);
      });
      return [M.build("p", "note", [(examples ? W.menu.notRunning : W.menu.off)(set.name, set.why)])];
    }

    function opening(own, sets, plugins, isOpen) {
      var folding = sets.filter(function (set) { return set.groups.length > 0; }).length;
      var items = [];
      var sections = [];
      var said = "";
      if (own.length) {
        items = own.map(stepItem);
        sections.push(M.section({ title: W.menu.own, quiet: true }, [M.columns(M.nodesOf(items))]));
      }
      sets.forEach(function (set) {
        var has = set.groups.some(function (group) { return group.lines.some(isChosen); });
        var fold = set.groups.length ? M.fold(set.plugin, set.name, isOpen(set.plugin, folding === 1 || has)) : null;
        var shown = fold && !fold.isOpen ? [] : set.groups;
        var loose = shown[0] && !shown[0].name ? plain(shown[0].lines) : [];
        var rows = lines(loose, { running: set.running });
        var groups = shown.filter(function (group) { return !!group.name; }).map(function (group) {
          return groupItem(set, group, group.lines.some(isChosen));
        });
        var heads = loose.length ? headsOf(loose, set.running) : { says: "" };
        var says = JSON.stringify(heads);
        items = items.concat(fold || [], rows, groups);
        sections.push(M.section(Object.assign({ title: set.name, fold: fold, quiet: true }, says === said ? { says: "" } : heads),
          (fold && !fold.isOpen ? [] : noteOf(set)).concat(M.nodesOf(rows), groups.length ? [M.columns(M.nodesOf(groups))] : [])));
        said = heads.says ? says : said;
      });
      return { items: items, sections: sections, other: sections.length ? [] : [M.build("p", "bfind-nothing", [!plugins.length ? W.menu.noPlugins : isAll && o.canShow ? W.menu.noValues : W.menu.noActions])] };
    }

    function group(set, one, open) {
      var items = lines(plain(one.lines), { running: set.running });
      return {
        items: items, open: open, notes: noteOf(set),
        sections: [M.section(Object.assign({ title: one.name, by: several ? set.name : "" }, headsOf(plain(one.lines), set.running)), M.nodesOf(items))]
      };
    }

    function choices(line, press, open) {
      var list = line.does.choices.concat(line.shows ? [{ id: "", choice: W.shows.nothing, confirm: false }] : []);
      var items = list.map(function (one) {
        return { node: M.group("choice:" + one.id, one.choice, null, press === one.id, one.confirm), line: line, press: one.id };
      });
      return {
        items: items, open: open, notes: [M.build("p", "note", [W.menu.ask])],
        sections: [M.section({ title: line.name, by: line.group }, [M.columns(M.nodesOf(items))])]
      };
    }

    function results(all, sets, text) {
      var found = Find.find(all, text);
      var best = Find.best(found, text);
      var by = new Map();
      var said = "";
      var items = [];
      best.forEach(function (hit) {
        var key = hit.line.plugin + "\n" + hit.line.group;
        by.set(key, (by.get(key) || []).concat(hit));
      });
      var sections = Array.from(by.values(), function (hits) {
        var line = hits[0].line;
        var running = sets.some(function (set) { return set.plugin === line.plugin && set.running; });
        var mine = lines(hits, { words: found.words, running: running, columns: isAll ? columnsOf(best) : null });
        var heads = line.own ? { says: "" } : headsOf(isAll ? best : hits, running);
        var says = JSON.stringify(heads);
        var out = M.section(Object.assign({
          title: line.group || line.source, by: line.group && several ? line.source : "", words: hits[0].score === Find.IN_GROUP ? found.words : []
        }, says === said ? { says: "", presses: heads.presses && "" } : heads), M.nodesOf(mine));
        said = says;
        items = items.concat(mine);
        return out;
      });
      return { items: items, sections: sections };
    }

    return {
      several: function (value) {
        several = value;
      },
      opening: opening, group: group, choices: choices, results: results
    };
  }

  window.CommanderMenuLines = { painter: painter, actionSays: actionSays, valueSays: valueSays, pressSays: pressSays };
})();
