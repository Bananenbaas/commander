/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var M = window.CommanderMenuParts;
  var L = window.CommanderMenuLines;
  var Offers = window.CommanderOffers;
  var ASK_EVERY = 1000;

  function ownLine(step) {
    return { own: step, plugin: "", source: W.menu.own, group: "", id: step.id, name: step.name, help: step.help || "", example: [], icon: "", confirm: false, choices: [], shows: false, does: null };
  }

  function showIcon(item, icon) {
    if (!icon || item.icon.classList.contains("has")) {
      return;
    }
    item.icon.classList.add("has", item.line.icon);
    if (item.line.icon === "symbol") {
      item.icon.style.setProperty("--icon", "url(" + JSON.stringify(icon) + ")");
    } else {
      var img = M.build("img", "");
      img.alt = "";
      img.src = icon;
      item.icon.append(img);
    }
  }

  function create(ctx, o) {
    var isAll = o.what === "all";
    var own = (o.own || []).map(ownLine);
    var paint = L.painter(o, isChosen);
    var data = Offers.answers(ctx, function () {
      menu.update();
    }, tell);
    var plugins = null;
    var sets = [];
    var timer = 0;
    var help = "";
    var failures = new Map();
    var said = "";
    var inView = [];
    var menu = window.CommanderMenuList.create({
      label: isAll ? W.shows.heading : W.steps.heading, paint: draw, update: update, onPick: pick,
      marked: function (item) {
        help = item && item.line && item.line.own && !item.value ? item.line.help : "";
        say();
      }
    });

    function chosenIn(line) {
      return line.choices.filter(function (one) {
        return !!o.chosen && one.id === o.chosen.action;
      })[0] || null;
    }

    function isChosen(line) {
      return !!o.chosen && !line.own && (isAll ? Offers.isIt(line, o.chosen) : o.chosen.plugin === line.plugin && (o.chosen.action === line.id || !!chosenIn(line)));
    }

    function say() {
      var text = Array.from(failures.values()).join(" ") || help;
      if (text !== said) {
        said = text;
        ctx.say(text);
      }
    }

    function tell(kind, failure) {
      failures.delete(kind);
      if (failure) {
        failures.set(kind, failure);
      }
      say();
    }

    function byName(list, name) {
      return list.filter(function (one) { return one.name === name; })[0];
    }

    function opened(open) {
      var set = open && sets.filter(function (one) { return one.plugin === open.of; })[0];
      var group = set && byName(set.groups, open.group);
      var line = group && open.line && byName(group.lines, open.line);
      if (line && line.does && !Offers.pressOf(line)) {
        return paint.choices(line, isChosen(line) ? o.chosen.action || "" : null, open);
      }
      return group ? paint.group(set, group, { of: open.of, group: open.group }) : null;
    }

    function everyLine() {
      return own.concat.apply(own, sets.map(function (set) {
        return [].concat.apply([], set.groups.map(function (group) {
          return group.lines;
        }));
      }));
    }

    function draw(text, open, isOpen) {
      failures.forEach(function (_, kind) {
        if (kind.startsWith("icons")) {
          failures.delete(kind);
        }
      });
      return text ? paint.results(everyLine(), sets, text) : opened(open) || paint.opening(own, sets, plugins || [], isOpen);
    }

    function saysOf(item) {
      if (item.line.own) {
        return { text: item.line.help };
      }
      return !isAll ? L.actionSays(item) : item.line.shows ? L.valueSays(item, data.value(item.line)) : { text: "" };
    }

    function update(items) {
      items.forEach(function (item) {
        if (item.fold !== undefined) {
          return;
        }
        if (item.value) {
          var says = saysOf(item);
          if (item.said !== says.text) {
            item.said = says.text;
            M.write(item.value, says.text, item.words);
          }
          item.value.classList.toggle("soft", !!says.soft);
        }
        if (item.presses && !item.presses.textContent) {
          var press = L.pressSays(item);
          M.write(item.presses, press.text, item.choice ? item.words : []);
          item.presses.classList.toggle("soft", !!press.soft);
        }
        if (item.icon) {
          showIcon(item, data.icon(item.line));
        }
      });
      M.showWhole(menu.list);
      inView = items;
      askIcons();
    }

    function askIcons() {
      var room = menu.list.getBoundingClientRect();
      data.askIcons(inView.filter(function (item) {
        if (!item.icon || !item.line.icon) {
          return false;
        }
        var r = item.node.getBoundingClientRect();
        return r.bottom > room.top && r.top < room.bottom;
      }).map(function (item) {
        return item.line;
      }));
    }

    function press(item) {
      if (item.press !== undefined) {
        o.onPick(item.line, item.press);
        return;
      }
      var line = item.line;
      var one = item.choice || Offers.pressOf(line) && isChosen(line) && chosenIn(line) || Offers.pressOf(line);
      if (line.does && !one) {
        menu.show({ of: line.plugin, group: line.group, line: line.name });
        menu.focus();
      } else {
        o.onPick(line, one ? one.id : "");
      }
    }

    function pick(item) {
      if (item.line.own) {
        o.onPick(item.line.own, null);
      } else if (isAll) {
        press(item);
      } else {
        o.onPick(item.line, item.choice || chosenIn(item.line) || item.line.choices[0] || null);
      }
    }

    function look() {
      var now = ctx.plugins();
      if (now === plugins) {
        return false;
      }
      plugins = now;
      var next = Offers.sets(now, o.what, o.canShow, o.valuesOnly);
      if (timer && JSON.stringify(next) === JSON.stringify(sets)) {
        return false;
      }
      sets = next;
      paint.several(sets.length + (own.length ? 1 : 0) > 1);
      return true;
    }

    function refresh() {
      if (!timer) {
        look();
        menu.draw();
        timer = window.setInterval(tick, ASK_EVERY);
        askValues();
      } else if (look()) {
        menu.redraw();
      } else {
        menu.update();
      }
    }

    function askValues() {
      if (isAll && o.canShow) {
        data.askValues(sets);
      }
    }

    function tick() {
      if (menu.node.getClientRects().length) {
        if (look()) {
          menu.redraw();
        }
        askValues();
      }
    }

    menu.list.addEventListener("scroll", askIcons);

    return {
      node: menu.node, refresh: refresh, back: menu.back, focus: menu.focus,
      end: function () {
        window.clearInterval(timer);
        data.end();
        if (said) {
          ctx.say("");
        }
      }
    };
  }

  window.CommanderButtonParts.menu = { create: create };
})();
