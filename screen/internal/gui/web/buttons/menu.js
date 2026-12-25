/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var F = window.CommanderFields;
  var Find = window.CommanderOfferSearch;
  var ASK_EVERY = 1000;
  var SAME_ROW = 4;
  var HAIR = 0.02;
  var made = 0;

  function build(tag, cls, kids) {
    var n = document.createElement(tag);
    n.className = cls;
    n.append.apply(n, kids || []);
    return n;
  }

  function newId() {
    made += 1;
    return "bfind-" + made;
  }

  function sign(name, cls) {
    var svg = window.CommanderSigns.sign(name);
    svg.setAttribute("class", "bsign " + cls);
    return svg;
  }

  function write(node, text, words) {
    node.replaceChildren.apply(node, Find.parts(text, words || []).map(function (part) {
      return part.hit ? build("mark", "", [part.text]) : part.text;
    }));
    return node;
  }

  function option(key, cls, kids, chosen) {
    var n = build("div", "bfind-option " + cls, kids);
    n.id = newId();
    n.setAttribute("role", "option");
    n.setAttribute("data-key", "pop:" + key);
    n.setAttribute("aria-selected", chosen ? "true" : "false");
    return n;
  }

  function section(head, kids) {
    var title = write(build("span", "bfind-title bfind-cut"), head.title, head.words);
    var by = head.by ? [write(build("span", "bfind-by bfind-cut"), head.by, head.words)] : [];
    title.id = newId();
    var n = build("div", "bfind-section", [
      build("div", "bfind-head" + (head.quiet ? " quiet" : ""), [build("span", "bfind-who", [title].concat(by)), build("span", "bfind-says bfind-cut", [head.says || ""])])
    ].concat(kids));
    n.setAttribute("role", "group");
    n.setAttribute("aria-labelledby", title.id);
    return n;
  }

  function columns(nodes) {
    var n = build("div", "bfind-columns", nodes);
    n.style.setProperty("--rows", String(Math.ceil(nodes.length / 2)));
    return n;
  }

  function frame(label, onInput) {
    var ui = {
      input: F.text({ key: "pop:search", onInput: onInput }), label: build("label", "label-caps", [W.menu.search]),
      box: build("div", "bfind-options"), list: build("div", "bfind-list"),
      all: build("button", "bfind-all", [sign("back", ""), W.menu.all])
    };
    ui.input.id = newId();
    ui.label.htmlFor = ui.input.id;
    ui.box.id = newId();
    ui.box.setAttribute("role", "listbox");
    ui.box.setAttribute("aria-label", label);
    [["role", "combobox"], ["aria-expanded", "true"], ["aria-autocomplete", "list"], ["aria-controls", ui.box.id]].forEach(function (a) {
      ui.input.setAttribute(a[0], a[1]);
    });
    ui.all.type = "button";
    ui.all.setAttribute("data-key", "pop:groups");
    ui.list.tabIndex = -1;
    ui.node = build("div", "bfind", [build("div", "bfind-top", [ui.label, build("div", "bfind-field", [sign("search", "bfind-lens"), ui.input])]), ui.list]);
    return ui;
  }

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

  function captionOf(what, lines, running) {
    var some = function (test) {
      return lines.some(test);
    };
    if (what === "values") {
      return running || !some(function (line) { return line.example.length > 0; }) ? W.menu.values : W.menu.example;
    }
    return some(function (line) { return line.confirm; }) ? W.runs.press : some(function (line) { return line.choices.length > 0; }) ? W.menu.actions : "";
  }

  function lineItem(line, of) {
    var name = build("span", "bfind-name", [write(build("span", "bfind-cut"), line.name, of.words)]);
    var item = {
      line: line, choice: of.choice, words: of.words || [], byExample: !!of.byExample, running: of.running, danger: of.danger,
      value: build("span", "bfind-value" + (of.wraps ? " wraps" : " bfind-cut")), icon: of.icons ? build("span", "bfind-icon") : null, said: null
    };
    if (of.danger) {
      name.prepend(isDangerous(line, of.choice) ? sign("warning", "bfind-warning") : build("span", "bfind-warning"));
    }
    if (item.icon) {
      name.prepend(item.icon);
    }
    if (of.chosen) {
      name.append(sign("check", "bfind-check"));
    }
    item.node = option((line.own ? "own:" : "line:" + line.plugin + ":") + line.id, "bfind-line", [name, item.value], of.chosen);
    return item;
  }

  function groupItem(set, group, chosen) {
    var kids = [build("span", "bfind-cut", [group.name]), build("span", "bfind-count", [String(group.lines.length)]), sign("more", "bfind-next")];
    if (chosen) {
      kids.splice(1, 0, sign("check", "bfind-check"));
    }
    if (group.lines.some(function (line) { return line.confirm; })) {
      kids.unshift(sign("warning", "bfind-warning"));
    }
    return { node: option("group:" + set.plugin + ":" + group.name, "bfind-group", kids, chosen), open: { plugin: set.plugin, group: group.name } };
  }

  function stepItem(line) {
    return { node: option("own:" + line.id, "bfind-group", [build("span", "bfind-cut", [line.name])], false), line: line, choice: null };
  }

  function ownLine(step) {
    return { own: step, plugin: "", source: W.menu.own, group: "", id: step.id, name: step.name, help: step.help || "", example: [], icon: "", confirm: false, choices: [] };
  }

  function noteOf(set, what) {
    if (set.running) {
      return [];
    }
    var examples = what === "values" && set.groups.some(function (group) {
      return group.lines.some(function (line) {
        return line.example.length > 0;
      });
    });
    return [build("p", "note", [(examples ? W.menu.notRunning : W.menu.off)(set.name, set.stopped)])];
  }

  function nothing(o, plugins) {
    return build("p", "bfind-nothing", [!plugins.length ? W.menu.noPlugins : o.what === "values" ? W.menu.noValues : W.menu.noActions]);
  }

  function painter(o, isChosen) {
    var several = false;

    function lines(list, more) {
      var icons = list.some(function (one) { return !!one.line.icon; });
      var danger = list.some(function (one) { return isDangerous(one.line, one.choice); });
      return list.map(function (one) {
        return lineItem(one.line, {
          choice: one.choice || null, words: more.words, byExample: one.score === Find.IN_CHOICE_OR_EXAMPLE && !one.choice, running: more.running, danger: danger,
          icons: icons, wraps: o.what !== "values" || !!one.line.own, chosen: isChosen(one.line)
        });
      });
    }

    function plain(list) {
      return list.map(function (line) {
        return { line: line };
      });
    }

    function nodes(items) {
      return items.map(function (item) {
        return item.node;
      });
    }

    function opening(own, sets, plugins) {
      var items = [];
      var sections = [];
      var said = "";
      if (own.length) {
        items = own.map(stepItem);
        sections.push(section({ title: W.menu.own, quiet: true }, [columns(nodes(items))]));
      }
      sets.forEach(function (set) {
        var loose = set.groups[0] && !set.groups[0].name ? set.groups[0].lines : [];
        var rows = lines(plain(loose), { running: set.running });
        var groups = set.groups.filter(function (group) { return !!group.name; }).map(function (group) {
          return groupItem(set, group, group.lines.some(isChosen));
        });
        var says = loose.length ? captionOf(o.what, loose, set.running) : "";
        items = items.concat(rows, groups);
        sections.push(section({ title: set.name, quiet: true, says: says === said ? "" : says }, noteOf(set, o.what).concat(nodes(rows), groups.length ? [columns(nodes(groups))] : [])));
        said = says || said;
      });
      return { items: items, sections: sections, other: sections.length ? [] : [nothing(o, plugins)] };
    }

    function group(set, one) {
      var items = lines(plain(one.lines), { running: set.running });
      return {
        items: items, back: true, notes: noteOf(set, o.what),
        sections: [section({ title: one.name, by: several ? set.name : "", says: captionOf(o.what, one.lines, set.running) }, nodes(items))]
      };
    }

    function results(all, sets, text) {
      var found = Find.find(all, text);
      var by = new Map();
      var said = "";
      var items = [];
      Find.best(found, text).forEach(function (hit) {
        var key = hit.line.plugin + "\n" + hit.line.group;
        by.set(key, (by.get(key) || []).concat(hit));
      });
      var sections = Array.from(by.values(), function (hits) {
        var line = hits[0].line;
        var running = sets.some(function (set) { return set.plugin === line.plugin && set.running; });
        var mine = lines(hits, { words: found.words, running: running });
        var says = line.own ? "" : captionOf(o.what, hits.map(function (hit) { return hit.line; }), running);
        var out = section({
          title: line.group || line.source, by: line.group && several ? line.source : "", says: says === said ? "" : says, words: hits[0].score === Find.IN_GROUP ? found.words : []
        }, nodes(mine));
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
      opening: opening, group: group, results: results
    };
  }

  function showIcon(item, icon) {
    if (!icon || item.icon.classList.contains("has")) {
      return;
    }
    item.icon.classList.add("has", item.line.icon);
    if (item.line.icon === "symbol") {
      item.icon.style.setProperty("--icon", "url(" + JSON.stringify(icon) + ")");
    } else {
      var img = build("img", "");
      img.alt = "";
      img.src = icon;
      item.icon.append(img);
    }
  }

  function showWhole(list) {
    var all = Array.from(list.querySelectorAll(".bfind-cut")).filter(function (n) {
      return !n.closest(".keys");
    });
    var text = document.createRange();
    var cut = all.map(function (n) {
      text.selectNodeContents(n);
      return text.getBoundingClientRect().width > n.getBoundingClientRect().width + HAIR;
    });
    all.forEach(function (n, i) {
      if (cut[i]) {
        n.title = n.textContent;
      } else if (n.title) {
        n.removeAttribute("title");
      }
    });
  }

  function create(ctx, o) {
    var own = (o.own || []).map(ownLine);
    var ui = frame(o.what === "values" ? W.shows.heading : W.steps.heading, function () {
      open = null;
      draw();
    });
    var paint = painter(o, isChosen);
    var data = window.CommanderOffers.answers(ctx, update, tell);
    var plugins = null;
    var sets = [];
    var open = null;
    var items = [];
    var active = -1;
    var timer = 0;
    var help = "";
    var failures = new Map();
    var said = "";

    function chosenIn(line) {
      return line.choices.filter(function (one) {
        return !!o.chosen && one.id === o.chosen.id;
      })[0] || null;
    }

    function isChosen(line) {
      return !!o.chosen && !line.own && o.chosen.plugin === line.plugin && (o.chosen.id === line.id || !!chosenIn(line));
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

    function opened() {
      var set = open && sets.filter(function (one) { return one.plugin === open.plugin; })[0];
      var group = set && set.groups.filter(function (one) { return one.name === open.group; })[0];
      return group ? { set: set, group: group } : null;
    }

    function everyLine() {
      return own.concat.apply(own, sets.map(function (set) {
        return [].concat.apply([], set.groups.map(function (group) {
          return group.lines;
        }));
      }));
    }

    function notFound(text) {
      var line = build("p", "bfind-nothing", [W.menu.notFound(text)]);
      line.setAttribute("role", "status");
      return [line, F.small({ key: "pop:clear", text: W.menu.clear, onClick: home })];
    }

    function draw() {
      var text = ui.input.value.trim();
      var at = text ? null : opened();
      open = at ? open : null;
      var now = text ? paint.results(everyLine(), sets, text) : at ? paint.group(at.set, at.group) : paint.opening(own, sets, plugins || []);
      items = now.items;
      failures.forEach(function (_, kind) {
        if (kind.startsWith("icons")) {
          failures.delete(kind);
        }
      });
      ui.box.replaceChildren.apply(ui.box, now.sections);
      ui.box.hidden = !items.length && !now.sections.length;
      ui.list.replaceChildren.apply(ui.list, (now.back ? [ui.all] : []).concat(now.notes || [], ui.box, now.other || [], text && !items.length ? notFound(text) : []));
      ui.list.scrollTop = 0;
      active = -1;
      update();
      mark(text ? (items.length ? 0 : -1) : at ? Math.max(0, items.findIndex(function (item) { return isChosen(item.line); })) : -1, "");
    }

    function update() {
      items.forEach(function (item) {
        if (!item.value) {
          return;
        }
        var says = item.line.own ? { text: item.line.help } : o.what === "values" ? valueSays(item, data.value(item.line)) : actionSays(item);
        if (item.said !== says.text) {
          item.said = says.text;
          write(item.value, says.text, item.words);
        }
        item.value.classList.toggle("soft", !!says.soft);
        if (item.icon) {
          showIcon(item, data.icon(item.line));
        }
      });
      showWhole(ui.list);
      askIcons();
    }

    function askIcons() {
      var room = ui.list.getBoundingClientRect();
      data.askIcons(items.filter(function (item) {
        if (!item.icon || !item.line.icon) {
          return false;
        }
        var r = item.node.getBoundingClientRect();
        return r.bottom > room.top && r.top < room.bottom;
      }).map(function (item) {
        return item.line;
      }));
    }

    function mark(at, by) {
      if (items[active]) {
        items[active].node.classList.remove("on", "keys");
      }
      active = at;
      var item = items[at];
      help = item && item.line && item.line.own && !item.value ? item.line.help : "";
      say();
      if (!item) {
        ui.input.removeAttribute("aria-activedescendant");
        return;
      }
      item.node.classList.add("on");
      item.node.classList.toggle("keys", by === "keys");
      ui.input.setAttribute("aria-activedescendant", item.node.id);
      if (by !== "mouse" && at === 0) {
        ui.list.scrollTop = 0;
      } else if (by !== "mouse") {
        item.node.scrollIntoView({ block: "nearest" });
      }
    }

    function home() {
      var from = open;
      open = null;
      ui.input.value = "";
      draw();
      if (from) {
        mark(items.findIndex(function (item) {
          return !!item.open && item.open.plugin === from.plugin && item.open.group === from.group;
        }), "keys");
      }
      ui.input.focus();
    }

    function pick(item) {
      if (item.open) {
        open = item.open;
        draw();
      } else if (item.line.own) {
        o.onPick(item.line.own, null);
      } else {
        o.onPick(item.line, item.choice || chosenIn(item.line) || item.line.choices[0] || null);
      }
    }

    function beside(key) {
      var from = items[active] && items[active].node.getBoundingClientRect();
      return !from ? -1 : items.findIndex(function (item) {
        var r = item.node.getBoundingClientRect();
        return Math.abs(r.top - from.top) < SAME_ROW && (key === "ArrowRight" ? r.left > from.left : r.left < from.left);
      });
    }

    function move(at) {
      if (items[at]) {
        mark(at, "keys");
      }
    }

    function back() {
      var isIn = !!open || !!ui.input.value;
      if (isIn) {
        home();
      }
      return isIn;
    }

    function handle(e) {
      var empty = !ui.input.value;
      if (e.key === "Escape") {
        return back();
      }
      if (e.target !== ui.input || e.isComposing || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey) {
        return false;
      }
      if (e.key === "Enter") {
        if (!e.repeat && items[active]) {
          pick(items[active]);
        }
      } else if (e.key === "ArrowDown") {
        move((active + 1) % items.length);
      } else if (e.key === "ArrowUp") {
        move(active < 1 ? items.length - 1 : active - 1);
      } else if (empty && open && (e.key === "Backspace" || e.key === "ArrowLeft")) {
        home();
      } else if (empty && !open && /^Arrow(Left|Right)$/.test(e.key)) {
        move(beside(e.key));
      } else {
        return false;
      }
      return true;
    }

    function itemAt(e) {
      var node = e.target.closest(".bfind-option");
      return node ? items.findIndex(function (item) { return item.node === node; }) : -1;
    }

    function look() {
      var now = ctx.plugins();
      if (now === plugins) {
        return false;
      }
      plugins = now;
      var next = window.CommanderOffers.sets(now, o.what);
      if (timer && JSON.stringify(next) === JSON.stringify(sets)) {
        return false;
      }
      sets = next;
      paint.several(sets.length + (own.length ? 1 : 0) > 1);
      return true;
    }

    function redraw() {
      var key = items[active] ? items[active].node.getAttribute("data-key") : "";
      var by = items[active] && items[active].node.classList.contains("keys") ? "keys" : "mouse";
      var top = ui.list.scrollTop;
      draw();
      mark(items.findIndex(function (item) { return item.node.getAttribute("data-key") === key; }), by);
      ui.list.scrollTop = top;
    }

    function refresh() {
      if (!timer) {
        look();
        draw();
        timer = window.setInterval(tick, ASK_EVERY);
        askValues();
      } else if (look()) {
        redraw();
      } else {
        update();
      }
    }

    function askValues() {
      if (o.what === "values") {
        data.askValues(sets);
      }
    }

    function tick() {
      if (ui.node.getClientRects().length) {
        if (look()) {
          redraw();
        }
        askValues();
      }
    }

    ui.node.addEventListener("keydown", function (e) {
      if (!e.defaultPrevented && handle(e)) {
        e.preventDefault();
      }
    });
    ui.all.addEventListener("click", home);
    ui.list.addEventListener("scroll", askIcons);
    ui.list.addEventListener("mousedown", function (e) {
      if (!e.target.closest("button")) {
        e.preventDefault();
        ui.input.focus({ preventScroll: true });
      }
    });
    ui.box.addEventListener("mousemove", function (e) {
      var at = itemAt(e);
      if ((e.movementX || e.movementY) && at >= 0 && at !== active) {
        mark(at, "mouse");
      }
    });
    ui.box.addEventListener("click", function (e) {
      var at = itemAt(e);
      if (at >= 0) {
        pick(items[at]);
      }
    });

    return {
      node: ui.node, refresh: refresh, back: back,
      focus: function () {
        ui.input.focus();
      },
      end: function () {
        window.clearInterval(timer);
        data.end();
        if (said) {
          ctx.say("");
        }
      }
    };
  }

  window.CommanderOfferMenu = { create: create };
  window.CommanderButtonParts.menu = window.CommanderOfferMenu;
})();
