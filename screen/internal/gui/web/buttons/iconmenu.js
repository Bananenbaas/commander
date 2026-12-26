/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var M = window.CommanderMenuParts;
  var Find = window.CommanderOfferSearch;
  var Icons = window.CommanderButtonIcons;
  var OWN = "commander";
  var IN_FILE = "own";

  function lineOf(entry, group, heading) {
    return { plugin: heading.key, source: heading.title, group: group, id: entry.id, name: entry.name, example: [], choices: [], confirm: false, entry: entry };
  }

  function inGroups(entries, heading) {
    var groups = new Map([["", []]]);
    entries.forEach(function (entry) {
      groups.set(entry.group, (groups.get(entry.group) || []).concat(lineOf(entry, entry.group, heading)));
    });
    return Object.assign(heading, { groups: Array.from(groups, function (group) {
      return { name: group[0], lines: group[1] };
    }).filter(function (group) {
      return group.lines.length > 0;
    }) });
  }

  function headingsOf(source) {
    var own = source.commanders().map(function (entry) {
      return Object.assign({}, entry, { group: W.menu.ownIcons });
    });
    return [inGroups(own, { key: OWN, title: W.menu.own, folds: false })].concat(source.plugins().map(function (plugin) {
      return inGroups(plugin.entries, { key: plugin.id, title: plugin.name, folds: true });
    }));
  }

  function linesOf(headings) {
    return [].concat.apply([], headings.map(function (heading) {
      return [].concat.apply([], heading.groups.map(function (group) {
        return group.lines;
      }));
    }));
  }

  function painter(chosen, isBusy) {
    function isChosen(line) {
      return line.id === chosen();
    }

    function tile(line) {
      var node = M.option("all:" + line.id, "btile", [Icons.picture("")], isChosen(line));
      node.setAttribute("aria-label", line.name);
      return { node: node, line: line, tile: true };
    }

    function tilesOf(items) {
      return items.length ? [M.build("div", "btiles", M.nodesOf(items))] : [];
    }

    function groupItem(heading, group) {
      return {
        node: M.group("group:" + heading.key + ":" + group.name, group.name, group.lines.length, group.lines.some(isChosen), false),
        open: { of: heading.key, group: group.name }
      };
    }

    function fileItem() {
      return { node: M.group("icon:file", isBusy() ? W.shows.choosing : W.looks.fromFile, null, chosen() === IN_FILE, false), file: true };
    }

    function opening(headings, isOpen) {
      var out = { items: [], sections: [] };
      var folding = headings.filter(function (heading) { return heading.folds; }).length;
      headings.forEach(function (heading) {
        var mine = heading.groups.filter(function (group) { return !!group.name; });
        var loose = heading.groups.filter(function (group) { return !group.name; });
        var has = heading.groups.some(function (group) { return group.lines.some(isChosen); });
        var fold = heading.folds ? M.fold(heading.key, heading.title, isOpen(heading.key, folding === 1 || has)) : null;
        var isShut = !!fold && !fold.isOpen;
        var tiles = isShut || !loose.length ? [] : loose[0].lines.map(tile);
        var groups = isShut ? [] : mine.map(function (group) { return groupItem(heading, group); }).concat(heading.key === OWN ? fileItem() : []);
        out.items = out.items.concat(fold || [], tiles, groups);
        out.sections.push(M.section({ title: heading.title, fold: fold, quiet: true }, tilesOf(tiles).concat(groups.length ? M.columns(M.nodesOf(groups)) : [])));
      });
      return out;
    }

    function group(headings, open) {
      var heading = headings.filter(function (one) { return one.key === open.of; })[0];
      var found = heading && heading.groups.filter(function (one) { return one.name === open.group; })[0];
      if (!found) {
        return null;
      }
      var items = found.lines.map(tile);
      return { items: items, open: open, sections: [M.section({ title: found.name, by: heading.title }, tilesOf(items))] };
    }

    function results(headings, text) {
      var found = Find.find(linesOf(headings), text);
      var by = new Map();
      Find.best(found, text).forEach(function (hit) {
        var key = hit.line.plugin + "\n" + hit.line.group;
        by.set(key, (by.get(key) || []).concat(hit));
      });
      var out = { items: [], sections: [] };
      by.forEach(function (hits) {
        var line = hits[0].line;
        var items = hits.map(function (hit) { return tile(hit.line); });
        out.items = out.items.concat(items);
        out.sections.push(M.section({ title: line.group || line.source, by: line.group ? line.source : "" }, tilesOf(items)));
      });
      return out;
    }

    return { opening: opening, group: group, results: results };
  }

  function create(ctx, source, left) {
    var busy = false;
    var ended = false;
    var shape = "";
    var paint = painter(chosen, function () {
      return busy;
    });
    var menu = window.CommanderMenuList.create({ label: W.looks.icon, paint: draw, update: update, onPick: pick, marked: function (item) {
      ctx.say(item && item.tile && !problem() ? item.line.name : "");
    } });
    menu.node.classList.add("bicons");
    menu.list.addEventListener("scroll", menu.update);
    source.onNews(function () {
      if (!ended) {
        refresh();
      }
    });

    function chosen() {
      return ctx.work.symbol ? source.entryOf(ctx.work.symbol).id : "";
    }

    function problem() {
      return ctx.errors("symbol") || source.problem();
    }

    function draw(text, open, isOpen) {
      var headings = headingsOf(source);
      var now = text ? paint.results(headings, text) : open && paint.group(headings, open) || paint.opening(headings, isOpen);
      return Object.assign(now, { notes: problem() ? [M.build("p", "note error", [problem()])] : [] });
    }

    function update(items) {
      var room = menu.list.getBoundingClientRect();
      var seen = items.filter(function (item) {
        var r = item.tile && item.node.getBoundingClientRect();
        return item.tile && r.bottom > room.top && r.top < room.bottom;
      });
      source.want(seen.map(function (item) { return item.line.entry; }));
      items.forEach(function (item) {
        if (item.tile) {
          Icons.setPicture(item.node.firstElementChild, source.pictureOf(item.line.entry));
        }
      });
      M.showWhole(menu.list);
    }

    function refresh() {
      source.load(ctx.work.symbol);
      var now = JSON.stringify([linesOf(headingsOf(source)).map(function (line) { return line.id; }), problem(), busy, chosen()]);
      if (!shape) {
        menu.draw();
      } else if (now !== shape) {
        menu.redraw();
      } else {
        menu.update();
      }
      shape = now;
    }

    function leave() {
      if (!ended && !menu.node.closest("[inert]")) {
        ctx.up();
        left();
      }
    }

    function fromAFile() {
      if (busy) {
        return;
      }
      busy = true;
      source.takeFile(ctx, leave, function () {
        busy = false;
        if (!ended) {
          refresh();
        }
      });
      refresh();
    }

    function pick(item) {
      if (item.file) {
        fromAFile();
      } else {
        source.take(ctx, item.line.entry, leave);
      }
    }

    return {
      node: menu.node, refresh: refresh, back: menu.back, focus: menu.focus,
      end: function () {
        ended = true;
        ctx.say("");
      }
    };
  }

  window.CommanderButtonParts.icons = { create: create };
})();
